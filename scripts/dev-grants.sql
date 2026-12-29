-- Executed as the local bootstrap operator after admin migrate.
BEGIN;
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'rowcraft_api') THEN
    EXECUTE format('CREATE ROLE rowcraft_api LOGIN PASSWORD %L',
                   pg_read_file('/run/secrets/api_password'));
  END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'rowcraft_worker') THEN
    EXECUTE format('CREATE ROLE rowcraft_worker LOGIN PASSWORD %L',
                   pg_read_file('/run/secrets/worker_password'));
  END IF;
END $$;

REVOKE ALL ON DATABASE rowcraft_dev FROM PUBLIC;
GRANT CONNECT ON DATABASE rowcraft_dev TO rowcraft_api;
GRANT USAGE ON SCHEMA public TO rowcraft_api;
GRANT SELECT ON principals, workspaces, sessions, memberships, projects TO rowcraft_api;
GRANT INSERT, DELETE ON sessions, projects TO rowcraft_api;
GRANT SELECT, INSERT ON datasets, dataset_versions TO rowcraft_api;
GRANT UPDATE (name, revision) ON projects TO rowcraft_api;
-- FOR SHARE requires UPDATE privilege on at least one column.
GRANT UPDATE (username) ON principals TO rowcraft_api;
GRANT UPDATE (role) ON memberships TO rowcraft_api;
GRANT UPDATE (digest) ON sessions TO rowcraft_api;
GRANT CONNECT ON DATABASE rowcraft_dev TO rowcraft_worker;
GRANT USAGE ON SCHEMA public TO rowcraft_worker;
GRANT SELECT ON workspaces, memberships, dataset_versions TO rowcraft_worker;
GRANT UPDATE (role) ON memberships TO rowcraft_worker;
GRANT SELECT ON profile_jobs, profile_attempts, profile_outbox TO rowcraft_api, rowcraft_worker;
GRANT INSERT ON profile_jobs, profile_outbox TO rowcraft_api;
GRANT UPDATE (state, finished_at, lease_until) ON profile_jobs TO rowcraft_api;
GRANT UPDATE (due_at) ON profile_outbox TO rowcraft_api;
GRANT UPDATE (outcome, ended_at) ON profile_attempts TO rowcraft_api, rowcraft_worker;
GRANT UPDATE (state, attempt, lease_until, available_at, finished_at, result) ON profile_jobs TO rowcraft_worker;
GRANT INSERT ON profile_attempts TO rowcraft_worker;
GRANT UPDATE ON profile_outbox TO rowcraft_worker;
GRANT INSERT ON dataset_versions TO rowcraft_worker;
GRANT SELECT, UPDATE (revision) ON projects TO rowcraft_worker;
GRANT SELECT, INSERT ON pipeline_revisions TO rowcraft_api;
GRANT UPDATE (node_index) ON profile_attempts TO rowcraft_worker;
COMMIT;
