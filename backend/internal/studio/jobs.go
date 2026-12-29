package studio

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrCapacity = errors.New("profile capacity reached")

type Attempt struct {
	NodeIndex int        `json:"nodeIndex"`
	Number    int        `json:"number"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
	Outcome   string     `json:"outcome"`
}

type Job struct {
	Secondary  *Input       `json:"secondary,omitempty"`
	Pipeline   *RevisionRef `json:"pipeline,omitempty"`
	Plan       *Plan        `json:"plan,omitempty"`
	Output     *Output      `json:"output,omitempty"`
	ID         string       `json:"id"`
	Dataset    string       `json:"dataset"`
	Version    int          `json:"version"`
	Profiler   string       `json:"profiler"`
	State      string       `json:"state"`
	CreatedAt  time.Time    `json:"createdAt"`
	FinishedAt *time.Time   `json:"finishedAt"`
	Attempts   []Attempt    `json:"attempts"`
	Progress   int          `json:"progress"`
	Result     *Profile     `json:"result"`
}

type Input struct {
	Dataset string `json:"dataset"`
	Version int    `json:"version"`
}

func (s *Store) Submit(ctx context.Context, scope DatasetScope, in Input, key string) (Job, error) {
	return s.SubmitPlan(ctx, scope, in, key, nil)
}

func (s *Store) SubmitPlan(ctx context.Context, scope DatasetScope, in Input, key string, plan *Plan) (Job, error) {
	return s.submit(ctx, scope, in, key, plan, nil, nil)
}

const pipelineJSON = "CASE WHEN pipeline_id IS NOT NULL THEN jsonb_build_object('pipeline',pipeline_id,'revision',pipeline_revision) END"

func (s *Store) submit(ctx context.Context, scope DatasetScope, in Input, key string, plan *Plan, ref *RevisionRef, binding *Binding) (Job, error) {
	kind := "full-v1"
	if plan != nil || ref != nil {
		kind = "clean-v1"
	}
	var id string
	if !uuid.MatchString(key) {
		return Job{}, &CSVError{"invalid_key", 0}
	}
	if !uuid.MatchString(in.Dataset) || in.Version < 1 || in.Version > 2147483647 {
		return Job{}, ErrHidden
	}
	err := s.catalog(ctx, scope, true, true, func(tx pgx.Tx) error {
		ws, p := scope.Workspace, scope.Project
		var actor string
		if err := tx.QueryRow(ctx, "SELECT username FROM sessions WHERE digest=$1", digest(scope.Token)).Scan(&actor); err != nil {
			return err
		}
		var pipeline, rev any
		var secondary *Input
		if ref != nil {
			var err error
			plan, err = bind(ctx, tx, scope, *ref, *binding)
			if err != nil {
				return err
			}
			pipeline, rev = ref.Pipeline, ref.Revision
			if binding.Secondary != nil {
				secondary = &binding.Secondary.Input
				kind = multiEngine
			}
		}
		var prior *RevisionRef
		var previous Input
		var previousSecondary *Input
		var original *Plan
		err := tx.QueryRow(ctx, `SELECT id::text,dataset_id::text,version,plan,`+pipelineJSON+`,`+secondaryJSON+` FROM profile_jobs
  WHERE workspace_id=$1 AND project_id=$2 AND actor=$3 AND request_key=$4`, ws, p, actor, key).Scan(&id, &previous.Dataset, &previous.Version, &original, &prior, &previousSecondary)
		if err == nil {
			if previous != in || !reflect.DeepEqual(previousSecondary, secondary) || !reflect.DeepEqual(prior, ref) || !reflect.DeepEqual(original, plan) {
				return ErrReplay
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if plan != nil && ref == nil {
			schema, err := schema(ctx, tx, scope, in)
			if err != nil {
				return err
			}
			if _, err = plan.compile(schema); err != nil {
				return err
			}
		}
		// Serialize admission across projects in the same workspace.
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,4))", ws); err != nil {
			return err
		}
		var full bool
		if err = tx.QueryRow(ctx, `SELECT count(*)>=16 OR count(*) FILTER(WHERE actor=$2)>=8
   FROM profile_jobs WHERE workspace_id=$1 AND finished_at IS NULL`, ws, actor).Scan(&full); err != nil {
			return err
		}
		if full {
			return ErrCapacity
		}
		secondaryDataset, secondaryVersion := secondaryValues(secondary)
		err = tx.QueryRow(ctx, `INSERT INTO profile_jobs(workspace_id,project_id,dataset_id,version,actor,request_key,profiler,plan,pipeline_id,pipeline_revision,secondary_dataset_id,secondary_version)
  SELECT workspace_id,project_id,dataset_id,version,$5,$6,$7,$8,$9,$10,$11,$12 FROM dataset_versions
  WHERE workspace_id=$1 AND project_id=$2 AND dataset_id=$3 AND version=$4 RETURNING id::text`,
			ws, p, in.Dataset, in.Version, actor, key, kind, plan, pipeline, rev, secondaryDataset, secondaryVersion).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrHidden
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO profile_outbox(job_id) VALUES ($1)", id)
		return err
	})
	if err != nil {
		return Job{}, err
	}
	return s.ReadJob(ctx, scope, in, id, false, kind)
}

// An empty ID reads the latest request for this exact version.
func (s *Store) Job(ctx context.Context, scope DatasetScope, in Input, id string, cancel bool) (Job, error) {
	return s.ReadJob(ctx, scope, in, id, cancel, "full-v1")
}

func (s *Store) ReadJob(ctx context.Context, scope DatasetScope, in Input, id string, cancel bool, kind string) (Job, error) {
	var job Job
	if !uuid.MatchString(in.Dataset) || in.Version < 1 || (id != "" || cancel) && !uuid.MatchString(id) {
		return job, ErrHidden
	}
	err := s.catalog(ctx, scope, cancel, false, func(tx pgx.Tx) error {
		args := []any{scope.Workspace, scope.Project, in.Dataset, in.Version}
		const pinned = "workspace_id=$1 AND project_id=$2 AND dataset_id=$3 AND version=$4"
		filter := pinned + " AND profiler=$5"
		args = append(args, kind)
		if id != "" {
			if kind == "clean-v1" {
				filter = pinned + " AND profiler IN ($5,'multi-v1')"
			}
			filter += " AND id=$6"
			args = append(args, id)
		}
		if cancel {
			tag, err := tx.Exec(ctx, "UPDATE profile_jobs SET state='canceled',finished_at=clock_timestamp(),lease_until=NULL WHERE finished_at IS NULL AND "+filter, args...)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 1 {
				if _, err = tx.Exec(ctx, "UPDATE profile_attempts SET ended_at=clock_timestamp(),outcome='canceled' WHERE job_id=$1 AND ended_at IS NULL", id); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "UPDATE profile_outbox SET due_at=NULL WHERE job_id=$1", id); err != nil {
					return err
				}
			}
		}
		err := tx.QueryRow(ctx, `SELECT id::text,dataset_id::text,version,profiler,state,created_at,finished_at,plan,`+pipelineJSON+`,CASE WHEN profiler='full-v1' THEN result END,CASE WHEN profiler IN ('clean-v1','multi-v1') THEN result END,`+secondaryJSON+`,
   coalesce((SELECT jsonb_agg(jsonb_build_object('nodeIndex',node_index,'number',attempt,'startedAt',started_at,'endedAt',ended_at,'outcome',outcome) ORDER BY attempt)
    FROM profile_attempts WHERE job_id=j.id),'[]')
   FROM profile_jobs j WHERE `+filter+" ORDER BY created_at DESC,id LIMIT 1", args...).Scan(&job.ID, &job.Dataset, &job.Version, &job.Profiler, &job.State, &job.CreatedAt, &job.FinishedAt, &job.Plan, &job.Pipeline, &job.Result, &job.Output, &job.Secondary, &job.Attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			if id != "" {
				return ErrHidden
			}
			var exists bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM dataset_versions WHERE "+pinned+")", args[:4]...).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrHidden
			}
			return nil
		}
		return err
	})
	if job.State == "succeeded" {
		job.Progress = 100
	}
	return job, err
}
