package studio

import (
	"errors"
	"fmt"
	"testing"

	"rowcraft/internal/testdb"
)

func TestExecution(t *testing.T) {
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
	must(s.apply(ctx, files[:3]))
	key, err := s.Provision(ctx, "alice", false)
	must(err)
	token, err := s.SignIn(ctx, key)
	must(err)
	spaces, err := s.Workspaces(ctx, token)
	must(err)
	project, err := s.ChangeProject(ctx, token, spaces[0].ID, Change{Name: "test"})
	must(err)
	scope := DatasetScope{token, spaces[0].ID, project.ID}
	data := []byte("x\n1\n2\n")
	version, err := s.Publish(ctx, scope, "acdc0000-0000-0000-0000-000000000000", Import{Name: "test", Filename: "test.csv", Checksum: checksum(data)}, data)
	must(err)
	in := Input{version.Dataset, 1}
	must(s.Migrate(ctx))
	must(s.Migrate(ctx))
	query := func(sql string, args ...any) { t.Helper(); _, err := s.db.Exec(ctx, sql, args...); must(err) }
	assert := func(sql string, args ...any) {
		t.Helper()
		var ok bool
		must(s.db.QueryRow(ctx, sql, args...).Scan(&ok))
		if !ok {
			t.Fatal(sql)
		}
	}
	assert("SELECT count(*)=1 AND bool_and(source=$1) FROM dataset_versions", data)
	assert("SELECT count(*)=3 FROM pg_indexes WHERE schemaname=current_schema() AND indexname IN ('profile_due','profile_expiry','profile_history')")
	submit := func(i int) Job {
		j, e := s.Submit(ctx, scope, in, fmt.Sprintf("00000000-0000-0000-0000-%012d", i))
		must(e)
		return j
	}
	const request = "11111111-1111-1111-1111-111111111111"
	type response struct {
		j   Job
		err error
	}
	replies := make(chan response, 2)
	start := make(chan struct{})
	for range 2 {
		go func() { <-start; j, e := s.Submit(ctx, scope, in, request); replies <- response{j, e} }()
	}
	close(start)
	first, other := <-replies, <-replies
	must(first.err)
	must(other.err)
	id := first.j.ID
	if id == "" || other.j.ID != id {
		t.Fatal("duplicate job")
	}
	assert("SELECT count(*)=1 FROM profile_outbox")
	if _, err = s.Submit(ctx, scope, Input{in.Dataset, 2}, request); !errors.Is(err, ErrReplay) {
		t.Fatal("changed key accepted")
	}
	if _, err = s.db.Exec(ctx, "UPDATE profile_jobs SET workspace_id=gen_random_uuid()"); err == nil {
		t.Fatal("foreign binding")
	}
	// Simulate lost dispatch confirmation, then a delayed stale confirm.
	d, err := s.Reserve(ctx)
	must(err)
	query("UPDATE profile_outbox SET due_at=now()")
	replay, err := s.Reserve(ctx)
	must(err)
	if d.ID != id || replay.ID != id || d.Generation == replay.Generation {
		t.Fatal("lost outbox")
	}
	must(s.Confirm(ctx, d))
	assert("SELECT confirmed_at IS NULL FROM profile_outbox")
	must(s.Confirm(ctx, replay))
	claim := func(id string) Lease {
		l, e := s.Claim(ctx, id)
		must(e)
		if l.ID != id {
			t.Fatal("claim lost")
		}
		return l
	}
	old := claim(id)
	if duplicate, e := s.Claim(ctx, id); e != nil || duplicate.ID != "" {
		t.Fatal("double claim")
	}
	if ok, e := s.Renew(ctx, old); e != nil || !ok {
		t.Fatal("renewal failed")
	}
	source, err := s.Source(ctx, old)
	must(err)
	if source.Checksum != version.Checksum {
		t.Fatal("upgrade changed bytes")
	}
	staged := &Profile{Rows: source.Count, Method: "full", Columns: []Metrics{{Column: source.Columns[0], Distinct: 2}}}
	query("UPDATE profile_jobs SET lease_until=now()-interval '1 second'")
	if ok, _ := s.Renew(ctx, old); ok {
		t.Fatal("resurrected lease")
	}
	must(s.Recover(ctx))
	assert("SELECT state='queued' AND result IS NULL AND available_at>now() FROM profile_jobs")
	if l, e := s.Claim(ctx, id); e != nil || l.ID != "" {
		t.Fatal("bypassed backoff")
	}
	query("UPDATE profile_jobs SET available_at=now() WHERE id=$1", id)
	fresh := claim(id)
	finish := func(l Lease, p *Profile, outcome string, want bool) {
		t.Helper()
		won, e := s.Finish(ctx, l, p, outcome)
		must(e)
		if won != want {
			t.Fatal("unexpected publication outcome", outcome, won)
		}
	}
	finish(old, staged, "succeeded", false)
	finish(fresh, staged, "succeeded", true)
	finish(old, staged, "succeeded", false)
	finish(fresh, staged, "succeeded", false)
	if l, e := s.Claim(ctx, id); e != nil || l.ID != "" {
		t.Fatal("replay after commit")
	}
	assert("SELECT count(*)=1 FROM profile_jobs WHERE result IS NOT NULL AND dataset_id=$1 AND version=1", in.Dataset)
	j, err := s.Job(ctx, scope, in, id, true)
	must(err)
	if j.State != "succeeded" || len(j.Attempts) != 2 || j.Attempts[0].Outcome != "expired" || j.Result.Rows != 2 {
		t.Fatal("lost successful publication")
	}
	j = submit(1)
	for attempt := 1; attempt <= 3; attempt++ {
		query("UPDATE profile_jobs SET available_at=now() WHERE id=$1", j.ID)
		l := claim(j.ID)
		if l.Number != attempt {
			t.Fatal("wrong fence")
		}
		finish(l, nil, "transient", true)
	}
	assert("SELECT state='failed' AND result IS NULL AND attempt=3 FROM profile_jobs WHERE id=$1", j.ID)
	assert("SELECT due_at IS NULL FROM profile_outbox WHERE job_id=$1", j.ID)
	j = submit(2)
	l := claim(j.ID)
	_, err = s.Job(ctx, scope, in, j.ID, true)
	must(err)
	finish(l, staged, "succeeded", false)
	if ok, _ := s.Renew(ctx, l); ok {
		t.Fatal("renewed canceled job")
	}
	for i := 3; i < 9; i++ {
		j := submit(i)
		l := claim(j.ID)
		barrier := make(chan struct{})
		done := make(chan error, 2)
		go func() { <-barrier; _, e := s.Job(ctx, scope, in, j.ID, true); done <- e }()
		go func() { <-barrier; _, e := s.Finish(ctx, l, staged, "succeeded"); done <- e }()
		close(barrier)
		must(<-done)
		must(<-done)
		assert(`SELECT j.state=a.outcome AND j.state IN ('succeeded','canceled') AND (j.result IS NULL)=(j.state='canceled')
   FROM profile_jobs j JOIN profile_attempts a ON j.id=a.job_id WHERE j.id=$1`, j.ID)
	}
	editor, err := s.Provision(ctx, "bob", false)
	must(err)
	b, err := s.SignIn(ctx, editor)
	must(err)
	must(s.SetRole(ctx, "alice", "bob", "editor"))
	scope.Token = b
	j = submit(10)
	l = claim(j.ID)
	must(s.SetRole(ctx, "alice", "bob", "none"))
	finish(l, staged, "succeeded", true)
	assert("SELECT state='failed' AND result IS NULL FROM profile_jobs WHERE id=$1", j.ID)
	assert("SELECT outcome='access_revoked' FROM profile_attempts WHERE job_id=$1", j.ID)
	scope.Token = token
	for i := 11; i < 19; i++ {
		submit(i)
	}
	if _, err = s.Submit(ctx, scope, in, "aaaa0000-0000-0000-0000-000000000000"); !errors.Is(err, ErrCapacity) {
		t.Fatal("quota bypassed")
	}
	submit(11)
	query("DELETE FROM projects")
	assert("SELECT NOT EXISTS(SELECT FROM profile_jobs) AND NOT EXISTS(SELECT FROM profile_attempts) AND NOT EXISTS(SELECT FROM profile_outbox)")
}
