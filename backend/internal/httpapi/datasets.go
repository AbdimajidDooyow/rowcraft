package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"rowcraft/internal/studio"
)

func scope(r *http.Request) studio.DatasetScope {
	return studio.DatasetScope{Token: bearer(r), Workspace: r.PathValue("workspace"), Project: r.PathValue("id")}
}

func (a api) datasets(routes *http.ServeMux, base string) {
	slots := make(chan struct{}, 2)
	bounded := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
				next(w, r)
			default:
				problem(w, 429, "import_busy")
			}
		}
	}
	routes.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		list, err := a.store.Versions(r.Context(), scope(r))
		if err != nil {
			failure(w, err)
			return
		}
		send(w, 200, list)
	})
	routes.HandleFunc("POST "+base+"/inspect", bounded(a.upload(true)))
	routes.HandleFunc("POST "+base, bounded(a.upload(false)))
	routes.HandleFunc("POST "+base+"/{dataset}/versions/{version}/preview", bounded(a.preview))
	routes.HandleFunc("POST "+base+"/{dataset}/versions/{version}/review", bounded(a.review))
}

func (a api) upload(inspect bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, scope := r.Context(), scope(r)
		if err := a.store.CanImport(ctx, scope); err != nil {
			failure(w, err)
			return
		}
		media, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "text/csv" || params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") {
			problem(w, 415, "csv_required")
			return
		}
		raw, err := url.PathUnescape(r.Header.Get("X-Import-Options"))
		var in studio.Import
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		if err != nil || len(raw) > 4096 || dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			problem(w, 400, "invalid_options")
			return
		}
		if r.ContentLength > studio.MaxCSVBytes {
			problem(w, 413, "too_large")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, studio.MaxCSVBytes))
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			problem(w, 413, "too_large")
			return
		}
		if err != nil || r.ContentLength >= 0 && r.ContentLength != int64(len(data)) {
			problem(w, 400, "interrupted")
			return
		}
		if inspect {
			csv, err := studio.Inspect(ctx, data, in.CSVOptions)
			if err != nil {
				csvFailure(w, err)
				return
			}
			send(w, 200, csv)
			return
		}
		v, err := a.store.Publish(ctx, scope, r.Header.Get("Idempotency-Key"), in, data)
		if err != nil {
			csvFailure(w, err)
			return
		}
		send(w, 201, v)
	}
}

func (a api) preview(w http.ResponseWriter, r *http.Request) {
	var q studio.Query
	if !read(w, r, &q) {
		return
	}
	n, err := strconv.ParseInt(r.PathValue("version"), 10, 32)
	if err != nil || n < 1 {
		failure(w, studio.ErrHidden)
		return
	}
	page, err := a.store.Preview(r.Context(), scope(r), r.PathValue("dataset"), int(n), q)
	if err != nil {
		csvFailure(w, err)
		return
	}
	send(w, 200, page)
}

func (a api) review(w http.ResponseWriter, r *http.Request) {
	var p studio.Plan
	if !readLimit(w, r, &p, 65536) {
		return
	}
	n, err := strconv.ParseInt(r.PathValue("version"), 10, 32)
	if err != nil || n < 1 {
		failure(w, studio.ErrHidden)
		return
	}
	review, err := a.store.Review(r.Context(), scope(r), studio.Input{Dataset: r.PathValue("dataset"), Version: int(n)}, p)
	if errors.Is(err, studio.ErrCapacity) {
		problem(w, 422, "plan_limit")
		return
	}
	if err != nil {
		csvFailure(w, err)
		return
	}
	send(w, 200, review)
}

func csvFailure(w http.ResponseWriter, err error) {
	var issue *studio.CSVError
	switch {
	case errors.As(err, &issue):
		if issue.Code == "invalid_step" {
			w.Header().Set("X-Step", strconv.Itoa(issue.Line))
		} else {
			w.Header().Set("X-CSV-Line", strconv.Itoa(issue.Line))
		}
		problem(w, 422, issue.Code)
	case errors.Is(err, studio.ErrReplay):
		problem(w, 409, "key_conflict")
	case errors.Is(err, studio.ErrIntegrity):
		problem(w, 500, "integrity_failure")
	default:
		failure(w, err)
	}
}
