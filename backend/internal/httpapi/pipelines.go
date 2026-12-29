package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"rowcraft/internal/studio"
)

func (a api) pipelines(routes *http.ServeMux, base string) {
	revisions := base + "/{pipeline}/revisions"
	item := revisions + "/{revision}"
	routes.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		list, err := a.store.Revisions(r.Context(), scope(r))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, list)
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		ref := studio.RevisionRef{Pipeline: r.PathValue("pipeline")}
		if ref.Pipeline != "" {
			n, ok := matchRevision(w, r)
			if !ok {
				return
			}
			ref.Revision = n
		}
		var d studio.Definition
		if !readLimit(w, r, &d, 65536) {
			return
		}
		info, err := a.store.SaveRevision(r.Context(), scope(r), ref, d, r.Header.Get("Idempotency-Key"))
		if err != nil {
			csvFailure(w, err)
			return
		}
		path := r.URL.Path
		if ref.Pipeline == "" {
			path += "/" + info.Pipeline + "/revisions"
		}
		w.Header().Set("Location", path+"/"+strconv.Itoa(info.Revision))
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, info.Revision))
		send(w, 201, info)
	}
	routes.HandleFunc("POST "+base, save)
	routes.HandleFunc("POST "+revisions, save)
	readOrRun := func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.ParseInt(r.PathValue("revision"), 10, 32)
		if err != nil || n < 1 {
			failure(w, studio.ErrHidden)
			return
		}
		ref := studio.RevisionRef{Pipeline: r.PathValue("pipeline"), Revision: int(n)}
		if r.Method == "GET" || r.Method == "HEAD" {
			rev, err := a.store.Revision(r.Context(), scope(r), ref)
			if err != nil {
				failure(w, err)
				return
			}
			send(w, 200, rev)
			return
		}
		var binding studio.Binding
		if !read(w, r, &binding) {
			return
		}
		job, err := a.store.RunPipeline(r.Context(), scope(r), ref, binding, r.Header.Get("Idempotency-Key"))
		if errors.Is(err, studio.ErrCapacity) {
			problem(w, 429, "profile_capacity")
			return
		}
		if err != nil {
			csvFailure(w, err)
			return
		}
		w.Header().Set("Location", fmt.Sprintf("/api/v1/workspaces/%s/projects/%s/datasets/%s/versions/%d/transforms/%s", scope(r).Workspace, scope(r).Project, job.Dataset, job.Version, job.ID))
		send(w, 202, job)
	}
	routes.HandleFunc("GET "+item, readOrRun)
	routes.HandleFunc("POST "+item+"/runs", readOrRun)
}
