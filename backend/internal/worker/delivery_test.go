package worker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"
	"rowcraft/internal/progress"
	"rowcraft/internal/studio"
	"rowcraft/internal/testdb"
)

// Exercise the worker goroutines under -race, including a forced lost confirm,
// cancellation of an active database read and completion without Redis.
func TestDelivery(t *testing.T) {
	broker := os.Getenv("ROWCRAFT_TEST_AMQP_URL")
	if broker == "" {
		t.Skip("requires isolated RabbitMQ")
	}
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	url := testdb.URL(t)
	s, err := studio.Open(ctx, url)
	must(err)
	defer s.Close()
	must(s.Migrate(ctx))
	key, err := s.Provision(ctx, "demo", false)
	must(err)
	token, err := s.SignIn(ctx, key)
	must(err)
	spaces, err := s.Workspaces(ctx, token)
	must(err)
	p, err := s.ChangeProject(ctx, token, spaces[0].ID, studio.Change{Name: "delivery"})
	must(err)
	scope := studio.DatasetScope{Token: token, Workspace: spaces[0].ID, Project: p.ID}
	data := []byte("n\n1\n2\n")
	v, err := s.Publish(ctx, scope, "00000000-0000-0000-0000-000000000000", studio.Import{Name: "x", Filename: "x.csv", Checksum: fmt.Sprintf("%x", sha256.Sum256(data))}, data)
	must(err)
	in := studio.Input{Dataset: v.Dataset, Version: v.Version}
	first, err := s.Submit(ctx, scope, in, "00000000-0000-0000-0000-000000000001")
	must(err)
	second, err := s.Submit(ctx, scope, in, "00000000-0000-0000-0000-000000000002")
	must(err)
	cache, err := progress.Open(os.Getenv("ROWCRAFT_TEST_REDIS_URL"))
	must(err)
	cache.Close()
	if cache.Read(ctx, first.ID, 1) != 0 {
		t.Fatal("unavailable cache returned progress")
	}
	w := Worker{Store: s, Cache: cache, Broker: broker, Engine: os.Getenv("ROWCRAFT_DUCKDB"), Queue: "delivery." + rand.Text()}
	// Deliver a confirmed reference but crash before recording it in PostgreSQL.
	d, err := s.Reserve(ctx)
	must(err)
	if d.ID != first.ID {
		t.Fatal("dispatch order")
	}
	must(w.session(ctx, func(ctx context.Context, ch *amqp.Channel) error {
		if err := ch.Confirm(false); err != nil {
			return err
		}
		return publish(ctx, ch, ch.NotifyReturn(make(chan amqp.Return, 1)), w.Queue, d.ID)
	}))
	db, err := pgx.Connect(ctx, url)
	must(err)
	defer db.Close(context.Background())
	_, err = db.Exec(ctx, "UPDATE profile_outbox SET due_at=now() WHERE job_id=$1", first.ID)
	must(err)
	tx, err := db.Begin(ctx)
	must(err)
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(ctx, "LOCK TABLE dataset_versions IN ACCESS EXCLUSIVE MODE")
	must(err)
	work, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); w.Run(work) }()
	defer func() { cancel(); <-done }()
	wait := func(id, state string) studio.Job {
		for {
			j, err := s.Job(ctx, scope, in, id, false)
			must(err)
			if j.State == state {
				return j
			}
			if j.FinishedAt != nil {
				t.Fatal("unexpected state", j.State)
			}
			select {
			case <-ctx.Done():
				t.Fatal("worker stalled")
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	wait(first.ID, "running")
	wait(second.ID, "running")
	// The canceled read must release its backend lock wait without releasing the barrier.
	waitReaders := func(want int) {
		for {
			var remaining int
			must(tx.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE relation='dataset_versions'::regclass AND NOT granted`).Scan(&remaining))
			if remaining == want {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal("cancellation failed")
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	waitReaders(2)
	_, err = s.Job(ctx, scope, in, first.ID, true)
	must(err)
	waitReaders(1)
	must(tx.Commit(ctx))
	j := wait(second.ID, "succeeded")
	if len(j.Attempts) != 1 || j.Result.Rows != 2 {
		t.Fatal("wrong publication")
	}
	canceled := wait(first.ID, "canceled")
	if canceled.Result != nil || len(canceled.Attempts) != 1 || canceled.Attempts[0].Outcome != "canceled" {
		t.Fatal("canceled publication")
	}
}
