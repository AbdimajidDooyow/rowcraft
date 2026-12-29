package studio

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type DatasetScope struct {
	Token, Workspace, Project string
}

type Import struct {
	CSVOptions
	Name     string `json:"name"`
	Filename string `json:"filename"`
	Dataset  string `json:"dataset"`
	Checksum string `json:"checksum"`
}

type Version struct {
	Secondary   *Input    `json:"secondary,omitempty"`
	Parent      *int      `json:"parent,omitempty"`
	Producer    *string   `json:"producer,omitempty"`
	Dataset     string    `json:"dataset"`
	Name        string    `json:"name"`
	Version     int       `json:"version"`
	Filename    string    `json:"filename"`
	CreatedAt   time.Time `json:"createdAt"`
	Count       int       `json:"count"`
	Width       int       `json:"width"`
	Bytes       int       `json:"bytes"`
	Checksum    string    `json:"checksum"`
	Dialect     string    `json:"dialect"`
	LiteralNull bool      `json:"literalNull"`
}

var (
	ErrReplay    = errors.New("retry key conflict")
	ErrIntegrity = errors.New("source integrity failure")
)

// Scope all dataset paths to a project. Never hold a transaction while reading
// a client upload. Reauthorize under the lock immediately before publishing.
func (s *Store) catalog(ctx context.Context, scope DatasetScope, write, lock bool, fn func(pgx.Tx) error) error {
	return s.scoped(ctx, scope.Token, scope.Workspace, write, func(tx pgx.Tx) error {
		if !uuid.MatchString(scope.Project) {
			return ErrHidden
		}
		sql := "SELECT 1 FROM projects WHERE workspace_id=$1 AND id=$2"
		if lock {
			sql += " FOR UPDATE"
		}
		var exists int
		err := tx.QueryRow(ctx, sql, scope.Workspace, scope.Project).Scan(&exists)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrHidden
		}
		if err != nil {
			return err
		}
		return fn(tx)
	})
}

func (s *Store) CanImport(ctx context.Context, scope DatasetScope) error {
	return s.catalog(ctx, scope, true, false, func(pgx.Tx) error { return nil })
}

const versionSQL = `d.id::text,d.name,v.version,v.filename,v.created_at,
 v.row_count,jsonb_array_length(v.columns),octet_length(v.source),v.checksum,v.dialect,v.literal_null
 FROM dataset_versions v JOIN datasets d ON
 (d.workspace_id,d.project_id,d.id)=(v.workspace_id,v.project_id,v.dataset_id)
`

const versionScope = ` WHERE v.workspace_id=$1 AND v.project_id=$2`

const versionProducer = ` LEFT JOIN profile_jobs j ON j.id=v.producer AND (j.workspace_id,j.project_id)=(v.workspace_id,v.project_id)`

func (s *Store) Versions(ctx context.Context, scope DatasetScope) ([]Version, error) {
	var result []Version
	err := s.catalog(ctx, scope, false, false, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+secondaryJSON+",v.parent,v.producer::text,"+versionSQL+versionProducer+versionScope+" ORDER BY d.name,v.version DESC", scope.Workspace, scope.Project)
		if err != nil {
			return err
		}
		result, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Version])
		return err
	})
	return result, err
}

func (s *Store) Publish(ctx context.Context, scope DatasetScope, key string, in Import, data []byte) (Version, error) {
	var result Version
	in.Name = strings.TrimSpace(in.Name)
	if !uuid.MatchString(key) || in.Name == "" || utf8.RuneCountInString(in.Name) > 100 || strings.IndexFunc(in.Name, unicode.IsControl) >= 0 {
		return result, &CSVError{"invalid_import", 0}
	}
	if !strings.HasSuffix(strings.ToLower(in.Filename), ".csv") || len(in.Filename) <= 4 || utf8.RuneCountInString(in.Filename) > 255 || strings.ContainsAny(in.Filename, "/\\") || strings.IndexFunc(in.Filename, unicode.IsControl) >= 0 {
		return result, &CSVError{"invalid_filename", 0}
	}
	if in.Dataset != "" && !uuid.MatchString(in.Dataset) {
		return result, ErrHidden
	}
	if checksum(data) != in.Checksum {
		return result, &CSVError{"checksum_mismatch", 0}
	}
	settings, err := json.Marshal(in)
	if err != nil {
		return result, err
	}
	fingerprint := digest(string(settings))
	parsed, err := Inspect(ctx, data, in.CSVOptions)
	if err != nil {
		return result, err
	}

	ws, project := scope.Workspace, scope.Project
	err = s.catalog(ctx, scope, true, true, func(tx pgx.Tx) error {
		// The session is already locked by scoped. Never accept an actor from the client.
		var actor string
		if err := tx.QueryRow(ctx, "SELECT username FROM sessions WHERE digest=$1", digest(scope.Token)).Scan(&actor); err != nil {
			return err
		}
		var same bool
		err := tx.QueryRow(ctx, `SELECT request_digest=$5 FROM dataset_versions
			WHERE workspace_id=$1 AND project_id=$2 AND request_key=$3 AND imported_by=$4`,
			ws, project, key, actor, fingerprint).Scan(&same)
		if err == nil && !same {
			return ErrReplay
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !same {
			id := in.Dataset
			if id == "" {
				err = tx.QueryRow(ctx, "INSERT INTO datasets(workspace_id,project_id,name) VALUES ($1,$2,$3) RETURNING id::text", ws, project, in.Name).Scan(&id)
				if err != nil {
					return err
				}
			} else {
				var name string
				err = tx.QueryRow(ctx, "SELECT name FROM datasets WHERE workspace_id=$1 AND project_id=$2 AND id=$3", ws, project, id).Scan(&name)
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrHidden
				}
				if err != nil {
					return err
				}
				if name != in.Name {
					return &CSVError{"invalid_import", 0}
				}
			}
			_, err = tx.Exec(ctx, `INSERT INTO dataset_versions
				(workspace_id, project_id, dataset_id, version, request_key, request_digest, filename,
				 row_count, dialect, literal_null, columns, source, checksum, imported_by)
				VALUES ($1,$2,$3,(SELECT coalesce(max(version),0)+1 FROM dataset_versions
				WHERE workspace_id=$1 AND project_id=$2 AND dataset_id=$3),$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
				ws, project, id, key, fingerprint, in.Filename, parsed.Count, parsed.Dialect,
				in.LiteralNull, parsed.Columns, data, in.Checksum, actor)
			if err != nil {
				return err
			}
			// A stale project deletion must not silently discard a new version.
			if _, err = tx.Exec(ctx, "UPDATE projects SET revision=revision+1 WHERE workspace_id=$1 AND id=$2", ws, project); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, "SELECT NULL::jsonb,NULL::integer,NULL::text,"+versionSQL+versionScope+" AND v.request_key=$3 AND v.imported_by=$4", ws, project, key, actor)
		if err != nil {
			return err
		}
		result, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Version])
		return err
	})
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		return Version{}, ErrDuplicate
	}
	return result, err
}

func (s *Store) Preview(ctx context.Context, scope DatasetScope, id string, version int, q Query) (Page, error) {
	parsed, err := s.loadVersion(ctx, scope, id, version)
	if err != nil {
		return Page{}, err
	}
	return parsed.Page(q)
}

func (s *Store) loadVersion(ctx context.Context, scope DatasetScope, id string, version int) (*CSV, error) {
	var data []byte
	var hash string
	var columns []Column
	var opt CSVOptions
	var count int
	err := s.catalog(ctx, scope, false, false, func(tx pgx.Tx) error {
		if !uuid.MatchString(id) {
			return ErrHidden
		}
		err := tx.QueryRow(ctx, `SELECT source,checksum,columns,dialect,literal_null,row_count
 FROM dataset_versions WHERE workspace_id=$1 AND project_id=$2 AND dataset_id=$3 AND version=$4`,
			scope.Workspace, scope.Project, id, version).Scan(&data, &hash, &columns, &opt.Dialect, &opt.LiteralNull, &count)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrHidden
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return verifyCSV(ctx, data, hash, columns, opt, count)
}

func verifyCSV(ctx context.Context, data []byte, hash string, columns []Column, opt CSVOptions, count int) (*CSV, error) {
	if checksum(data) != hash {
		return nil, ErrIntegrity
	}
	if opt.Dialect == "typed-v1" {
		return verifyTyped(ctx, data, hash, columns, count)
	}
	for i, col := range columns {
		if col.Type == "text" {
			opt.Text = append(opt.Text, i)
		}
	}
	parsed, err := Inspect(ctx, data, opt)
	if err != nil || parsed.Count != count || len(columns) != len(parsed.Columns) {
		return nil, ErrIntegrity
	}
	for i, col := range columns {
		if col != parsed.Columns[i] {
			return nil, ErrIntegrity
		}
	}
	return parsed, nil
}
