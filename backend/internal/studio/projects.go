package studio

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision int    `json:"revision"`
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Keep access checks and the scoped query in one transaction. Shared locks
// order a successful operation against sign-out and membership revocation.
func (s *Store) scoped(ctx context.Context, token, workspace string, write bool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var user, owner, role string
		err := tx.QueryRow(ctx, "SELECT username FROM sessions WHERE digest=$1 AND expires_at>now() FOR SHARE", digest(token)).Scan(&user)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSession
		}
		if err != nil {
			return err
		}
		if !uuid.MatchString(workspace) {
			return ErrHidden
		}
		err = tx.QueryRow(ctx, "SELECT owner_name FROM workspaces WHERE id=$1", workspace).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrHidden
		}
		if err != nil {
			return err
		}
		if owner != user {
			err = tx.QueryRow(ctx, "SELECT role FROM memberships WHERE workspace_id=$1 AND username=$2 FOR SHARE", workspace, user).Scan(&role)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrHidden
			}
			if err != nil {
				return err
			}
			if write && role != "editor" {
				return ErrDenied
			}
		}
		return fn(tx)
	})
}

func (s *Store) Projects(ctx context.Context, token, ws string) ([]Project, error) {
	var list []Project
	err := s.scoped(ctx, token, ws, false, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id::text,name,revision FROM projects WHERE workspace_id=$1 ORDER BY name", ws)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Project])
		return err
	})
	return list, err
}

func (s *Store) Project(ctx context.Context, token, ws, id string) (Project, error) {
	var p Project
	err := s.scoped(ctx, token, ws, false, func(tx pgx.Tx) error {
		if !uuid.MatchString(id) {
			return ErrHidden
		}
		err := tx.QueryRow(ctx, "SELECT id::text,name,revision FROM projects WHERE workspace_id=$1 AND id=$2", ws, id).Scan(&p.ID, &p.Name, &p.Revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrHidden
		}
		return err
	})
	return p, err
}

type Change struct {
	ID       string
	Revision int
	Name     string
	Delete   bool
}

func (s *Store) ChangeProject(ctx context.Context, token, ws string, c Change) (Project, error) {
	var p Project
	err := s.scoped(ctx, token, ws, true, func(tx pgx.Tx) error {
		name := strings.TrimSpace(c.Name)
		if !c.Delete && (name == "" || utf8.RuneCountInString(name) > 100 || strings.IndexFunc(name, unicode.IsControl) >= 0) {
			return ErrName
		}
		if c.ID == "" && !c.Delete && c.Revision == 0 {
			return tx.QueryRow(ctx, "INSERT INTO projects(workspace_id,name) VALUES ($1,$2) RETURNING id::text,name,revision", ws, name).Scan(&p.ID, &p.Name, &p.Revision)
		}
		if !uuid.MatchString(c.ID) {
			return ErrHidden
		}
		var current int
		err := tx.QueryRow(ctx, "SELECT revision FROM projects WHERE workspace_id=$1 AND id=$2 FOR UPDATE", ws, c.ID).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrHidden
		}
		if err != nil {
			return err
		}
		if current != c.Revision {
			return ErrStale
		}
		if c.Delete {
			_, err = tx.Exec(ctx, "DELETE FROM projects WHERE workspace_id=$1 AND id=$2", ws, c.ID)
			return err
		}
		return tx.QueryRow(ctx, `UPDATE projects SET name=$3,revision=revision+1
 WHERE workspace_id=$1 AND id=$2 RETURNING id::text,name,revision`, ws, c.ID, name).Scan(&p.ID, &p.Name, &p.Revision)
	})
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		return Project{}, ErrDuplicate
	}
	return p, err
}
