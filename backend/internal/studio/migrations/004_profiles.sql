CREATE TABLE profile_jobs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL,
  project_id uuid NOT NULL,
  dataset_id uuid NOT NULL,
  version integer NOT NULL,
  FOREIGN KEY (workspace_id, project_id, dataset_id, version)
    REFERENCES dataset_versions ON DELETE CASCADE,
  actor text NOT NULL REFERENCES principals,
  request_key uuid NOT NULL,
  UNIQUE (workspace_id, project_id, actor, request_key),
  profiler text NOT NULL DEFAULT 'full-v1',
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','running','canceled','succeeded','failed')),
  attempt integer NOT NULL DEFAULT 0 CHECK (attempt BETWEEN 0 AND 3),
  available_at timestamptz NOT NULL DEFAULT now(),
  lease_until timestamptz,
  finished_at timestamptz,
  result jsonb,
  CHECK ((state='running') = (lease_until IS NOT NULL)),
  CHECK ((state IN ('succeeded','failed','canceled')) = (finished_at IS NOT NULL)),
  CHECK ((state='succeeded') = (result IS NOT NULL)),
  CHECK (result IS NULL OR (jsonb_typeof(result)='object' AND octet_length(result::text)<=524288))
);
CREATE INDEX profile_history ON profile_jobs (workspace_id,project_id,dataset_id,version,created_at DESC);
CREATE INDEX profile_expiry ON profile_jobs (lease_until) WHERE state='running';
CREATE INDEX profile_capacity ON profile_jobs (workspace_id,actor) WHERE finished_at IS NULL;

CREATE TABLE profile_attempts (
  job_id uuid NOT NULL REFERENCES profile_jobs ON DELETE CASCADE,
  attempt integer NOT NULL CHECK (attempt BETWEEN 1 AND 3),
  started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  ended_at timestamptz,
  outcome text NOT NULL DEFAULT 'running' CHECK (outcome IN
    ('running','succeeded','canceled','expired','transient','access_revoked','integrity','resource_limit','timeout')),
  CHECK ((outcome='running') = (ended_at IS NULL)),
  PRIMARY KEY (job_id,attempt)
);

-- One reusable dispatch intent per job. The generation fences late confirms.
CREATE TABLE profile_outbox (
  job_id uuid PRIMARY KEY REFERENCES profile_jobs ON DELETE CASCADE,
  generation bigint NOT NULL DEFAULT 0,
  due_at timestamptz DEFAULT now(),
  confirmed_at timestamptz
);
CREATE INDEX profile_due ON profile_outbox (due_at) WHERE due_at IS NOT NULL;
