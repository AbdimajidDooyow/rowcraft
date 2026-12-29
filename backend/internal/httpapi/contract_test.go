package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Compile the response schemas in place so local component references resolve
// against the same document that clients consume.
func contract(t *testing.T) func(method, path string, w *httptest.ResponseRecorder) {
	t.Helper()
	raw, err := os.ReadFile("../../openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	const base = "https://rowcraft.invalid/openapi.json"
	if err = compiler.AddResource(base, doc); err != nil {
		t.Fatal(err)
	}
	return func(method, path string, w *httptest.ResponseRecorder) {
		t.Helper()
		parts := strings.Split(path, "/")
		if len(parts) > 2 && parts[1] == "workspaces" {
			parts[2] = "{workspace}"
		}
		if len(parts) > 4 {
			parts[4] = "{id}"
		}
		if len(parts) >= 8 && parts[5] == "pipelines" {
			parts[6] = "{pipeline}"
			if len(parts) >= 9 {
				parts[8] = "{revision}"
			}
		}
		if len(parts) >= 10 && parts[7] == "versions" {
			parts[6], parts[8] = "{dataset}", "{version}"
			if len(parts) == 11 {
				parts[10] = "{job}"
			}
		}
		route := "/api/v1" + strings.Join(parts, "/")
		node := any(doc)
		for _, key := range []string{"paths", route, strings.ToLower(method), "responses", strconv.Itoa(w.Code)} {
			obj, _ := node.(map[string]any)
			node = obj[key]
			if node == nil {
				t.Fatalf("undocumented %s %s response %d", method, route, w.Code)
			}
		}
		if w.Code == 204 {
			if w.Body.Len() != 0 {
				t.Fatal("unexpected response body")
			}
			return
		}
		escape := func(key string) string { return strings.ReplaceAll(key, "/", "~1") }
		pointer := "#/paths/" + escape(route) + "/" + strings.ToLower(method) + "/responses/" + strconv.Itoa(w.Code)
		if ref, ok := node.(map[string]any)["$ref"].(string); ok {
			pointer = ref
		}
		schema, err := compiler.Compile(base + pointer + "/content/" + escape(w.Header().Get("Content-Type")) + "/schema")
		if err != nil {
			t.Fatal(err)
		}
		var value any
		if err = json.Unmarshal(w.Body.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		if schema.Validate(value) != nil {
			t.Fatalf("invalid %s %s response for %d", method, route, w.Code)
		}
	}
}
