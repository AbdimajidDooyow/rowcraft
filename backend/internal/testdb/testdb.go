// Package testdb gives each integration test a private, disposable PostgreSQL schema.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func URL(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("ROWCRAFT_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set ROWCRAFT_TEST_DATABASE_URL to a disposable PostgreSQL database")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" {
		t.Fatal("expected PostgreSQL test URL")
	}
	db, err := pgx.Connect(t.Context(), raw)
	if err != nil {
		t.Fatal("test database unavailable")
	}
	var database string
	if err := db.QueryRow(t.Context(), "SELECT current_database()").Scan(&database); err != nil || database == "rowcraft_dev" {
		db.Close(t.Context())
		t.Fatal("refusing to run tests against the development database or an unidentified database")
	}
	var b [12]byte
	rand.Read(b[:])
	schema := "test_" + hex.EncodeToString(b[:])
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		defer db.Close(ctx)
		if _, err := db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("test schema cleanup failed")
		}
	})
	if _, err = db.Exec(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}
