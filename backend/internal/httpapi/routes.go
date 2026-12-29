// Package httpapi maps the studio service to the versioned HTTP contract.
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"rowcraft/internal/progress"
	"rowcraft/internal/studio"
)

type api struct{ store *studio.Store }

func Register(mux *http.ServeMux, store *studio.Store) {
	RegisterWithProgress(mux, store, nil)
}

func RegisterWithProgress(mux *http.ServeMux, store *studio.Store, cache *progress.Cache) {
	a := api{store}
	routes := http.NewServeMux()
	routes.HandleFunc("POST /api/v1/sessions", a.login)
	routes.HandleFunc("DELETE /api/v1/sessions/current", a.logout)
	routes.HandleFunc("GET /api/v1/workspaces", a.workspaces)
	const projects = "/api/v1/workspaces/{workspace}/projects"
	a.pipelines(routes, projects+"/{id}/pipelines")
	a.datasets(routes, projects+"/{id}/datasets")
	const version = projects + "/{id}/datasets/{dataset}/versions/{version}"
	a.jobs(routes, version+"/profiles", cache, "full-v1")
	a.jobs(routes, version+"/transforms", cache, "clean-v1")
	routes.HandleFunc("GET "+projects, a.projects)
	routes.HandleFunc("GET "+projects+"/{id}", a.projects)
	routes.HandleFunc("POST "+projects, a.change)
	routes.HandleFunc("PATCH "+projects+"/{id}", a.change)
	routes.HandleFunc("DELETE "+projects+"/{id}", a.change)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Request-ID", rand.Text())
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		if r.URL.Path != "/api/v1/sessions" && bearer(r) == "" {
			failure(w, studio.ErrSession)
			return
		}
		routes.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearer(r *http.Request) string {
	value, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(value) != 43 {
		return ""
	}
	return value
}

func read(w http.ResponseWriter, r *http.Request, dst any) bool {
	return readLimit(w, r, dst, 4096)
}

func readLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		problem(w, 415, "json_required")
		return false
	}
	reader := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	reader.DisallowUnknownFields()
	if reader.Decode(dst) != nil || reader.Decode(new(any)) != io.EOF {
		problem(w, 400, "invalid_json")
		return false
	}
	return true
}

func send(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func problem(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "code": code, "requestId": w.Header().Get("X-Request-ID")})
}

func failure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, studio.ErrSession):
		problem(w, 401, "unauthorized")
	case errors.Is(err, studio.ErrHidden):
		problem(w, 404, "not_found")
	case errors.Is(err, studio.ErrDenied):
		problem(w, 403, "read_only")
	case errors.Is(err, studio.ErrName):
		problem(w, 422, "invalid_name")
	case errors.Is(err, studio.ErrDuplicate):
		problem(w, 409, "duplicate_name")
	case errors.Is(err, studio.ErrStale):
		problem(w, 412, "revision_conflict")
	default:
		problem(w, 503, "unavailable")
	}
}

func (a api) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if !read(w, r, &in) {
		return
	}
	token, err := a.store.SignIn(r.Context(), in.Key)
	if err != nil {
		failure(w, err)
		return
	}
	send(w, 201, map[string]string{"token": token})
}

func (a api) logout(w http.ResponseWriter, r *http.Request) {
	if err := a.store.SignOut(r.Context(), bearer(r)); err != nil {
		failure(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a api) workspaces(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.Workspaces(r.Context(), bearer(r))
	if err != nil {
		failure(w, err)
		return
	}
	send(w, 200, list)
}

func (a api) projects(w http.ResponseWriter, r *http.Request) {
	ws, id := r.PathValue("workspace"), r.PathValue("id")
	if id == "" {
		list, err := a.store.Projects(r.Context(), bearer(r), ws)
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, list)
		return
	}
	p, err := a.store.Project(r.Context(), bearer(r), ws, id)
	if err != nil {
		failure(w, err)
		return
	}
	project(w, 200, p)
}

func project(w http.ResponseWriter, status int, p studio.Project) {
	w.Header().Set("ETag", fmt.Sprintf(`"%d"`, p.Revision))
	send(w, status, p)
}

func matchRevision(w http.ResponseWriter, r *http.Request) (int, bool) {
	tag := r.Header.Get("If-Match")
	if tag == "" {
		problem(w, 428, "revision_required")
		return 0, false
	}
	n, err := strconv.Atoi(strings.Trim(tag, `"`))
	if err != nil || n < 1 || tag != fmt.Sprintf(`"%d"`, n) {
		problem(w, 400, "invalid_revision")
		return 0, false
	}
	return n, true
}

func (a api) change(w http.ResponseWriter, r *http.Request) {
	c := studio.Change{ID: r.PathValue("id"), Delete: r.Method == "DELETE"}
	if c.ID != "" {
		n, ok := matchRevision(w, r)
		if !ok {
			return
		}
		c.Revision = n
	}
	if !c.Delete {
		var in struct {
			Name string `json:"name"`
		}
		if !read(w, r, &in) {
			return
		}
		c.Name = in.Name
	}
	p, err := a.store.ChangeProject(r.Context(), bearer(r), r.PathValue("workspace"), c)
	if err != nil {
		failure(w, err)
		return
	}
	if c.Delete {
		w.WriteHeader(204)
		return
	}
	if c.ID == "" {
		w.Header().Set("Location", r.URL.Path+"/"+p.ID)
		project(w, 201, p)
		return
	}
	project(w, 200, p)
}
