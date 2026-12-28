package studio

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"rowcraft/internal/testdb"
)

func TestCSV(t *testing.T) {
	input := "\ufeffID;Amount;Active;Date;Note\r\n001;10;true;2026-01-02;\"two\r\nlines\"\r\n002;2.50;false;2026-01-03;\\N\r\n003;2.50;false;2026-01-03;\"\"\r\n"
	data := []byte(input)
	c, err := Inspect(t.Context(), data, CSVOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if c.Dialect != "semicolon" || c.Count != 3 || string(data) != input || *c.Sample[0][0] != "001" || *c.Sample[0][4] != "two\nlines" || c.Sample[1][4] != nil || *c.Sample[2][4] != "" {
		t.Fatal("round trip mismatch")
	}
	for i, want := range []string{"text", "decimal", "boolean", "date", "text"} {
		if c.Columns[i].Type != want {
			t.Fatalf("type %d: %v", i, c.Columns[i])
		}
	}
	index := 1
	for offset, want := range []int{2, 3, 1} {
		page, err := c.Page(Query{Sort: &index, Offset: offset, Limit: 1})
		if err != nil || page.Total != 3 || page.Rows[0].Number != want {
			t.Fatal("unstable numeric order")
		}
	}
	page, err := c.Page(Query{Search: "FALSE", Limit: 10})
	if err != nil || page.Total != 2 {
		t.Fatal("filter")
	}
	c, err = Inspect(t.Context(), data, CSVOptions{LiteralNull: true, Text: []int{1}})
	if err != nil || *c.Sample[1][4] != `\N` || c.Columns[1].Type != "text" {
		t.Fatal("overrides")
	}
	c, err = Inspect(t.Context(), []byte("id\tvalue\n01\tquoted, comma"), CSVOptions{})
	if err != nil || c.Dialect != "tab" {
		t.Fatal("tab")
	}
}

func TestCSVLimits(t *testing.T) {
	for _, tc := range []struct{ input, code string }{
		{"a,b\ncanary", "wrong_width"}, {"a,b\n1,\"canary", "invalid_quotes"}, {"a,b\n", "no_records"},
		{"a,a\n1,2", "invalid_header"}, {"a,\n1,2", "invalid_header"}, {"a\n\xff", "invalid_encoding"},
		{"a\n" + strings.Repeat("x", 16385), "field_too_long"},
		{strings.Repeat("a,", 128) + "last\n", "too_many_columns"},
		{"a\n" + strings.Repeat("x\n", 50001), "too_many_rows"},
		{"a,b,c,d,e,f,g,h,i\n" + strings.Repeat("1,2,3,4,5,6,7,8,9\n", 44445), "too_many_rows"},
	} {
		_, err := Inspect(t.Context(), []byte(tc.input), CSVOptions{})
		var problem *CSVError
		if !errors.As(err, &problem) || problem.Code != tc.code {
			t.Errorf("expected %s got %v", tc.code, err)
		}
	}
}

func TestDatasetUpgradeAndIntegrity(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.apply(ctx, files[:2]); err != nil {
		t.Fatal(err)
	}
	key, err := s.Provision(ctx, "demo", false)
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.SignIn(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := s.Workspaces(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.ChangeProject(ctx, token, ws[0].ID, Change{Name: "existing"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	scope := DatasetScope{token, ws[0].ID, p.ID}
	raw := []byte("\xef\xbb\xbfid,note\r\n001,\"A\r\nB\"\r\n")
	in := Import{Name: "A", Filename: "A.csv", Checksum: checksum(raw)}
	v, err := s.Publish(ctx, scope, "11111111-1111-4111-8111-111111111111", in, raw)
	if err != nil {
		t.Fatal(err)
	}
	var saved []byte
	if err = s.db.QueryRow(ctx, "SELECT source FROM dataset_versions").Scan(&saved); err != nil || !bytes.Equal(raw, saved) {
		t.Fatal("source bytes changed")
	}
	if _, err = s.db.Exec(ctx, "UPDATE dataset_versions SET checksum='bad'"); err == nil {
		t.Fatal("checksum constraint absent")
	}
	if _, err = s.db.Exec(ctx, "UPDATE dataset_versions SET row_count=2"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Preview(ctx, scope, v.Dataset, 1, Query{Limit: 5}); !errors.Is(err, ErrIntegrity) {
		t.Fatal("inconsistent metadata returned")
	}
	if _, err = s.ChangeProject(ctx, token, scope.Workspace, Change{ID: p.ID, Revision: 1, Delete: true}); !errors.Is(err, ErrStale) {
		t.Fatal("stale delete")
	}
	if _, err = s.ChangeProject(ctx, token, scope.Workspace, Change{ID: p.ID, Revision: 2, Delete: true}); err != nil {
		t.Fatal(err)
	}
	var counts []int
	if err = s.db.QueryRow(ctx, "SELECT ARRAY[(SELECT count(*) FROM datasets),(SELECT count(*) FROM dataset_versions)]").Scan(&counts); err != nil || !reflect.DeepEqual(counts, []int{0, 0}) {
		t.Fatal("orphaned data", err)
	}
}
