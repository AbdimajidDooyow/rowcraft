CREATE TABLE principals (
  username text PRIMARY KEY CHECK (username ~ '^[a-z][a-z0-9_-]{0,31}$'),
  key_digest bytea NOT NULL UNIQUE CHECK (octet_length(key_digest) = 32)
);

CREATE TABLE sessions (
  digest bytea PRIMARY KEY CHECK (octet_length(digest) = 32),
  username text NOT NULL REFERENCES principals,
  expires_at timestamptz NOT NULL DEFAULT (now() + interval '8 hours')
);
CREATE INDEX sessions_user ON sessions (username);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE workspaces (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_name text NOT NULL UNIQUE REFERENCES principals
);

CREATE TABLE memberships (
  workspace_id uuid NOT NULL REFERENCES workspaces,
  username text NOT NULL REFERENCES principals,
  role text NOT NULL CHECK (role IN ('reader', 'editor')),
  PRIMARY KEY (workspace_id, username)
);
CREATE INDEX memberships_user ON memberships (username);
