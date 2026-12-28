package studio

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"os/exec"
	"slices"
	"strings"
)

type Profile struct {
	Rows       int       `json:"rows"`
	Duplicates int       `json:"duplicates"`
	Method     string    `json:"method"`
	Columns    []Metrics `json:"columns"`
}

type Metrics struct {
	Column
	Nulls      int           `json:"nulls"`
	Empty      int           `json:"empty"`
	Distinct   int           `json:"distinct"`
	Repeated   int           `json:"repeated"`
	Whitespace int           `json:"whitespace"`
	MaxLength  int           `json:"maxLength"`
	Expected   string        `json:"expected"`
	Violations int           `json:"violations"`
	Outliers   int           `json:"outliers"`
	Range      *Distribution `json:"range"`
}

type Distribution struct {
	Min    string `json:"min"`
	Max    string `json:"max"`
	Mean   string `json:"mean"`
	Median string `json:"median"`
	Q1     string `json:"q1"`
	Q3     string `json:"q3"`
}

type aggregate struct {
	Index       int `json:"idx"`
	Nulls       int
	Empty       int
	Cardinality int
	Longest     int
	Repeats     int
	Total       int
}

// Only fixed SQL and base64 (no quotes or control characters) reach the CLI.
// Preserve Go's CSV/null semantics. Never interpret headers as identifiers.
func (c *CSV) Analyze(ctx context.Context, engine string, memoryMB int, progress func(int)) (*Profile, error) {
	if memoryMB == 0 {
		memoryMB = 128
	}
	if memoryMB < 1 || memoryMB > 128 {
		return nil, ErrCapacity
	}
	if c.Count == 0 {
		result := &Profile{Method: "full"}
		for _, col := range c.Columns {
			result.Columns = append(result.Columns, Metrics{Column: col})
		}
		return result, nil
	}
	var sql bytes.Buffer
	fmt.Fprintf(&sql, `SET threads=1;
SET memory_limit='%dMB';
SET max_temp_directory_size='0B';
SET autoinstall_known_extensions=false;
SET autoload_known_extensions=false;
SET enable_external_access=false;
SET lock_configuration=true;
CREATE TABLE records(c VARCHAR[]);
`, memoryMB)
	for start := 0; start < c.Count; {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		end := min(c.Count, start+512)
		batch, err := json.Marshal(c.rows[start:end])
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&sql, `INSERT INTO records SELECT unnest(from_json(decode(from_base64('%s')), '[["VARCHAR"]]'));
`, base64.StdEncoding.EncodeToString(batch))
		start = end
	}
	sql.WriteString(`WITH cells AS (SELECT generate_subscripts(c,1) AS idx,unnest(c) AS v FROM records)
 SELECT idx,count(*) AS total,count(*)-count(v) AS nulls,count(*) FILTER(WHERE v='') AS empty,
 count(DISTINCT v) AS cardinality,coalesce(max(length(v)),0) AS longest,
 (SELECT count(*)-count(DISTINCT c) FROM records) AS repeats
 FROM cells GROUP BY idx ORDER BY idx;
`)
	progress(25)
	cmd := exec.CommandContext(ctx, engine, "-no-init", "-batch", "-bail", "-json", ":memory:")
	cmd.Env = []string{"LANG=C.UTF-8"}
	cmd.Stdin = &sql
	var output bytes.Buffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrCapacity
	}
	var counts []aggregate
	if json.Unmarshal(output.Bytes(), &counts) != nil || len(counts) != len(c.Columns) {
		return nil, ErrIntegrity
	}
	result := &Profile{Rows: c.Count, Method: "full", Duplicates: counts[0].Repeats}
	for i, col := range c.Columns {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		a := counts[i]
		if a.Index != i+1 || a.Total != c.Count || a.Cardinality+a.Nulls > c.Count {
			return nil, ErrIntegrity
		}
		m := Metrics{Column: col, Nulls: a.Nulls, Empty: a.Empty, Distinct: a.Cardinality, Repeated: c.Count - a.Nulls - a.Cardinality, MaxLength: a.Longest}
		m.quality(c.rows, i)
		result.Columns = append(result.Columns, m)
		if i%8 == 0 {
			progress(60 + 35*(i+1)/len(counts))
		}
	}
	return result, nil
}

func (m *Metrics) quality(rows [][]*string, i int) {
	kinds := map[string]int{}
	var numbers []*big.Rat
	for _, row := range rows {
		if row[i] == nil || *row[i] == "" {
			continue
		}
		value := *row[i]
		if strings.TrimSpace(value) != value {
			m.Whitespace++
		}
		kind := infer(value)
		if kind == "integer" || kind == "decimal" {
			kind = "number"
			n, _ := new(big.Rat).SetString(value)
			numbers = append(numbers, n)
		}
		kinds[kind]++
	}
	observed := len(rows) - m.Nulls - m.Empty
	for _, kind := range []string{"number", "date", "boolean"} {
		if kinds[kind]*2 > observed {
			m.Expected = kind
			m.Violations = observed - kinds[kind]
		}
	}
	if m.Expected != "number" {
		return
	}
	slices.SortFunc(numbers, (*big.Rat).Cmp)
	n := len(numbers)
	q1, q3 := numbers[(n-1)/4], numbers[(3*n-1)/4]
	delta := new(big.Rat).Mul(new(big.Rat).Sub(q3, q1), big.NewRat(3, 2))
	low, high := new(big.Rat).Sub(q1, delta), new(big.Rat).Add(q3, delta)
	sum := new(big.Rat)
	for _, v := range numbers {
		sum.Add(sum, v)
		if n >= 4 && (v.Cmp(low) < 0 || v.Cmp(high) > 0) {
			m.Outliers++
		}
	}
	median := new(big.Rat).Add(numbers[(n-1)/2], numbers[n/2])
	median.Quo(median, big.NewRat(2, 1))
	m.Range = &Distribution{Min: exact(numbers[0]), Max: exact(numbers[n-1]), Q1: exact(q1), Q3: exact(q3), Median: exact(median), Mean: sum.Quo(sum, big.NewRat(int64(n), 1)).FloatString(6)}
}

func exact(n *big.Rat) string {
	places, _ := n.FloatPrec()
	return n.FloatString(places)
}
