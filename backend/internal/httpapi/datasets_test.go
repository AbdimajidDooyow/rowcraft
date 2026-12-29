package httpapi

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"rowcraft/internal/studio"
)

func TestDatasetAPI(t *testing.T) {
	ctx := t.Context()
	store, mux := fixture(t)
	validate := contract(t)
	owner := func(name string) (string, string) {
		key, err := store.Provision(ctx, name, false)
		if err != nil {
			t.Fatal(err)
		}
		token, err := store.SignIn(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := store.Workspaces(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		p, err := store.ChangeProject(ctx, token, ws[0].ID, studio.Change{Name: "private"})
		if err != nil {
			t.Fatal(err)
		}
		return token, "/workspaces/" + ws[0].ID + "/projects/" + p.ID + "/datasets"
	}
	a, path := owner("alice")
	b, other := owner("bob")
	data := "id,comment\n001,\"canary, line\n2\"\n002,\\N\n003,\n"
	const key = "aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa"
	payload := func(body, dataset string) studio.Import {
		return studio.Import{Name: "orders", Filename: "orders.csv", Dataset: dataset, Checksum: fmt.Sprintf("%x", sha256.Sum256([]byte(body)))}
	}
	upload := func(token, endpoint, body, k string, in studio.Import, interrupted bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1"+endpoint, strings.NewReader(body))
		req.Header.Set("Content-Type", "text/csv")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", k)
		meta, _ := json.Marshal(in)
		req.Header.Set("X-Import-Options", url.PathEscape(string(meta)))
		if interrupted {
			req.ContentLength += 12
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	check := func(method, endpoint string, w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("%s expected %d got %d", method, status, w.Code)
		}
		if status >= 400 && strings.Contains(w.Body.String(), "canary") {
			t.Fatal("cell leaked")
		}
		validate(method, endpoint, w)
	}
	list := func(token string, status, n int) {
		w := request(mux, "GET", path, token, "", "")
		check("GET", path, w, status)
		if status == 200 {
			var items []studio.Version
			if json.Unmarshal(w.Body.Bytes(), &items) != nil || len(items) != n {
				t.Fatal("unexpected version count")
			}
		}
	}
	in := payload(data, "")
	check("POST", path+"/inspect", upload(a, path+"/inspect", data, key, in, false), 200)
	check("POST", path, upload(b, path, data, key, in, false), 404)
	check("POST", path, upload(a, path, data, key, in, true), 400)
	check("POST", path, upload(a, path, data+"x", key, in, false), 422)
	check("POST", path, upload(a, path, strings.Repeat("x", studio.MaxCSVBytes+1), key, in, false), 413)
	invalid := "id,n\ncanary"
	w := upload(a, path, invalid, key, payload(invalid, ""), false)
	check("POST", path, w, 422)
	if w.Header().Get("X-CSV-Line") != "2" {
		t.Fatal("missing line")
	}
	list(a, 200, 0)
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { <-start; responses <- upload(a, path, data, key, in, false) }()
	}
	close(start)
	var v studio.Version
	for range 2 {
		w := <-responses
		check("POST", path, w, 201)
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Version != 1 {
			t.Fatal("retry failed")
		}
	}
	list(a, 200, 1)
	list(b, 404, 0)
	next := "id,comment\n004,new"
	replacement := payload(next, v.Dataset)
	check("POST", path, upload(a, path, next, key, replacement, false), 409)
	const key2 = "bbbbbbbb-bbbb-4bbb-abbb-bbbbbbbbbbbb"
	check("POST", other, upload(b, other, next, key2, replacement, false), 404)
	check("POST", path, upload(a, path, next, key2, replacement, false), 201)
	list(a, 200, 2)
	view := func(token, base string, n, status int) studio.Page {
		endpoint := fmt.Sprintf("%s/%s/versions/%d/preview", base, v.Dataset, n)
		w := request(mux, "POST", endpoint, token, `{"limit":10}`, "")
		check("POST", endpoint, w, status)
		var p studio.Page
		if status == 200 && json.Unmarshal(w.Body.Bytes(), &p) != nil {
			t.Fatal("bad page")
		}
		return p
	}
	old := view(a, path, 1, 200)
	if *old.Rows[0].Values[0] != "001" || *old.Rows[0].Values[1] != "canary, line\n2" || old.Rows[1].Values[1] != nil || *old.Rows[2].Values[1] != "" {
		t.Fatal("version contents changed")
	}
	if *view(a, path, 2, 200).Rows[0].Values[0] != "004" {
		t.Fatal("wrong replacement")
	}
	view(b, path, 1, 404)
	view(b, other, 1, 404)
	if err := store.SetRole(ctx, "alice", "bob", "reader"); err != nil {
		t.Fatal(err)
	}
	view(b, path, 1, 200)
	profiles := path + "/" + v.Dataset + "/versions/1/profiles"
	profile := func(method, token, endpoint, k string, status int) studio.Job {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+endpoint, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", k)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		check(method, endpoint, w, status)
		var j studio.Job
		if status == 202 || status == 200 {
			if json.Unmarshal(w.Body.Bytes(), &j) != nil || j.ID == "" {
				t.Fatal("missing job")
			}
			if status == 202 && w.Header().Get("Location") != "/api/v1"+endpoint+"/"+j.ID {
				t.Fatal("missing poll path")
			}
		}
		return j
	}
	profile("GET", a, profiles, "", 204)
	profile("POST", b, profiles, key, 403)
	profile("POST", a, profiles, "bad", 422)
	j := profile("POST", a, profiles, key, 202)
	if profile("POST", a, profiles, key, 202).ID != j.ID {
		t.Fatal("duplicate submission")
	}
	second := strings.Replace(profiles, "/1/", "/2/", 1)
	profile("POST", a, second, key, 409)
	poll := profiles + "/" + j.ID
	profile("GET", a, second+"/"+j.ID, "", 404)
	profile("GET", b, poll, "", 200)
	profile("DELETE", b, poll, "", 403)
	if profile("DELETE", a, poll, "", 200).State != "canceled" {
		t.Fatal("cancel failed")
	}
	profile("DELETE", a, poll, "", 200)
	transforms := strings.TrimSuffix(profiles, "profiles") + "transforms"
	review := strings.TrimSuffix(profiles, "profiles") + "review"
	plan := `{"engine":"clean-v1","steps":[{"op":"missing","column":"comment","mode":"empty_to_null"}]}`
	check("POST", review, request(mux, "POST", review, b, plan, ""), 200)
	check("POST", review, request(mux, "POST", review, b, `{"engine":"clean-v1","steps":[]}`, ""), 200)
	run := func(token, body string, status int) studio.Job {
		req := httptest.NewRequest("POST", "/api/v1"+transforms, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", key2)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		check("POST", transforms, w, status)
		var job studio.Job
		if status == 202 && json.Unmarshal(w.Body.Bytes(), &job) != nil {
			t.Fatal("bad transform")
		}
		return job
	}
	run(b, plan, 403)
	run(a, strings.Replace(plan, "comment", "canary", 1), 422)
	run(a, strings.Replace(plan, "clean-v1", "clean-v2", 1), 422)
	run(a, "{", 400)
	job := run(a, plan, 202)
	if job.ID == "" || run(a, plan, 202).ID != job.ID {
		t.Fatal("duplicate transform")
	}
	run(a, strings.Replace(plan, "empty_to_null", "drop", 1), 409)
	pollRun := transforms + "/" + job.ID
	profile("GET", b, pollRun, "", 200)
	profile("GET", a, profiles+"/"+job.ID, "", 404)
	profile("DELETE", b, pollRun, "", 403)
	profile("DELETE", a, pollRun, "", 200)
	base := strings.TrimSuffix(path, "/datasets") + "/pipelines"
	call := func(token, endpoint, body, tag string, status int) *httptest.ResponseRecorder {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/api/v1"+endpoint, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", "cccccccc-aaaa-4aaa-aaaa-aaaaaaaaaaa"+tag)
		if tag != "0" {
			req.Header.Set("If-Match", `"1"`)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		check(method, endpoint, w, status)
		return w
	}
	def := fmt.Sprintf(`{"name":"Orders","example":{"dataset":"%s","version":1},"graph":{"slot":"month","engine":"clean-v1",
	 "nodes":[{"id":"i","kind":"input"},{"id":"o","kind":"output"},{"id":"t","kind":"transform","step":{"op":"trim","column":"comment"}}],
	 "edges":[{"source":"i","target":"t","from":"out","to":"in"},{"source":"t","target":"o","from":"out","to":"in"}]}}`, v.Dataset)
	call(b, base, def, "0", 403)
	call(a, base, "{", "0", 400)
	call(a, base, strings.Replace(def, "comment", "canary", 1), "0", 422)
	saved := call(a, base, def, "0", 201)
	item := strings.TrimPrefix(saved.Header().Get("Location"), "/api/v1")
	if item == "" || call(a, base, def, "0", 201).Header().Get("Location") != saved.Header().Get("Location") {
		t.Fatal("revision replay")
	}
	call(b, base, "", "0", 200)
	call(b, item, "", "0", 200)
	call(b, strings.Replace(item, base, strings.TrimSuffix(other, "/datasets")+"/pipelines", 1), "", "0", 404)
	revisions := strings.TrimSuffix(item, "/1")
	call(a, revisions, def, "0", 428)
	call(a, revisions, def, "1", 201)
	call(a, revisions, def, "2", 412)
	binding := fmt.Sprintf(`{"slot":"month","dataset":"%s","version":1}`, v.Dataset)
	call(b, item+"/runs", binding, "3", 403)
	call(a, item+"/runs", "{}", "3", 422)
	call(a, item+"/runs", strings.Replace(binding, "month", "other", 1), "3", 422)
	call(a, item+"/runs", strings.Replace(binding, v.Dataset, key, 1), "3", 404)
	runPath := strings.TrimPrefix(call(a, item+"/runs", binding, "3", 202).Header().Get("Location"), "/api/v1")
	call(a, item+"/runs", binding, "3", 202)
	call(a, revisions+"/2/runs", binding, "3", 409)
	call(a, item, "", "0", 200)
	pinned := profile("GET", b, runPath, "", 200)
	if pinned.Pipeline == nil || pinned.Pipeline.Revision != 1 {
		t.Fatal("missing revision")
	}
	profile("DELETE", a, runPath, "", 200)
	foreignUpload := upload(b, other, next, key, payload(next, ""), false)
	check("POST", other, foreignUpload, 201)
	var foreign studio.Version
	if err := json.Unmarshal(foreignUpload.Body.Bytes(), &foreign); err != nil {
		t.Fatal(err)
	}
	multi := fmt.Sprintf(`{"name":"Join","example":{"dataset":"%s","version":1},"secondary":{"dataset":"%s","version":2},"graph":{"slot":"month","secondarySlot":"historical","engine":"multi-v1",
	 "nodes":[{"id":"i","kind":"input"},{"id":"s","kind":"secondary"},{"id":"o","kind":"output"},{"id":"m","kind":"combine","combine":{"op":"join","mode":"inner","duplicates":"reject","pairs":[{"left":"id","right":"id"}]}}],
	 "edges":[{"source":"i","target":"m","from":"out","to":"in"},{"source":"s","target":"m","from":"out","to":"right"},{"source":"m","target":"o","from":"out","to":"in"}]}}`, v.Dataset, v.Dataset)
	multiItem := strings.TrimPrefix(call(a, base, multi, "4", 201).Header().Get("Location"), "/api/v1")
	call(b, multiItem, "", "0", 200)
	call(a, multiItem+"/runs", binding, "5", 422)
	multiBinding := func(dataset string, version int) string {
		return fmt.Sprintf(`{"slot":"month","dataset":"%s","version":1,"secondary":{"slot":"historical","dataset":"%s","version":%d}}`, v.Dataset, dataset, version)
	}
	call(a, multiItem+"/runs", multiBinding(foreign.Dataset, 1), "5", 404)
	call(b, multiItem+"/runs", multiBinding(v.Dataset, 2), "5", 403)
	multiRun := call(a, multiItem+"/runs", multiBinding(v.Dataset, 2), "5", 202)
	multiPath := strings.TrimPrefix(multiRun.Header().Get("Location"), "/api/v1")
	multiJob := profile("GET", b, multiPath, "", 200)
	if multiJob.Secondary == nil || multiJob.Secondary.Dataset != v.Dataset || multiJob.Secondary.Version != 2 || multiJob.Profiler != "multi-v1" {
		t.Fatal("missing second input")
	}
	call(a, multiItem+"/runs", multiBinding(v.Dataset, 1), "5", 409)
	profile("DELETE", a, multiPath, "", 200)
	call(b, multiItem, "", "0", 200)
	list(a, 200, 2)
	check("POST", path, upload(b, path, next, key2, replacement, false), 403)
	if err := store.SetRole(ctx, "alice", "bob", "none"); err != nil {
		t.Fatal(err)
	}
	view(b, path, 1, 404)
	profile("GET", b, poll, "", 404)
	call(b, item, "", "0", 404)
	call(b, base, "", "0", 404)
	profile("GET", b, runPath, "", 404)
	profile("GET", b, pollRun, "", 404)
	check("POST", review, request(mux, "POST", review, b, plan, ""), 404)
	profile("GET", b, strings.Replace(poll, path, other, 1), "", 404)
}
