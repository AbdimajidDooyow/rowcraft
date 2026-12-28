package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"rowcraft/internal/progress"
	"rowcraft/internal/studio"
)

func (a api) jobs(routes *http.ServeMux, base string, cache *progress.Cache, kind string) {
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
			var plan *studio.Plan
			if kind == "clean-v1" {
				plan = &studio.Plan{}
				if !readLimit(w, r, plan, 65536) {
					return
				}
			} else if r.ContentLength != 0 {
				problem(w, 400, "unexpected_body")
				return
			}
			job, err = a.store.SubmitPlan(r.Context(), scope(r), in, r.Header.Get("Idempotency-Key"), plan)
			status = 202
		} else {
			job, err = a.store.ReadJob(r.Context(), scope(r), in, r.PathValue("job"), r.Method == "DELETE", kind)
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
