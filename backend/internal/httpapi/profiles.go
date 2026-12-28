package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"rowcraft/internal/progress"
	"rowcraft/internal/studio"
)

func (a api) profiles(routes *http.ServeMux, base string, cache *progress.Cache) {
	handle := func(w http.ResponseWriter, r *http.Request) {
		version, err := strconv.ParseInt(r.PathValue("version"), 10, 32)
		if err != nil || version < 1 {
			failure(w, studio.ErrHidden)
			return
		}
		in := studio.Input{Dataset: r.PathValue("dataset"), Version: int(version)}
		var job studio.Job
		status := 200
		if r.Method == "POST" {
			if r.ContentLength != 0 {
				problem(w, 400, "unexpected_body")
				return
			}
			job, err = a.store.Submit(r.Context(), scope(r), in, r.Header.Get("Idempotency-Key"))
			status = 202
		} else {
			job, err = a.store.Job(r.Context(), scope(r), in, r.PathValue("job"), r.Method == "DELETE")
		}
		if errors.Is(err, studio.ErrCapacity) {
			problem(w, 429, "profile_capacity")
			return
		}
		if err != nil {
			csvFailure(w, err)
			return
		}
		if job.ID == "" {
			w.WriteHeader(204)
			return
		}
		if status == 202 {
			w.Header().Set("Location", r.URL.Path+"/"+job.ID)
		}
		if job.State == "running" {
			job.Progress = cache.Read(r.Context(), job.ID, len(job.Attempts))
		}
		send(w, status, job)
	}
	routes.HandleFunc("POST "+base, handle)
	routes.HandleFunc("GET "+base, handle)
	routes.HandleFunc("GET "+base+"/{job}", handle)
	routes.HandleFunc("DELETE "+base+"/{job}", handle)
}
