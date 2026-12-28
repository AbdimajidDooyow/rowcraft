-- Executed as the local bootstrap operator after admin migrate.
BEGIN;
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'rowcraft_api') THEN
    EXECUTE format('CREATE ROLE rowcraft_api LOGIN PASSWORD %L',
                   pg_read_file('/run/secrets/api_password'));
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
COMMIT;
