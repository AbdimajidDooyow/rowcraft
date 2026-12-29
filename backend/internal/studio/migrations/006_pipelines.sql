CREATE TABLE pipeline_revisions (
  workspace_id uuid NOT NULL,
  project_id uuid NOT NULL,
  pipeline_id uuid NOT NULL DEFAULT gen_random_uuid(),
  revision integer NOT NULL CHECK (revision > 0),
  PRIMARY KEY (workspace_id, project_id, pipeline_id, revision),
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  actor text NOT NULL REFERENCES principals,
  request_key uuid NOT NULL,
  UNIQUE (workspace_id, project_id, actor, request_key),
  dataset_id uuid NOT NULL,
  version integer NOT NULL,
  FOREIGN KEY (workspace_id, project_id, dataset_id, version)
    REFERENCES dataset_versions ON DELETE CASCADE,
  graph jsonb NOT NULL CHECK (jsonb_typeof(graph)='object' AND octet_length(graph::text)<=131072)
);

ALTER TABLE profile_jobs
  ADD COLUMN pipeline_id uuid,
  ADD COLUMN pipeline_revision integer,
  ADD CHECK ((pipeline_id IS NULL AND pipeline_revision IS NULL) OR
             (pipeline_id IS NOT NULL AND pipeline_revision IS NOT NULL AND profiler='clean-v1')),
  ADD FOREIGN KEY (workspace_id, project_id, pipeline_id, pipeline_revision)
    REFERENCES pipeline_revisions;
CREATE INDEX pipeline_runs ON profile_jobs
  (workspace_id, project_id, pipeline_id, pipeline_revision, created_at DESC, id)
  WHERE pipeline_id IS NOT NULL;

-- Zero is input verification. Each transformation advances once, then output.
ALTER TABLE profile_attempts ADD COLUMN node_index integer
  NOT NULL DEFAULT 0 CHECK (node_index BETWEEN 0 AND 17);
