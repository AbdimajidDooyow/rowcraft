package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"rowcraft/internal/studio"
	"rowcraft/internal/testdb"
	"rowcraft/internal/worker"
)

func fixture(t *testing.T) (*studio.Store, *http.ServeMux) {
	t.Helper()
	s, err := studio.Open(t.Context(), testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err = s.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, s)
	return s, mux
}

func request(mux http.Handler, method, path, token, body, tag string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if tag != "" {
		req.Header.Set("If-Match", tag)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

func TestAccess(t *testing.T) {
	ctx := t.Context()
	s, mux := fixture(t)
	validate := contract(t)
	call := func(method, path, token, body, tag string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := request(mux, method, path, token, body, tag)
		validate(method, path, w)
		if w.Code != status {
			t.Fatalf("%s %s got %d expected %d", method, path, w.Code, status)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable response")
		}
		if status >= 400 {
			if w.Header().Get("Content-Type") != "application/problem+json" || strings.Contains(w.Body.String(), "canary") || token != "" && strings.Contains(w.Body.String(), token) {
				t.Fatal("unsafe error")
			}
		}
		return w
	}
	login := func(key string) string {
		t.Helper()
		w := call("POST", "/sessions", "", fmt.Sprintf(`{"key":%q}`, key), "", 201)
		var out struct{ Token string }
		if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Token == key || len(out.Token) != 43 {
			t.Fatal("invalid exchange")
		}
		return out.Token
	}
	owner := func(name string) (string, string, string) {
		t.Helper()
		key, err := s.Provision(ctx, name, false)
		if err != nil {
			t.Fatal(err)
		}
		token := login(key)
		w := call("GET", "/workspaces", token, "", "", 200)
		var spaces []studio.Workspace
		if json.Unmarshal(w.Body.Bytes(), &spaces) != nil || len(spaces) != 1 || spaces[0].Owner != name {
			t.Fatal("workspace list leak")
		}
		return key, token, "/workspaces/" + spaces[0].ID + "/projects"
	}
	key, a, ap := owner("alice")
	_, b, bp := owner("bob")
	call("GET", ap, "", "", "", 401)
	call("POST", "/sessions", "", `{"key":"canary"}`, "", 401)
	call("GET", ap, key, "", "", 401)
	call("POST", ap, a, `{"name":"   "}`, "", 422)
	call("POST", ap, a, `{"name":"canary","role":"owner"}`, "", 400)
	call("POST", ap, a, strings.Repeat("a", 5000), "", 400)
	create := call("POST", ap, a, `{"name":"canary"}`, "", 201)
	var p studio.Project
	if json.Unmarshal(create.Body.Bytes(), &p) != nil || p.Name != "canary" || create.Header().Get("ETag") != `"1"` {
		t.Fatal("create failed")
	}
	path := ap + "/" + p.ID
	call("POST", ap, a, `{"name":"canary"}`, "", 409)
	call("POST", bp, b, `{"name":"canary"}`, "", 201)
	call("GET", ap, b, "", "", 404)
	call("GET", path, b, "", "", 404)
	call("GET", bp+"/"+p.ID, b, "", "", 404)
	call("GET", bp, a, "", "", 404)
	call("POST", ap, b, `{"name":"other"}`, "", 404)
	call("PATCH", bp+"/"+p.ID, b, `{"name":"other"}`, `"1"`, 404)
	call("DELETE", path, b, "", `"1"`, 404)
	role := func(value string) {
		if err := s.SetRole(ctx, "alice", "bob", value); err != nil {
			t.Fatal(err)
		}
	}
	role("reader")
	call("GET", path, b, "", "", 200)
	call("POST", ap, b, `{"name":"other"}`, "", 403)
	call("PATCH", path, b, `{"name":"other"}`, `"1"`, 403)
	call("DELETE", path, b, "", `"1"`, 403)
	role("editor")
	call("PATCH", path, b, `{"name":"other"}`, "", 428)
	call("DELETE", path, b, "", "*", 400)
	start := make(chan struct{})
	results := make(chan int, 2)
	for i, token := range []string{a, b} {
		go func() {
			<-start
			results <- request(mux, "PATCH", path, token, fmt.Sprintf(`{"name":"edit%d"}`, i), `"1"`).Code
		}()
	}
	close(start)
	first, second := <-results, <-results
	if !(first == 200 && second == 412 || first == 412 && second == 200) {
		t.Fatalf("race returned %d %d", first, second)
	}
	if w := call("GET", path, a, "", "", 200); w.Header().Get("ETag") != `"2"` {
		t.Fatal("lost edit")
	}
	role("none")
	call("GET", path, b, "", "", 404)
	call("DELETE", path, a, "", `"1"`, 412)
	call("DELETE", path, a, "", `"2"`, 204)
	call("GET", path, a, "", "", 404)
	other := login(key)
	call("DELETE", "/sessions/current", a, "", "", 204)
	call("GET", ap, a, "", "", 401)
	call("GET", ap, other, "", "", 200)
	if _, err := s.Provision(ctx, "alice", true); err != nil {
		t.Fatal(err)
	}
	call("GET", ap, other, "", "", 401)
	call("POST", "/sessions", "", fmt.Sprintf(`{"key":%q}`, key), "", 401)
}

func TestBrowser(t *testing.T) {
	if os.Getenv("ROWCRAFT_BROWSER_TEST") != "1" {
		t.Skip("browser tests disabled")
	}
	s, mux := fixture(t)
	server := httptest.NewServer(mux)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Worker{Store: s, Broker: os.Getenv("ROWCRAFT_TEST_AMQP_URL"), Engine: os.Getenv("ROWCRAFT_DUCKDB"), Queue: "browser." + rand.Text()}.Run(ctx)
	}()
	defer func() { cancel(); <-done }()
	defer server.Close()
	key, err := s.Provision(t.Context(), "demo", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Provision(t.Context(), "shared", false); err != nil {
		t.Fatal(err)
	}
	if err = s.SetRole(t.Context(), "shared", "demo", "reader"); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "test/projects.mjs")
	cmd.Dir = "../../../frontend"
	cmd.Env = []string{"TEST_KEY=" + key, "TEST_API=" + server.URL}
	if os.Getenv("ROWCRAFT_SCREENSHOTS") == "yes" {
		cmd.Env = append(cmd.Env, "ROWCRAFT_SCREENSHOTS=yes")
	}
	for _, name := range []string{"PATH", "HOME", "TEMP", "TMP", "SystemRoot", "LOCALAPPDATA", "USERPROFILE", "PROGRAMFILES", "PROGRAMFILES(X86)"} {
		if value, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser: %v %s", err, strings.ReplaceAll(string(out), key, "[redacted]"))
	}
}
