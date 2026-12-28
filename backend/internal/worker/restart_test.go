package worker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"
	"rowcraft/internal/progress"
	"rowcraft/internal/studio"
	"rowcraft/internal/testdb"
)

func TestRestart(t *testing.T) {
	broker := os.Getenv("ROWCRAFT_TEST_AMQP_URL")
	if broker == "" || os.Getenv("ROWCRAFT_PROCESS_TEST") != "1" {
		t.Skip("requires isolated broker and compiled processes")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
	defer cancel()
	wait := func(label string, check func() bool) {
		t.Helper()
		for !check() {
			select {
			case <-ctx.Done():
				t.Fatal("timeout waiting for " + label)
			case <-time.After(80 * time.Millisecond):
			}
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
	project, err := s.ChangeProject(ctx, token, spaces[0].ID, studio.Change{Name: "faults"})
	must(err)
	scope := studio.DatasetScope{Token: token, Workspace: spaces[0].ID, Project: project.ID}
	fixture := func(name, data, k string) string {
		v, err := s.Publish(ctx, scope, k, studio.Import{Name: name, Filename: "test.csv", Checksum: fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}, []byte(data))
		must(err)
		return v.Dataset
	}
	var big strings.Builder
	big.WriteString("id,value\n")
	for i := range 3800 {
		fmt.Fprintf(&big, "%d,%04d%s\n", i, i, strings.Repeat("x", 1024))
	}
	large := fixture("large", big.String(), "aaaaaaaa-0000-0000-0000-000000000001")
	small := fixture("small", "id,note\n01,CELL_CANARY\n01,CELL_CANARY\n02,\\N", "aaaaaaaa-0000-0000-0000-000000000002")
	db, err := pgx.Connect(ctx, url)
	must(err)
	defer db.Close(context.Background())
	redis := os.Getenv("ROWCRAFT_TEST_REDIS_URL")
	cache, err := progress.Open(redis)
	must(err)
	defer cache.Close()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	must(err)
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close()
	base := "http://127.0.0.1:" + port
	start := func(name string) func() {
		cmd := exec.CommandContext(ctx, filepath.Join("..", "..", "bin", name))
		cmd.Env = append(os.Environ(), "ROWCRAFT_DATABASE_URL="+url, "ROWCRAFT_API_PORT="+port, "ROWCRAFT_REDIS_URL="+redis, "ROWCRAFT_AMQP_URL="+broker, "ROWCRAFT_DUCKDB_MB=8")
		var logs bytes.Buffer
		cmd.Stdout = &logs
		cmd.Stderr = &logs
		must(cmd.Start())
		stopped := false
		stop := func() {
			if stopped {
				return
			}
			stopped = true
			cmd.Process.Kill()
			cmd.Wait()
			for _, secret := range []string{key, token, "CELL_CANARY", url, redis, broker} {
				if strings.Contains(logs.String(), secret) {
					t.Error("secret in process output")
				}
			}
		}
		t.Cleanup(stop)
		if name == "api" {
			wait("API health", func() bool {
				r, e := http.Get(base + "/healthz")
				if e != nil {
					return false
				}
				defer r.Body.Close()
				return r.StatusCode == 200
			})
		}
		return stop
	}
	call := func(method, dataset, id string, i int) studio.Job {
		path := fmt.Sprintf("%s/api/v1/workspaces/%s/projects/%s/datasets/%s/versions/1/profiles", base, scope.Workspace, scope.Project, dataset)
		if id != "" {
			path += "/" + id
		}
		req, err := http.NewRequestWithContext(ctx, method, path, nil)
		must(err)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", fmt.Sprintf("bbbbbbbb-0000-0000-0000-%012d", i))
		r, err := http.DefaultClient.Do(req)
		must(err)
		defer r.Body.Close()
		if r.StatusCode != 200 && r.StatusCode != 202 {
			t.Fatal("job HTTP", r.StatusCode)
		}
		var j studio.Job
		must(json.NewDecoder(r.Body).Decode(&j))
		return j
	}
	stopAPI := start("api")
	datasets := []string{large, small, small, small}
	var ids []string
	for i, dataset := range datasets {
		ids = append(ids, call("POST", dataset, "", i).ID)
	}
	// Block the reads after durable claim. Both slots must be occupied and
	// additional accepted work must stay queued, including across process loss.
	tx, err := db.Begin(ctx)
	must(err)
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(ctx, "LOCK TABLE dataset_versions IN ACCESS EXCLUSIVE MODE")
	must(err)
	stopWorker := start("worker")
	wait("both consumers", func() bool {
		var count int
		must(tx.QueryRow(ctx, "SELECT count(*) FROM profile_jobs WHERE state='running'").Scan(&count))
		if count > 2 {
			t.Fatal("unbounded concurrency")
		}
		return count == 2
	})
	var active string
	must(tx.QueryRow(ctx, "SELECT id::text FROM profile_jobs WHERE state='running' LIMIT 1").Scan(&active))
	wait("live Redis progress", func() bool { return cache.Read(ctx, active, 1) == 5 })
	if cache.Read(ctx, active, 2) != 0 {
		t.Fatal("progress crossed attempts")
	}
	stopWorker()
	stopAPI()
	must(tx.Commit(ctx))
	// Real persistent duplicate delivery, including a malformed envelope for DLQ.
	conn, err := amqp.Dial(broker)
	must(err)
	defer conn.Close()
	ch, err := conn.Channel()
	must(err)
	must(ch.Confirm(false))
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	const queue = "rowcraft.profile.v1"
	for _, id := range []string{ids[2], ids[2], "malformed"} {
		must(publish(ctx, ch, returns, queue, id))
	}
	_, err = db.Exec(ctx, "UPDATE profile_jobs SET lease_until=now() WHERE state='running'")
	must(err)
	stopAPI = start("api")
	defer stopAPI()
	stopWorker = start("worker")
	defer stopWorker()
	wait("recovery", func() bool {
		var done bool
		must(db.QueryRow(ctx, "SELECT bool_and(finished_at IS NOT NULL) FROM profile_jobs").Scan(&done))
		return done
	})
	for i, id := range ids {
		j := call("GET", datasets[i], id, i)
		if i == 0 {
			if j.State != "failed" || j.Result != nil || j.Attempts[len(j.Attempts)-1].Outcome != "resource_limit" {
				t.Fatal("oversized job did not fail safely", j.State, j.Attempts)
			}
		} else if j.State != "succeeded" || j.Result == nil || j.Result.Duplicates != 1 || j.Result.Columns[1].Nulls != 1 {
			t.Fatal("small job failed", j.State, j.Attempts)
		}
	}
	wait("dead letters", func() bool { q, err := ch.QueueInspect(queue + ".dead"); must(err); return q.Messages >= 2 })
	var ok bool
	must(db.QueryRow(ctx, `SELECT count(*)=4 AND count(result)=3 AND sum(attempt)=6 AND
 (SELECT count(*) FROM profile_attempts WHERE outcome='expired')=2 AND
 (SELECT count(*) FROM profile_outbox WHERE due_at IS NOT NULL)=0 FROM profile_jobs`).Scan(&ok))
	if !ok {
		t.Fatal("duplicate output or incomplete recovery")
	}
}
