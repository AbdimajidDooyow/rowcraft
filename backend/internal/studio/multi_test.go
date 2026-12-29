package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"rowcraft/internal/testdb"
)

func comparisonFixture(t *testing.T, side string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/comparison/" + side + ".csv")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parseFixture(t *testing.T, data []byte) *CSV {
	t.Helper()
	c, err := Inspect(t.Context(), data, CSVOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func twoInputGraph(c Combine) Graph {
	return Graph{Engine: multiEngine, Slot: "Baseline", SecondarySlot: "Current", Nodes: []Node{
		{ID: "left", Kind: "input"}, {ID: "right", Kind: "secondary"}, {ID: "merge", Kind: "combine", Combine: &c}, {ID: "result", Kind: "output"},
	}, Edges: []Edge{{"right", "merge", "out", "right"}, {"merge", "result", "out", "in"}, {"left", "merge", "out", "in"}}}
}

func expectCode(t *testing.T, err error, code string) {
	t.Helper()
	var failure *CSVError
	if !errors.As(err, &failure) || failure.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestMultiOperations(t *testing.T) {
	left := parseFixture(t, comparisonFixture(t, "before"))
	right := parseFixture(t, comparisonFixture(t, "after"))
	input := []ColumnPair{{"id", "id"}}
	for _, tc := range []struct {
		name string
		op   Combine
		rows string
		diff *DiffCounts
	}{
		{"inner", Combine{Op: "join", Mode: "inner", Duplicates: "reject", Pairs: input},
			`[["01","1.00","stable","01","stable","1.0"],["02","2.00","old","02","updated","2.50"]]`, nil},
		{"left", Combine{Op: "join", Mode: "left", Duplicates: "reject", Pairs: input},
			`[["01","1.00","stable","01","stable","1.0"],["02","2.00","old","02","updated","2.50"],["03","3.00",null,null,null,null]]`, nil},
		{"union", Combine{Op: "union", Pairs: []ColumnPair{{"id", "id"}, {"qty", "qty"}, {"label", "label"}}},
			`[["01","1.00","stable"],["02","2.00","old"],["03","3.00",null],["04","4.00","new"],["02","2.50","updated"],["01","1.0","stable"]]`, nil},
		{"compare", Combine{Op: "compare", Pairs: input},
			`[["unchanged","01","1.00","1.0","stable","stable"],["changed","02","2.00","2.50","old","updated"],["removed","03","3.00",null,null,null],["added","04",null,"4.00",null,"new"]]`, &DiffCounts{1, 1, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, err := tc.op.compile(left.Columns, right.Columns)
			if err != nil {
				t.Fatal(err)
			}
			output, diff, err := op.evaluate(t.Context(), left, right)
			if err != nil {
				t.Fatal(err)
			}
			rows, _ := json.Marshal(output.rows)
			if string(rows) != tc.rows || (diff == nil) != (tc.diff == nil) || diff != nil && *diff != *tc.diff {
				t.Fatalf("rows=%s, diff=%+v", rows, diff)
			}
		})
	}

	for _, tc := range []struct {
		name, left, right string
		operation         Combine
		code              string
	}{
		{"missing null", "id,tag\n\\N,old", "id,tag\n03,new", Combine{Op: "compare", Pairs: input}, "missing_key"},
		{"missing empty", "id,tag\n03,old", "id,tag\n,new\n04,next", Combine{Op: "compare", Pairs: input}, "missing_key"},
		{"duplicate numeric", "id,tag\n1.0,old\n1.00,new", "id,tag\n1.000,new", Combine{Op: "compare", Pairs: input}, "duplicate_key"},
		{"duplicate join", "id,tag\n01,a\n01,b", "id,tag\n01,c", Combine{Op: "join", Mode: "inner", Duplicates: "reject", Pairs: input}, "duplicate_key"},
		{"oversized join", "id,tag\n" + strings.Repeat("01,old\n", 300), "id,tag\n" + strings.Repeat("01,new\n", 300),
			Combine{Op: "join", Mode: "inner", Duplicates: "allow", Pairs: input}, "cardinality_limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := parseFixture(t, []byte(tc.left)), parseFixture(t, []byte(tc.right))
			// An entirely empty column infers text. Use a padded ID on both sides of the null case.
			op, err := tc.operation.compile(before.Columns, after.Columns)
			if err != nil {
				t.Fatal(err)
			}
			out, diff, err := op.evaluate(t.Context(), before, after)
			expectCode(t, err, tc.code)
			if out != nil || diff != nil {
				t.Fatal("failed plan returned partial results")
			}
		})
	}

	incompatible := slices.Clone(right.Columns)
	incompatible[0].Type = "integer"
	g := twoInputGraph(Combine{Op: "compare", Pairs: input})
	_, err := g.compileMulti(left.Columns, incompatible)
	expectCode(t, err, "incompatible_schema")
	g.Edges[0].To = "in"
	_, err = g.compileMulti(left.Columns, right.Columns)
	expectCode(t, err, "incompatible_ports")
}

func TestMultiPublication(t *testing.T) {
	ctx := t.Context()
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
	must(s.apply(ctx, files[:6]))
	scopeFor := func(owner string) DatasetScope {
		key, err := s.Provision(ctx, owner, false)
		must(err)
		token, err := s.SignIn(ctx, key)
		must(err)
		spaces, err := s.Workspaces(ctx, token)
		must(err)
		p, err := s.ChangeProject(ctx, token, spaces[0].ID, Change{Name: "Comparison"})
		must(err)
		return DatasetScope{token, spaces[0].ID, p.ID}
	}
	scope, foreign := scopeFor("alice"), scopeFor("bob")
	key := func(n int) string { return fmt.Sprintf("11111111-0000-0000-0000-%012d", n) }
	publish := func(scope DatasetScope, name string, data []byte, n int) Input {
		version, err := s.Publish(ctx, scope, key(n), Import{Name: name, Filename: name + ".csv", Checksum: checksum(data)}, data)
		must(err)
		return Input{version.Dataset, version.Version}
	}
	beforeBytes, afterBytes := comparisonFixture(t, "before"), comparisonFixture(t, "after")
	before := publish(scope, "baseline", beforeBytes, 1)
	after := publish(scope, "current", afterBytes, 2)
	outside := publish(foreign, "other", afterBytes, 3)
	incompatible := publish(scope, "incompatible", []byte("id,label,qty\n4,new,4.00"), 4)

	// Populate Phase 06 definitions, runs and dispatch before upgrading the catalog.
	legacy := ordersGraph()
	previous, err := s.db.Exec(ctx, `INSERT INTO pipeline_revisions(workspace_id,project_id,pipeline_id,revision,name,graph,dataset_id,version,actor,request_key)
    VALUES ($1,$2,$3,1,'Legacy',$4,$5,$6,'alice',$7)`, scope.Workspace, scope.Project, key(20), legacy, before.Dataset, before.Version, key(5))
	must(err)
	if previous.RowsAffected() != 1 {
		t.Fatal("missing legacy revision")
	}
	oldPlan, err := legacy.compile(parseFixture(t, beforeBytes).Columns)
	must(err)
	var previousJob string
	must(s.db.QueryRow(ctx, `INSERT INTO profile_jobs(workspace_id,project_id,dataset_id,version,actor,request_key,profiler,plan,pipeline_id,pipeline_revision)
		VALUES ($1,$2,$3,$4,'alice',$5,'clean-v1',$6,$7,1) RETURNING id::text`, scope.Workspace, scope.Project, before.Dataset, before.Version, key(6), oldPlan, key(20)).Scan(&previousJob))
	_, err = s.db.Exec(ctx, "INSERT INTO profile_outbox(job_id) VALUES ($1)", previousJob)
	must(err)
	must(s.Migrate(ctx))
	must(s.Migrate(ctx))
	old, err := s.Revision(ctx, scope, RevisionRef{key(20), 1})
	must(err)
	if old.Secondary != nil || old.Graph.Engine != "clean-v1" || old.Example != before {
		t.Fatalf("legacy revision changed: %+v", old)
	}
	legacyJob, err := s.RunPipeline(ctx, scope, old.RevisionRef, Binding{Input: before, Slot: "Orders"}, key(6))
	must(err)
	if legacyJob.ID != previousJob {
		t.Fatal("upgrade changed the historical submission identity")
	}

	g := twoInputGraph(Combine{Op: "join", Mode: "left", Duplicates: "reject", Pairs: []ColumnPair{{"id", "id"}}})
	def := Definition{Name: "Join", Example: before, Secondary: &outside, Graph: g}
	if _, err = s.SaveRevision(ctx, scope, RevisionRef{}, def, key(7)); !errors.Is(err, ErrHidden) {
		t.Fatalf("foreign example: %v", err)
	}
	def.Secondary = &after
	info, err := s.SaveRevision(ctx, scope, RevisionRef{}, def, key(7))
	must(err)
	repeat, err := s.SaveRevision(ctx, scope, RevisionRef{}, def, key(7))
	must(err)
	if info != repeat {
		t.Fatal("save replay changed revision")
	}
	binding := Binding{Input: before, Slot: "Baseline"}
	_, err = s.RunPipeline(ctx, scope, info.RevisionRef, binding, key(8))
	expectCode(t, err, "missing_binding")
	binding.Secondary = &NamedInput{Input: outside, Slot: "Current"}
	if _, err = s.RunPipeline(ctx, scope, info.RevisionRef, binding, key(8)); !errors.Is(err, ErrHidden) {
		t.Fatalf("foreign binding: %v", err)
	}
	binding.Secondary.Input = incompatible
	_, err = s.RunPipeline(ctx, scope, info.RevisionRef, binding, key(8))
	expectCode(t, err, "incompatible_schema")
	var jobs, dispatch int
	must(s.db.QueryRow(ctx, "SELECT (SELECT count(*) FROM profile_jobs),(SELECT count(*) FROM profile_outbox)").Scan(&jobs, &dispatch))
	if jobs != 1 || dispatch != 1 {
		t.Fatal("rejected bindings were queued")
	}

	binding.Secondary.Input = after
	job, err := s.RunPipeline(ctx, scope, info.RevisionRef, binding, key(8))
	must(err)
	replay, err := s.RunPipeline(ctx, scope, info.RevisionRef, binding, key(8))
	must(err)
	if replay.ID != job.ID || job.Secondary == nil || *job.Secondary != after {
		t.Fatal("lost run pin or inconsistent replay")
	}
	binding.Secondary.Input = publish(scope, "alternative", afterBytes, 9)
	if _, err = s.RunPipeline(ctx, scope, info.RevisionRef, binding, key(8)); !errors.Is(err, ErrReplay) {
		t.Fatalf("changed secondary reused key: %v", err)
	}
	if _, err = s.ReadJob(ctx, foreign, before, job.ID, false, "clean-v1"); !errors.Is(err, ErrHidden) {
		t.Fatalf("foreign indirect access: %v", err)
	}

	lease, err := s.Claim(ctx, job.ID)
	must(err)
	left, err := s.Source(ctx, lease)
	must(err)
	right, err := s.SecondarySource(ctx, lease)
	must(err)
	if left.Checksum != checksum(beforeBytes) || right.Checksum != checksum(afterBytes) {
		t.Fatal("source read changed bytes")
	}
	engine := os.Getenv("ROWCRAFT_DUCKDB")
	if engine == "" {
		t.Log("DuckDB unavailable: skipping result verification and publication")
		return
	}
	result, err := lease.Plan.Graph.ExecuteMulti(ctx, left, right, engine, 128, func(int) {}, func(index int) error { return s.EnterNode(ctx, lease, index) })
	must(err)
	won, err := s.PublishJob(ctx, lease, nil, result, "succeeded")
	must(err)
	if !won || result.Version != 2 {
		t.Fatalf("publication won=%v version=%d", won, result.Version)
	}
	won, err = s.PublishJob(ctx, lease, nil, result, "succeeded")
	must(err)
	if won {
		t.Fatal("duplicate lease publication")
	}
	versions, err := s.Versions(ctx, scope)
	must(err)
	output := slices.IndexFunc(versions, func(v Version) bool { return v.Dataset == before.Dataset && v.Version == 2 })
	if output < 0 || versions[output].Parent == nil || *versions[output].Parent != 1 || versions[output].Secondary == nil ||
		*versions[output].Secondary != after || versions[output].Count != 3 {
		t.Fatalf("published lineage: %+v", versions)
	}
	stored, err := s.ReadJob(ctx, scope, before, job.ID, false, "clean-v1")
	must(err)
	if stored.Output.Checksum != result.Checksum || stored.Attempts[0].NodeIndex != 2 {
		t.Fatal("output or node history changed")
	}

	binding.Secondary.Input = after
	canceled, err := s.RunPipeline(ctx, scope, info.RevisionRef, binding, key(12))
	must(err)
	stale, err := s.Claim(ctx, canceled.ID)
	must(err)
	_, err = s.ReadJob(ctx, scope, before, canceled.ID, true, "clean-v1")
	must(err)
	won, err = s.PublishJob(ctx, stale, nil, result, "succeeded")
	must(err)
	if won {
		t.Fatal("canceled multi-input job published")
	}

	p, err := s.Project(ctx, scope.Token, scope.Workspace, scope.Project)
	must(err)
	_, err = s.ChangeProject(ctx, scope.Token, scope.Workspace, Change{ID: p.ID, Revision: p.Revision, Delete: true})
	must(err)
	versions, err = s.Versions(ctx, foreign)
	must(err)
	if len(versions) != 1 || versions[0].Dataset != outside.Dataset {
		t.Fatal("cleanup crossed scopes")
	}
}
