package studio

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestProfile(t *testing.T) {
	engine := os.Getenv("ROWCRAFT_DUCKDB")
	if engine == "" {
		t.Skip("set ROWCRAFT_DUCKDB")
	}
	for _, tc := range []struct {
		name, csv                                                string
		literal                                                  bool
		duplicates, nulls, empty, distinct, violations, outliers int
	}{
		{"quality", "id,amount\n001,1\n001,1\n002,2\n003,2\n004,3\n005,100\n006,bad\n007,\\N\n008,", false, 1, 1, 1, 6, 1, 1},
		{"dates", "id,date\n1,2026-02-28\n2,2026-02-29\n3,2026-02-27", false, 0, 0, 0, 3, 1, 0},
		{"literal", "a,b\n1,\\N\n2,\n3,\"\\N\"", true, 0, 0, 1, 2, 0, 0},
		{"null", "a,b\n1,\\N\n1,\\N", false, 1, 2, 0, 0, 0, 0},
		{"text", "a,b\n1,\".quit\n';--\"\n2, æ–‡ ", false, 0, 0, 0, 2, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Inspect(t.Context(), []byte(tc.csv), CSVOptions{LiteralNull: tc.literal})
			if err != nil {
				t.Fatal(err)
			}
			p, err := c.Analyze(t.Context(), engine, 128, func(int) {})
			if err != nil {
				t.Fatal(err)
			}
			m := p.Columns[1]
			if p.Rows != c.Count || p.Duplicates != tc.duplicates || m.Nulls != tc.nulls || m.Empty != tc.empty || m.Distinct != tc.distinct || m.Violations != tc.violations || m.Outliers != tc.outliers {
				t.Fatal("incorrect aggregate", m)
			}
			if tc.name == "quality" && (m.Range == nil || m.Range.Mean != "18.166667" || m.Range.Median != "2" || m.Repeated != 2 || p.Columns[0].Expected != "") {
				t.Fatal("numeric profile mismatch")
			}
		})
	}
	c, err := Inspect(t.Context(), []byte("a,b\n"+strings.Repeat("1,"+strings.Repeat("x", 1024)+"\n", 3800)), CSVOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if p, err := c.Analyze(t.Context(), engine, 1, func(int) {}); !errors.Is(err, ErrCapacity) || p != nil {
		t.Fatal("memory limit did not fail closed")
	}
	if p, err := c.Analyze(t.Context(), engine, 128, func(int) {}); err != nil || p.Duplicates != 3799 {
		t.Fatal("normal budget", err)
	}
}
