package studio

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrCapacity = errors.New("profile capacity reached")

type Attempt struct {
	Number    int        `json:"number"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
	Outcome   string     `json:"outcome"`
}

type Job struct {
	ID         string     `json:"id"`
	Dataset    string     `json:"dataset"`
	Version    int        `json:"version"`
	Profiler   string     `json:"profiler"`
	State      string     `json:"state"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	Attempts   []Attempt  `json:"attempts"`
	Progress   int        `json:"progress"`
	Result     *Profile   `json:"result"`
}

type Input struct {
	Dataset string
	Version int
}

func (s *Store) Submit(ctx context.Context, scope DatasetScope, in Input, key string) (Job, error) {
	var id string
	if !uuid.MatchString(key) {
		return Job{}, &CSVError{"invalid_key", 0}
	}
	if !uuid.MatchString(in.Dataset) || in.Version < 1 {
		return Job{}, ErrHidden
	}
	err := s.catalog(ctx, scope, true, true, func(tx pgx.Tx) error {
		ws, p := scope.Workspace, scope.Project
		var actor string
		if err := tx.QueryRow(ctx, "SELECT username FROM sessions WHERE digest=$1", digest(scope.Token)).Scan(&actor); err != nil {
			return err
		}
		var previous Input
		err := tx.QueryRow(ctx, `SELECT id::text,dataset_id::text,version FROM profile_jobs
  WHERE workspace_id=$1 AND project_id=$2 AND actor=$3 AND request_key=$4`, ws, p, actor, key).Scan(&id, &previous.Dataset, &previous.Version)
		if err == nil {
			if previous != in {
				return ErrReplay
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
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
		err = tx.QueryRow(ctx, `INSERT INTO profile_jobs(workspace_id,project_id,dataset_id,version,actor,request_key)
  SELECT workspace_id,project_id,dataset_id,version,$5,$6 FROM dataset_versions
  WHERE workspace_id=$1 AND project_id=$2 AND dataset_id=$3 AND version=$4 RETURNING id::text`,
			ws, p, in.Dataset, in.Version, actor, key).Scan(&id)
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
	return s.Job(ctx, scope, in, id, false)
}

// An empty ID reads the latest request for this exact version.
func (s *Store) Job(ctx context.Context, scope DatasetScope, in Input, id string, cancel bool) (Job, error) {
	var job Job
	if !uuid.MatchString(in.Dataset) || in.Version < 1 || (id != "" || cancel) && !uuid.MatchString(id) {
		return job, ErrHidden
	}
	err := s.catalog(ctx, scope, cancel, false, func(tx pgx.Tx) error {
		args := []any{scope.Workspace, scope.Project, in.Dataset, in.Version}
		const pinned = "workspace_id=$1 AND project_id=$2 AND dataset_id=$3 AND version=$4"
		filter := pinned
		if id != "" {
			filter += " AND id=$5"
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
		err := tx.QueryRow(ctx, `SELECT id::text,dataset_id::text,version,profiler,state,created_at,finished_at,result,
   coalesce((SELECT jsonb_agg(jsonb_build_object('number',attempt,'startedAt',started_at,'endedAt',ended_at,'outcome',outcome) ORDER BY attempt)
    FROM profile_attempts WHERE job_id=j.id),'[]')
   FROM profile_jobs j WHERE `+filter+" ORDER BY created_at DESC,id LIMIT 1", args...).Scan(&job.ID, &job.Dataset, &job.Version, &job.Profiler, &job.State, &job.CreatedAt, &job.FinishedAt, &job.Result, &job.Attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			if id != "" {
				return ErrHidden
			}
			var exists bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM dataset_versions WHERE "+pinned+")", args...).Scan(&exists); err != nil {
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
