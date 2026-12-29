package studio

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func literal(v string) *string { return &v }

func TestTransform(t *testing.T) {
	ctx := t.Context()
	data := []byte("id,name,amount\n001, Äb ,2.00\n001,Äb,10\n002,,bad\n003,\\N,\\N\n004,yo,2\n")
	c, err := Inspect(ctx, data, CSVOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		step                       Step
		column                     Column
		values                     string
		removed, rejected, invalid int
	}{
		{Step{Op: "select", Columns: []string{"name", "id"}}, Column{"name", "text"}, `[" Äb ","Äb","",null,"yo"]`, 0, 0, 0},
		{Step{Op: "rename", Column: "id", Name: "order"}, Column{"order", "text"}, `["001","001","002","003","004"]`, 0, 0, 0},
		{Step{Op: "filter", Column: "amount", Mode: "ne", Value: literal("bad")}, Column{"id", "text"}, `["001","001","004"]`, 2, 0, 0},
		{Step{Op: "trim", Column: "name"}, Column{"name", "text"}, `["Äb","Äb","",null,"yo"]`, 0, 0, 0},
		{Step{Op: "cast", Column: "amount", Target: "decimal", Mode: "reject"}, Column{"amount", "decimal"}, `["2.00","10",null,"2"]`, 0, 1, 1},
		{Step{Op: "cast", Column: "amount", Target: "decimal", Mode: "null"}, Column{"amount", "decimal"}, `["2.00","10",null,null,"2"]`, 0, 0, 1},
		{Step{Op: "missing", Column: "name", Mode: "fill", Value: literal("n/a")}, Column{"name", "text"}, `[" Äb ","Äb","","n/a","yo"]`, 0, 0, 0},
		{Step{Op: "missing", Column: "name", Mode: "empty_to_null"}, Column{"name", "text"}, `[" Äb ","Äb",null,null,"yo"]`, 0, 0, 0},
		{Step{Op: "missing", Column: "name", Mode: "drop"}, Column{"id", "text"}, `["001","001","002","004"]`, 1, 0, 0},
		{Step{Op: "deduplicate", Columns: []string{"id"}}, Column{"amount", "text"}, `["2.00","bad",null,"2"]`, 1, 0, 0},
		{Step{Op: "derive", Column: "name", Mode: "length", Name: "size"}, Column{"size", "integer"}, `["4","2","0",null,"2"]`, 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.step.Op, func(t *testing.T) {
			r, n, err := c.transform(ctx, Plan{Engine: "clean-v1", Steps: []Step{tc.step}}, 100, nil)
			if err != nil {
				t.Fatal(err)
			}
			if n[0] != (Counts{5, r.Count, tc.removed, tc.rejected, tc.invalid}) {
				t.Fatal(n)
			}
			for i, col := range r.Columns {
				if col == tc.column {
					var values []*string
					for _, row := range r.rows {
						values = append(values, row[i])
					}
					got, _ := json.Marshal(values)
					if string(got) != tc.values {
						t.Fatal("unexpected values", string(got))
					}
					return
				}
			}
			t.Fatal("wrong schema")
		})
	}
	p := Plan{Engine: "clean-v1", Steps: []Step{
		{Op: "cast", Column: "amount", Target: "decimal", Mode: "null"},
		{Op: "deduplicate", Columns: []string{"amount"}},
		{Op: "filter", Column: "amount", Mode: "gt", Value: literal("2.0")},
	}}
	r, n, err := c.transform(ctx, p, 100, nil)
	if err != nil || r.Count != 1 || *r.rows[0][2] != "10" || n[1].Removed != 2 || n[2].Removed != 2 {
		t.Fatal("numeric or null comparison", n, err)
	}
	replay, counts, err := c.transform(ctx, p, 100, nil)
	original, _ := Inspect(ctx, data, CSVOptions{})
	if err != nil || !reflect.DeepEqual(r, replay) || !reflect.DeepEqual(n, counts) || !reflect.DeepEqual(original, c) {
		t.Fatal("replay or source mismatch")
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, _, err = c.transform(canceled, p, 100, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, bad := range []Step{
		{Op: "sql"}, {Op: "trim", Column: "absent"}, {Op: "rename", Column: "id", Name: " name "},
		{Op: "cast", Column: "name", Target: "date", Mode: "ignore"},
		{Op: "filter", Column: "id", Mode: "eq"}, {Op: "derive", Column: "name", Name: "x", Mode: "eval"},
		{Op: "select", Columns: []string{"id", "id"}}, {Op: "deduplicate"},
	} {
		if _, err := (Plan{Engine: "clean-v1", Steps: []Step{bad}}).compile(c.Columns); err == nil {
			t.Fatal("unsafe step", bad.Op)
		}
	}
	for _, tc := range []struct {
		v, kind string
		ok      bool
	}{
		{"2024-02-29", "date", true}, {"2025-02-29", "date", false}, {"1e2", "decimal", false}, {"001", "integer", false}, {"false", "boolean", true}, {"TRUE", "boolean", false}, {"", "decimal", false},
	} {
		if validScalar(tc.v, tc.kind) != tc.ok {
			t.Error(tc)
		}
	}
}

func TestSuggestionsUseExecutionSemantics(t *testing.T) {
	ctx := t.Context()
	c, err := Inspect(ctx, []byte("k,v\n2.00,2024-02-29\n2,2024-02-29\n3,2025-02-29\n4,\\N"), CSVOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cast := c.castSuggestion(1)
	d, err := c.repeats(ctx)
	if err != nil || cast.Row != 3 || cast.Step.Target != "date" || d.Row != 2 || d.First != 1 {
		t.Fatal("incorrect evidence")
	}
	for _, fix := range []Suggestion{cast, d} {
		_, counts, err := c.transform(ctx, Plan{Engine: "clean-v1", Steps: []Step{fix.Step}}, c.Count, nil)
		if err != nil || fix.Affected != 1 || counts[0].Invalid+counts[0].Removed != fix.Affected {
			t.Fatal("incorrect predicted impact")
		}
	}
}
