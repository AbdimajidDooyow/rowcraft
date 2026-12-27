package main

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"testing"
)

// The health schema permits one exact JSON value. Keep this check specific to
// that contract and adopt a schema validator before supporting broader shapes.
func checkHealth(t *testing.T, res *http.Response, body []byte) {
	t.Helper()
	data, err := os.ReadFile("../../openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		OpenAPI string
		Paths   map[string]map[string]struct {
			Responses map[string]struct {
				Description string
				Content     map[string]struct {
					Schema  map[string]any
					Example any
				}
			}
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	response := doc.Paths["/healthz"]["get"].Responses[strconv.Itoa(res.StatusCode)]
	if doc.OpenAPI != "3.1.0" || response.Description == "" {
		t.Fatal("missing OpenAPI 3.1 health response")
	}
	contentType := res.Header.Get("Content-Type")
	media, ok := response.Content[contentType]
	if !ok || contentType != "application/json" {
		t.Fatalf("unexpected health media type %q", contentType)
	}

	want := map[string]any{"type": "object", "const": map[string]any{"status": "ok"}}
	if !reflect.DeepEqual(media.Schema, want) {
		t.Fatal("incompatible health schema")
	}
	if !reflect.DeepEqual(media.Example, media.Schema["const"]) {
		t.Fatal("health example violates the schema")
	}
	var got any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, media.Schema["const"]) {
		t.Fatal("health response violates the schema")
	}
}
