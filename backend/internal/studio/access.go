package studio

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	ErrSession   = errors.New("invalid credentials or session")
	ErrHidden    = errors.New("resource not found")
	ErrDenied    = errors.New("read-only access")
	ErrStale     = errors.New("project has changed")
	ErrName      = errors.New("invalid project name")
	ErrDuplicate = errors.New("project name already exists")
)

type Workspace struct {
	ID    string `json:"id"`
	Owner string `json:"owner"`
	Role  string `json:"role"`
}

func secret() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func digest(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}

// Provision and SetRole are only exposed through the operator command.
func (s *Store) Provision(ctx context.Context, name string, rotate bool) (string, error) {
	key := secret()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if rotate {
			tag, err := tx.Exec(ctx, "UPDATE principals SET key_digest=$1 WHERE username=$2", digest(key), name)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrHidden
			}
			_, err = tx.Exec(ctx, "DELETE FROM sessions WHERE username=$1", name)
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO principals VALUES ($1,$2)", name, digest(key)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO workspaces(owner_name) VALUES ($1)", name)
		return err
	})
	if err != nil {
		return "", err
	}
	return key, nil
}

func (s *Store) SetRole(ctx context.Context, owner, user, role string) error {
	if owner == user {
		return ErrDenied
	}
	if role == "none" {
		_, err := s.db.Exec(ctx, `DELETE FROM memberships WHERE username=$1 AND workspace_id=(SELECT id FROM workspaces WHERE owner_name=$2)`, user, owner)
		return err
	}
	_, err := s.db.Exec(ctx, `INSERT INTO memberships VALUES ((SELECT id FROM workspaces WHERE owner_name=$1),$2,$3)
 ON CONFLICT(workspace_id,username) DO UPDATE SET role=excluded.role`, owner, user, role)
	return err
}

func (s *Store) SignIn(ctx context.Context, key string) (string, error) {
	token := secret()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var user string
		err := tx.QueryRow(ctx, "SELECT username FROM principals WHERE key_digest=$1 FOR SHARE", digest(key)).Scan(&user)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSession
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM sessions WHERE expires_at<=now()"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO sessions(digest,username) VALUES ($1,$2)", digest(token), user)
		return err
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) SignOut(ctx context.Context, token string) error {
	_, err := s.db.Exec(ctx, "DELETE FROM sessions WHERE digest=$1", digest(token))
	return err
}

func (s *Store) Workspaces(ctx context.Context, token string) ([]Workspace, error) {
	rows, err := s.db.Query(ctx, `SELECT w.id::text,w.owner_name,
 CASE WHEN w.owner_name=s.username THEN 'owner' ELSE m.role END
 FROM sessions s JOIN workspaces w ON true
 LEFT JOIN memberships m ON m.workspace_id=w.id AND m.username=s.username
 WHERE s.digest=$1 AND s.expires_at>now() AND (w.owner_name=s.username OR m.role IS NOT NULL)
 ORDER BY w.owner_name<>s.username,w.owner_name`, digest(token))
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Workspace])
	if err == nil && len(list) == 0 {
		return nil, ErrSession
	}
	return list, err
}
