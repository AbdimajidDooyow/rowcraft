package studio

import (
	"errors"
	"fmt"
	"testing"

	"rowcraft/internal/testdb"
)

func ordersGraph() Graph {
	return Graph{Engine: "clean-v1", Slot: "Orders", Nodes: []Node{
		{ID: "out", Kind: "output"},
		{ID: "b", Kind: "transform", Step: &Step{Op: "derive", Column: "id", Name: "size", Mode: "length"}},
		{ID: "a", Kind: "transform", Step: &Step{Op: "trim", Column: "id"}},
		{ID: "in", Kind: "input"},
	}, Edges: []Edge{{"b", "out", "out", "in"}, {"in", "a", "out", "in"}, {"a", "b", "out", "in"}}}
}

func TestGraph(t *testing.T) {
	schema := []Column{{"id", "text"}}
	plan, err := ordersGraph().compile(schema)
	if err != nil || plan.Steps[0].Op != "trim" || plan.Steps[1].Op != "derive" {
		t.Fatal("incorrect traversal", err)
	}
	for _, tc := range []struct {
		name, code string
		edit       func(*Graph)
	}{
		{"detached cycle", "cycle", func(g *Graph) { g.Edges[0].Target = "a"; g.Edges[1].Target = "out" }},
		{"wrong port", "incompatible_ports", func(g *Graph) { g.Edges[0].To = "out" }},
		{"sink as source", "incompatible_ports", func(g *Graph) { g.Edges[1].Source = "out" }},
		{"fan out", "incompatible_ports", func(g *Graph) { g.Edges[2].Source = "in" }},
		{"missing link", "invalid_graph", func(g *Graph) { g.Edges = g.Edges[:2] }},
		{"duplicate", "invalid_graph", func(g *Graph) { g.Nodes[0].ID = "in" }},
		{"unknown engine", "invalid_plan", func(g *Graph) { g.Engine = "clean-v2" }},
		{"typed mismatch", "invalid_step", func(g *Graph) { g.Nodes[2].Step = &Step{Op: "cast", Column: "id", Target: "integer", Mode: "reject"} }},
		{"unsafe step", "invalid_step", func(g *Graph) { g.Nodes[1].Step.Op = "sql" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := ordersGraph()
			tc.edit(&g)
			_, err := g.compile(schema)
			var issue *CSVError
			if !errors.As(err, &issue) || issue.Code != tc.code {
				t.Fatal("unexpected validation", err)
			}
		})
	}
}

func TestPipelineAdmission(t *testing.T) {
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
	must(s.apply(ctx, files[:5]))
	key, err := s.Provision(ctx, "alice", false)
	must(err)
	token, err := s.SignIn(ctx, key)
	must(err)
	spaces, err := s.Workspaces(ctx, token)
	must(err)
	project, err := s.ChangeProject(ctx, token, spaces[0].ID, Change{Name: "Orders"})
	must(err)
	scope := DatasetScope{token, spaces[0].ID, project.ID}
	id := func(n int) string { return fmt.Sprintf("11111111-0000-0000-0000-%012d", n) }
	var dataset string
	for i, data := range []string{"id\n a ", "id\n b ", "id\n42"} {
		v, err := s.Publish(ctx, scope, id(i), Import{Name: "raw", Filename: "test.csv", Dataset: dataset, Checksum: checksum([]byte(data))}, []byte(data))
		must(err)
		dataset = v.Dataset
	}
	must(s.Migrate(ctx))
	must(s.Migrate(ctx))
	def := Definition{Name: "Normalize", Example: Input{dataset, 1}, Graph: ordersGraph()}
	first, err := s.SaveRevision(ctx, scope, RevisionRef{}, def, id(4))
	must(err)
	race := make(chan error, 2)
	start := make(chan struct{})
	for i := range 2 {
		go func() { <-start; _, err := s.SaveRevision(ctx, scope, first.RevisionRef, def, id(5+i)); race <- err }()
	}
	close(start)
	a, b := <-race, <-race
	if !(a == nil && errors.Is(b, ErrStale) || b == nil && errors.Is(a, ErrStale)) {
		t.Fatal("concurrent save", a, b)
	}
	for _, binding := range []Binding{{}, {Input: Input{dataset, 3}, Slot: "Orders"}, {Input: Input{dataset, 1}, Slot: "wrong"}} {
		if _, err = s.RunPipeline(ctx, scope, first.RevisionRef, binding, id(7)); err == nil {
			t.Fatal("accepted invalid binding")
		}
	}
	count := func(table string, want int) {
		var n int
		must(s.db.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n))
		if n != want {
			t.Fatalf("%s count=%d expected %d", table, n, want)
		}
	}
	count("profile_jobs", 0)
	count("profile_outbox", 0)
	binding := Binding{Input: Input{dataset, 2}, Slot: "Orders"}
	job, err := s.RunPipeline(ctx, scope, first.RevisionRef, binding, id(8))
	must(err)
	again, err := s.RunPipeline(ctx, scope, first.RevisionRef, binding, id(8))
	must(err)
	if job.ID != again.ID {
		t.Fatal("duplicate job")
	}
	count("profile_outbox", 1)
	lease, err := s.Claim(ctx, job.ID)
	must(err)
	if !lease.Pipeline {
		t.Fatal("pipeline lease missing")
	}
	must(s.EnterNode(ctx, lease, 1))
	_, err = s.db.Exec(ctx, "UPDATE profile_jobs SET lease_until=now()")
	must(err)
	must(s.Recover(ctx))
	_, err = s.db.Exec(ctx, "UPDATE profile_jobs SET available_at=now()")
	must(err)
	next, err := s.Claim(ctx, job.ID)
	must(err)
	if !errors.Is(s.EnterNode(ctx, lease, 2), errExpired) {
		t.Fatal("stale progress accepted")
	}
	must(s.EnterNode(ctx, next, 1))
	canceled, err := s.ReadJob(ctx, scope, binding.Input, job.ID, true, "clean-v1")
	must(err)
	if canceled.State != "canceled" || len(canceled.Attempts) != 2 || canceled.Attempts[0].Outcome != "expired" || canceled.Attempts[1].NodeIndex != 1 {
		t.Fatal("lost attempts")
	}
	if !errors.Is(s.EnterNode(ctx, next, 2), errExpired) {
		t.Fatal("canceled progress accepted")
	}
	won, err := s.PublishJob(ctx, next, nil, nil, "succeeded")
	must(err)
	if won {
		t.Fatal("canceled job won")
	}
	count("dataset_versions", 3)
	p, err := s.Project(ctx, token, scope.Workspace, scope.Project)
	must(err)
	_, err = s.ChangeProject(ctx, token, scope.Workspace, Change{ID: p.ID, Revision: p.Revision, Delete: true})
	must(err)
	for _, table := range []string{"dataset_versions", "profile_jobs", "profile_attempts", "profile_outbox", "pipeline_revisions"} {
		count(table, 0)
	}
}
