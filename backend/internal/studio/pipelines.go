package studio

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type RevisionRef struct {
	Pipeline string `json:"pipeline"`
	Revision int    `json:"revision"`
}

type Definition struct {
	Name    string `json:"name"`
	Example Input  `json:"example"`
	Graph   Graph  `json:"graph"`
}

type RevisionInfo struct {
	RevisionRef
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

type RunInfo struct {
	ID string `json:"id"`
	Input
	CreatedAt time.Time `json:"createdAt"`
	State     string    `json:"state"`
}

type Revision struct {
	RevisionRef
	Definition
	Columns []Column  `json:"columns"`
	Runs    []RunInfo `json:"runs"`
}

type Binding struct {
	Input
	Slot string `json:"slot"`
}

func schema(ctx context.Context, tx pgx.Tx, s DatasetScope, in Input) ([]Column, error) {
	if in.Dataset == "" || in.Version < 1 {
		return nil, &CSVError{"missing_binding", 0}
	}
	if !uuid.MatchString(in.Dataset) || in.Version > 2147483647 {
		return nil, ErrHidden
	}
	var cols []Column
	err := tx.QueryRow(ctx, `SELECT columns FROM dataset_versions WHERE workspace_id=$1 AND project_id=$2 AND dataset_id=$3 AND version=$4`, s.Workspace, s.Project, in.Dataset, in.Version).Scan(&cols)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrHidden
	}
	return cols, err
}

func (s *Store) Revisions(ctx context.Context, scope DatasetScope) ([]RevisionInfo, error) {
	list := []RevisionInfo{}
	err := s.catalog(ctx, scope, false, false, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT pipeline_id::text,revision,name,created_at FROM pipeline_revisions
   WHERE workspace_id=$1 AND project_id=$2 ORDER BY created_at DESC,pipeline_id,revision DESC`, scope.Workspace, scope.Project)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var i RevisionInfo
			if err = rows.Scan(&i.Pipeline, &i.Revision, &i.Name, &i.CreatedAt); err != nil {
				return err
			}
			list = append(list, i)
		}
		return rows.Err()
	})
	return list, err
}

func revision(ctx context.Context, tx pgx.Tx, scope DatasetScope, ref RevisionRef) (Revision, error) {
	r := Revision{RevisionRef: ref}
	if !uuid.MatchString(ref.Pipeline) || ref.Revision < 1 || ref.Revision > 2147483647 {
		return r, ErrHidden
	}
	err := tx.QueryRow(ctx, `SELECT name,graph,dataset_id::text,version,columns FROM pipeline_revisions
 JOIN dataset_versions USING(workspace_id,project_id,dataset_id,version)
 WHERE workspace_id=$1 AND project_id=$2 AND pipeline_id=$3 AND revision=$4`, scope.Workspace, scope.Project, ref.Pipeline, ref.Revision).
		Scan(&r.Name, &r.Graph, &r.Example.Dataset, &r.Example.Version, &r.Columns)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrHidden
	}
	return r, err
}

func (s *Store) Revision(ctx context.Context, scope DatasetScope, ref RevisionRef) (Revision, error) {
	var r Revision
	err := s.catalog(ctx, scope, false, false, func(tx pgx.Tx) error {
		var err error
		r, err = revision(ctx, tx, scope, ref)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id::text,dataset_id::text,version,created_at,state FROM profile_jobs
   WHERE workspace_id=$1 AND project_id=$2 AND pipeline_id=$3 AND pipeline_revision=$4 ORDER BY created_at DESC,id`, scope.Workspace, scope.Project, ref.Pipeline, ref.Revision)
		if err != nil {
			return err
		}
		defer rows.Close()
		r.Runs = []RunInfo{}
		for rows.Next() {
			var i RunInfo
			if err = rows.Scan(&i.ID, &i.Dataset, &i.Version, &i.CreatedAt, &i.State); err != nil {
				return err
			}
			r.Runs = append(r.Runs, i)
		}
		return rows.Err()
	})
	return r, err
}

func (s *Store) SaveRevision(ctx context.Context, scope DatasetScope, base RevisionRef, d Definition, key string) (RevisionInfo, error) {
	var info RevisionInfo
	err := s.catalog(ctx, scope, true, true, func(tx pgx.Tx) error {
		if !uuid.MatchString(key) {
			return &CSVError{"invalid_key", 0}
		}
		if !validLabel(d.Name) {
			return ErrName
		}
		cols, err := schema(ctx, tx, scope, d.Example)
		if err != nil {
			return err
		}
		if _, err = d.Graph.compile(cols); err != nil {
			return err
		}
		ws, p := scope.Workspace, scope.Project
		var actor string
		if err = tx.QueryRow(ctx, "SELECT username FROM sessions WHERE digest=$1", digest(scope.Token)).Scan(&actor); err != nil {
			return err
		}
		var old Definition
		err = tx.QueryRow(ctx, `SELECT pipeline_id::text,revision,created_at,name,graph,dataset_id::text,version FROM pipeline_revisions
   WHERE workspace_id=$1 AND project_id=$2 AND actor=$3 AND request_key=$4`, ws, p, actor, key).
			Scan(&info.Pipeline, &info.Revision, &info.CreatedAt, &old.Name, &old.Graph, &old.Example.Dataset, &old.Example.Version)
		info.Name = d.Name
		if err == nil {
			if !reflect.DeepEqual(d, old) || info.Revision != base.Revision+1 || (base.Pipeline != "" && info.Pipeline != base.Pipeline) {
				return ErrReplay
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if base.Pipeline != "" {
			if !uuid.MatchString(base.Pipeline) {
				return ErrHidden
			}
			var latest int
			err = tx.QueryRow(ctx, `SELECT revision FROM pipeline_revisions WHERE workspace_id=$1 AND project_id=$2 AND pipeline_id=$3 ORDER BY revision DESC LIMIT 1`, ws, p, base.Pipeline).Scan(&latest)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrHidden
			}
			if err != nil {
				return err
			}
			if latest != base.Revision {
				return ErrStale
			}
		} else if base.Revision != 0 {
			return ErrStale
		}
		err = tx.QueryRow(ctx, `INSERT INTO pipeline_revisions(workspace_id,project_id,pipeline_id,revision,name,graph,dataset_id,version,actor,request_key)
   VALUES ($1,$2,coalesce(nullif($3,'')::uuid,gen_random_uuid()),$4,$5,$6,$7,$8,$9,$10)
   RETURNING pipeline_id::text,revision,created_at`, ws, p, base.Pipeline, base.Revision+1, d.Name, d.Graph, d.Example.Dataset, d.Example.Version, actor, key).
			Scan(&info.Pipeline, &info.Revision, &info.CreatedAt)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE projects SET revision=revision+1 WHERE workspace_id=$1 AND id=$2", ws, p)
		return err
	})
	return info, err
}

func (s *Store) RunPipeline(ctx context.Context, scope DatasetScope, ref RevisionRef, b Binding, key string) (Job, error) {
	if b.Slot == "" || b.Dataset == "" || b.Version < 1 {
		return Job{}, &CSVError{"missing_binding", 0}
	}
	return s.submit(ctx, scope, b.Input, key, nil, &ref, b.Slot)
}

func bind(ctx context.Context, tx pgx.Tx, scope DatasetScope, ref RevisionRef, in Input, slot string) (*Plan, error) {
	r, err := revision(ctx, tx, scope, ref)
	if err != nil {
		return nil, err
	}
	if slot != r.Graph.Slot {
		return nil, &CSVError{"missing_binding", 0}
	}
	cols, err := schema(ctx, tx, scope, in)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(cols, r.Columns) {
		return nil, &CSVError{"incompatible_schema", 0}
	}
	return r.Graph.compile(cols)
}
