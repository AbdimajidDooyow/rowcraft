package studio

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"rowcraft/internal/testdb"
)

func TestCleanPublication(t *testing.T) {
	ctx := t.Context()
	engine := os.Getenv("ROWCRAFT_DUCKDB")
	if engine == "" {
		t.Skip("requires DuckDB")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(ctx, testdb.URL(t))
	must(err)
	defer s.Close()
	files, err := migrations.ReadDir("migrations")
	must(err)
	must(s.apply(ctx, files[:4]))
	key, err := s.Provision(ctx, "alice", false)
	must(err)
	token, err := s.SignIn(ctx, key)
	must(err)
	spaces, err := s.Workspaces(ctx, token)
	must(err)
	p, err := s.ChangeProject(ctx, token, spaces[0].ID, Change{Name: "clean"})
	must(err)
	scope := DatasetScope{token, spaces[0].ID, p.ID}
	data := []byte("id,x\n001, 2.00\n001,1\n002,invalid\n003,\\N\n004,\n")
	first, err := s.Publish(ctx, scope, "11111111-0000-0000-0000-000000000000", Import{Name: "a", Filename: "a.csv", Checksum: checksum(data)}, data)
	must(err)
	must(s.Migrate(ctx))
	must(s.Migrate(ctx))
	in := Input{first.Dataset, 1}
	draft := Plan{Engine: "clean-v1", Steps: []Step{}}
	review, err := s.Review(ctx, scope, in, draft)
	must(err)
	if len(review.Suggestions) != 2 || *review.Suggestions[0].After != "2.00" || review.Suggestions[0].Row != 1 {
		t.Fatal("bad evidence")
	}
	draft.Steps = []Step{review.Suggestions[0].Step,
		{Op: "cast", Column: "x", Target: "decimal", Mode: "reject"},
		{Op: "deduplicate", Columns: []string{"id"}},
		{Op: "filter", Column: "x", Mode: "gt", Value: literal("1.5")}}
	run := func(i int) (Lease, *Output) {
		t.Helper()
		job, err := s.SubmitPlan(ctx, scope, in, fmt.Sprintf("99999999-0000-0000-0000-%012d", i), &draft)
		must(err)
		l, err := s.Claim(ctx, job.ID)
		must(err)
		source, err := s.Source(ctx, l)
		must(err)
		out, err := source.Clean(ctx, *l.Plan, engine, 128, func(int) {})
		must(err)
		return l, out
	}
	publish := func(l Lease, o *Output, want bool) {
		t.Helper()
		won, err := s.PublishJob(ctx, l, nil, o, "succeeded")
		must(err)
		if won != want {
			t.Fatal("incorrect fence")
		}
	}
	l, out := run(1)
	_, err = s.ReadJob(ctx, scope, in, l.ID, true, "clean-v1")
	must(err)
	publish(l, out, false)
	l, out = run(2)
	_, err = s.db.Exec(ctx, "UPDATE profile_jobs SET lease_until=now() WHERE id=$1", l.ID)
	must(err)
	publish(l, out, false)
	must(s.Recover(ctx))
	_, err = s.db.Exec(ctx, "UPDATE profile_jobs SET available_at=now() WHERE id=$1", l.ID)
	must(err)
	fresh, err := s.Claim(ctx, l.ID)
	must(err)
	publish(fresh, out, true)
	publish(l, out, false)
	publish(fresh, out, false)
	job, err := s.ReadJob(ctx, scope, in, l.ID, false, "clean-v1")
	must(err)
	if job.Output.Version != 2 || job.Output.Counts[1] != (Counts{5, 3, 0, 2, 2}) || job.Output.Counts[3] != (Counts{2, 1, 1, 0, 0}) {
		t.Fatal(job.Output)
	}
	draft = *job.Plan
	second, replay := run(3)
	publish(second, replay, true)
	a, err := s.Preview(ctx, scope, in.Dataset, 2, Query{Limit: 5})
	must(err)
	b, err := s.Preview(ctx, scope, in.Dataset, 3, Query{Limit: 5})
	must(err)
	if !reflect.DeepEqual(a, b) || a.Total != 1 || a.Columns[1].Type != "decimal" || *a.Rows[0].Values[0] != "001" || *a.Rows[0].Values[1] != "2.00" || replay.Checksum != out.Checksum {
		t.Fatal("typed replay")
	}
	versions, err := s.Versions(ctx, scope)
	must(err)
	if len(versions) != 3 || *versions[0].Producer != second.ID || *versions[0].Parent != 1 || versions[2].Checksum != checksum(data) {
		t.Fatal("lineage or input changed")
	}
	original, err := s.loadVersion(ctx, scope, in.Dataset, 1)
	must(err)
	if original.Checksum != checksum(data) || *original.rows[0][1] != " 2.00" {
		t.Fatal("lost input")
	}
	if _, err = s.db.Exec(ctx, "UPDATE dataset_versions SET parent=2 WHERE version=3"); err == nil {
		t.Fatal("changed binding")
	}
	in.Version = 3
	draft.Steps = []Step{{Op: "filter", Column: "x", Mode: "is_null"}}
	l, out = run(4)
	publish(l, out, true)
	empty, err := s.Preview(ctx, scope, in.Dataset, 4, Query{Limit: 5})
	must(err)
	if empty.Total != 0 || !reflect.DeepEqual(a.Columns, empty.Columns) {
		t.Fatal("empty result")
	}
	if _, err = s.ChangeProject(ctx, token, scope.Workspace, Change{ID: p.ID, Revision: 1, Delete: true}); !errors.Is(err, ErrStale) {
		t.Fatal("stale delete")
	}
	_, err = s.db.Exec(ctx, "DELETE FROM projects")
	must(err)
	var clear bool
	must(s.db.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM dataset_versions) AND NOT EXISTS(SELECT FROM profile_jobs)").Scan(&clear))
	if !clear {
		t.Fatal("orphans")
	}
}
