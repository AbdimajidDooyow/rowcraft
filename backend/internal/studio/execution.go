package studio

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type Dispatch struct {
	ID         string
	Generation int64
}

// Reserve briefly without holding locks over AMQP. Even confirmed messages
// become due again if no worker ever claimed them (e.g. after broker loss).
func (s *Store) Reserve(ctx context.Context) (Dispatch, error) {
	var d Dispatch
	err := s.db.QueryRow(ctx, `UPDATE profile_outbox SET generation=generation+1,due_at=clock_timestamp()+interval '5 seconds'
 WHERE job_id=(SELECT job_id FROM profile_outbox WHERE due_at<=clock_timestamp()
 ORDER BY due_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING job_id::text,generation`).Scan(&d.ID, &d.Generation)
	if errors.Is(err, pgx.ErrNoRows) {
		return Dispatch{}, nil
	}
	return d, err
}

func (s *Store) Confirm(ctx context.Context, d Dispatch) error {
	_, err := s.db.Exec(ctx, `UPDATE profile_outbox SET confirmed_at=clock_timestamp(),due_at=clock_timestamp()+interval '30 seconds'
 WHERE job_id=$1 AND generation=$2 AND due_at IS NOT NULL`, d.ID, d.Generation)
	return err
}

type Lease struct {
	Pipeline bool
	Plan     *Plan
	ID       string
	Number   int
}

func authorized(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var ws, actor, owner string
	err := tx.QueryRow(ctx, `SELECT workspace_id::text,actor,owner_name FROM profile_jobs j JOIN workspaces w ON w.id=j.workspace_id WHERE j.id=$1`, id).Scan(&ws, &actor, &owner)
	if err != nil || owner == actor {
		return err == nil, err
	}
	var role string
	err = tx.QueryRow(ctx, "SELECT role FROM memberships WHERE workspace_id=$1 AND username=$2 FOR SHARE", ws, actor).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return role == "editor", err
}

const leaseExpiry = "clock_timestamp()+interval '12 seconds'"

func (s *Store) Claim(ctx context.Context, id string) (Lease, error) {
	var l Lease
	if !uuid.MatchString(id) {
		return l, ErrHidden
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE profile_jobs SET state='running',attempt=attempt+1,lease_until=`+leaseExpiry+`
    WHERE id=$1 AND state='queued' AND available_at<=clock_timestamp() AND profiler IN ('full-v1','clean-v1','multi-v1')
    RETURNING id::text,attempt,plan,pipeline_id IS NOT NULL`, id).Scan(&l.ID, &l.Number, &l.Plan, &l.Pipeline)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO profile_attempts(job_id,attempt) VALUES($1,$2)", id, l.Number); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE profile_outbox SET due_at=NULL,generation=generation+1 WHERE job_id=$1", id); err != nil {
			return err
		}
		allowed, err := authorized(ctx, tx, id)
		if err != nil {
			return err
		}
		if !allowed {
			err = dispose(ctx, tx, l, nil, "access_revoked")
			l = Lease{}
		}
		return err
	})
	return l, err
}

// EnterNode records the current node before evaluation, scoped to this attempt.
func (s *Store) EnterNode(ctx context.Context, l Lease, index int) error {
	tag, err := s.db.Exec(ctx, `UPDATE profile_attempts a SET node_index=$3 FROM profile_jobs j
 WHERE j.id=$1 AND j.attempt=$2 AND j.state='running' AND j.lease_until>clock_timestamp()
 AND a.job_id=j.id AND a.attempt=j.attempt AND a.ended_at IS NULL AND a.node_index=$3-1`, l.ID, l.Number, index)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errExpired
	}
	return nil
}

func (s *Store) Renew(ctx context.Context, l Lease) (bool, error) {
	tag, err := s.db.Exec(ctx, `UPDATE profile_jobs j SET lease_until=`+leaseExpiry+`
 WHERE id=$1 AND attempt=$2 AND state='running' AND lease_until>clock_timestamp()
 AND (EXISTS(SELECT FROM workspaces WHERE id=j.workspace_id AND owner_name=j.actor)
 OR EXISTS(SELECT FROM memberships WHERE workspace_id=j.workspace_id AND username=j.actor AND role='editor'))`, l.ID, l.Number)
	return tag.RowsAffected() == 1, err
}

// The job row serializes publication, recovery and cancellation. Finish
// performs the final expiry comparison after any waits for membership locks.
func (s *Store) Finish(ctx context.Context, l Lease, result *Profile, outcome string) (bool, error) {
	return s.PublishJob(ctx, l, result, nil, outcome)
}

func (s *Store) PublishJob(ctx context.Context, l Lease, result *Profile, output *Output, outcome string) (bool, error) {
	won := false
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var n int
		var kind string
		err := tx.QueryRow(ctx, `SELECT attempt,profiler FROM profile_jobs WHERE id=$1 AND state='running' AND attempt=$2 FOR UPDATE`, l.ID, l.Number).Scan(&n, &kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		allowed, err := authorized(ctx, tx, l.ID)
		if err != nil {
			return err
		}
		if !allowed {
			result = nil
			outcome = "access_revoked"
		}
		var published any
		if outcome == "succeeded" {
			if kind == "clean-v1" || kind == multiEngine {
				if output == nil {
					return ErrIntegrity
				}
				if err := appendOutput(ctx, tx, l.ID, output); err != nil {
					return err
				}
				published = output
			} else {
				published = result
			}
		}
		if err = tx.QueryRow(ctx, "SELECT lease_until>clock_timestamp() FROM profile_jobs WHERE id=$1", l.ID).Scan(&won); err != nil {
			return err
		}
		if !won {
			return errExpired
		}
		return dispose(ctx, tx, l, published, outcome)
	})
	if errors.Is(err, errExpired) {
		return false, nil
	}
	return won && err == nil, err
}

var errExpired = errors.New("attempt expired before commit")

func appendOutput(ctx context.Context, tx pgx.Tx, id string, out *Output) error {
	// Serialize version allocation with replacement imports and invalidate stale deletion requests.
	if _, err := tx.Exec(ctx, `UPDATE projects p SET revision=revision+1 FROM profile_jobs j WHERE j.id=$1 AND p.workspace_id=j.workspace_id AND p.id=j.project_id`, id); err != nil {
		return err
	}
	return tx.QueryRow(ctx, `INSERT INTO dataset_versions(workspace_id,project_id,dataset_id,version,imported_by,request_key,request_digest,filename,row_count,dialect,literal_null,columns,source,checksum,parent,producer)
 SELECT j.workspace_id,j.project_id,j.dataset_id,(SELECT max(version)+1 FROM dataset_versions v WHERE (v.workspace_id,v.project_id,v.dataset_id)=(j.workspace_id,j.project_id,j.dataset_id)),j.actor,gen_random_uuid(),sha256(convert_to(j.plan::text,'UTF8')),CASE WHEN j.profiler='multi-v1' THEN 'combined.json' ELSE 'cleaned.json' END,$2,'typed-v1',true,$3,$4,$5,j.version,j.id FROM profile_jobs j WHERE id=$1 RETURNING version`, id, out.Counts[len(out.Counts)-1].Kept, out.columns, out.data, out.Checksum).Scan(&out.Version)
}

func (s *Store) Recover(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var l Lease
		err := tx.QueryRow(ctx, `SELECT id::text,attempt FROM profile_jobs WHERE state='running' AND lease_until<=clock_timestamp()
  ORDER BY lease_until LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&l.ID, &l.Number)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return dispose(ctx, tx, l, nil, "expired")
	})
}

func dispose(ctx context.Context, tx pgx.Tx, l Lease, result any, outcome string) error {
	if _, err := tx.Exec(ctx, `UPDATE profile_attempts SET outcome=$3,ended_at=clock_timestamp() WHERE job_id=$1 AND attempt=$2`, l.ID, l.Number, outcome); err != nil {
		return err
	}
	if (outcome == "transient" || outcome == "expired") && l.Number < 3 {
		_, err := tx.Exec(ctx, `WITH retry AS (
   UPDATE profile_jobs SET state='queued',lease_until=NULL,available_at=clock_timestamp()+(power(2,attempt-1)+random()*0.5)*interval '1 second'
   WHERE id=$1 RETURNING available_at)
   UPDATE profile_outbox SET due_at=retry.available_at,confirmed_at=NULL,generation=generation+1 FROM retry WHERE job_id=$1`, l.ID)
		return err
	}
	state := "failed"
	if outcome == "succeeded" {
		state = outcome
	}
	_, err := tx.Exec(ctx, `UPDATE profile_jobs SET state=$2,result=$3,finished_at=clock_timestamp(),lease_until=NULL WHERE id=$1`, l.ID, state, result)
	return err
}

func (s *Store) Source(ctx context.Context, l Lease) (*CSV, error) {
	return s.jobSource(ctx, l, false)
}

func (s *Store) SecondarySource(ctx context.Context, l Lease) (*CSV, error) {
	return s.jobSource(ctx, l, true)
}

func (s *Store) jobSource(ctx context.Context, l Lease, secondary bool) (*CSV, error) {
	var data []byte
	var hash string
	var columns []Column
	var opt CSVOptions
	var count int
	err := s.db.QueryRow(ctx, `SELECT v.source,v.checksum,v.columns,v.dialect,v.literal_null,v.row_count
 FROM profile_jobs j JOIN dataset_versions v ON (v.workspace_id,v.project_id)=(j.workspace_id,j.project_id)
 AND (v.dataset_id,v.version)=(CASE WHEN $3 THEN j.secondary_dataset_id ELSE j.dataset_id END,
                              CASE WHEN $3 THEN j.secondary_version ELSE j.version END)
 WHERE j.id=$1 AND j.attempt=$2 AND j.state='running' AND j.lease_until>clock_timestamp()`, l.ID, l.Number, secondary).Scan(&data, &hash, &columns, &opt.Dialect, &opt.LiteralNull, &count)
	if err != nil {
		return nil, err
	}
	return verifyCSV(ctx, data, hash, columns, opt, count)
}
