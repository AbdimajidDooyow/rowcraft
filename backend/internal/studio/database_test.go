package studio

import (
	"errors"
	"testing"

	"rowcraft/internal/testdb"
)

func TestUpgrade(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.apply(ctx, files[:1]); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Provision(ctx, "Invalid name", false); err == nil {
		t.Fatal("invalid operator input accepted")
	}
	key, err := s.Provision(ctx, "alice", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Provision(ctx, "bob", false); err != nil {
		t.Fatal(err)
	}
	if err = s.SetRole(ctx, "bob", "alice", "reader"); err != nil {
		t.Fatal(err)
	}
	token, err := s.SignIn(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	spaces, err := s.Workspaces(ctx, token)
	if err != nil || len(spaces) != 2 || spaces[0].Role != "owner" || spaces[1].Role != "reader" {
		t.Fatal("upgrade lost access records", err)
	}
	if _, err = s.ChangeProject(ctx, token, spaces[0].ID, Change{Name: "first"}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"INSERT INTO projects(workspace_id,name) VALUES(gen_random_uuid(),'orphan')",
		"UPDATE projects SET revision=0",
		"UPDATE memberships SET role='owner'",
		"UPDATE sessions SET digest='invalid'",
	} {
		if _, err = s.db.Exec(ctx, sql); err == nil {
			t.Errorf("constraint missing: %s", sql)
		}
	}
	if _, err = s.db.Exec(ctx, "UPDATE sessions SET expires_at=now()"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Workspaces(ctx, token); !errors.Is(err, ErrSession) {
		t.Fatal("expired session accepted")
	}
}

func TestMigrationRollback(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.db.Exec(ctx, "CREATE TABLE projects (existing integer)"); err != nil {
		t.Fatal(err)
	}
	if s.Migrate(ctx) == nil {
		t.Fatal("expected a name collision on the second migration")
	}
	var clean bool
	err = s.db.QueryRow(ctx, `SELECT to_regclass('principals') IS NULL AND
		to_regclass('schema_migrations') IS NULL AND to_regclass('projects') IS NOT NULL`).Scan(&clean)
	if err != nil || !clean {
		t.Fatal("migration rollback left partial state", err)
	}
}
