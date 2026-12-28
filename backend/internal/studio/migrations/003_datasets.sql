CREATE TABLE datasets (
  workspace_id uuid NOT NULL,
  project_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT gen_random_uuid(),
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100 AND btrim(name) <> ''),
  PRIMARY KEY (workspace_id, project_id, id),
  FOREIGN KEY (workspace_id, project_id) REFERENCES projects ON DELETE CASCADE,
  UNIQUE (workspace_id, project_id, name)
);

CREATE TABLE dataset_versions (
  workspace_id uuid NOT NULL,
  project_id uuid NOT NULL,
  dataset_id uuid NOT NULL,
  version integer NOT NULL CHECK (version > 0),
  imported_by text NOT NULL REFERENCES principals,
  request_key uuid NOT NULL,
  request_digest bytea NOT NULL CHECK (octet_length(request_digest) = 32),
  filename text NOT NULL CHECK (char_length(filename) BETWEEN 5 AND 255),
  created_at timestamptz NOT NULL DEFAULT now(),
  row_count integer NOT NULL CHECK (row_count BETWEEN 1 AND 50000),
  dialect text NOT NULL CHECK (dialect IN ('comma','semicolon','tab')),
  literal_null boolean NOT NULL,
  columns jsonb NOT NULL CHECK (jsonb_array_length(columns) BETWEEN 1 AND 128),
  source bytea NOT NULL CHECK (octet_length(source) BETWEEN 1 AND 4194304),
  checksum text NOT NULL CHECK (checksum = encode(sha256(source), 'hex')),
  PRIMARY KEY (workspace_id, project_id, dataset_id, version),
  FOREIGN KEY (workspace_id, project_id, dataset_id) REFERENCES datasets ON DELETE CASCADE,
  UNIQUE (workspace_id, project_id, imported_by, request_key)
);
