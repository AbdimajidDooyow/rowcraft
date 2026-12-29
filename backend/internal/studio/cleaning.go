package studio

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// The schema is inside the checksum, including for a zero-row result.
type snapshot struct {
	Columns []Column    `json:"columns"`
	Rows    [][]*string `json:"rows"`
}

type Output struct {
	Diff       *DiffCounts `json:"diff,omitempty"`
	Version    int         `json:"version"`
	Checksum   string      `json:"checksum"`
	Counts     []Counts    `json:"counts"`
	Duplicates int         `json:"duplicates"`
	data       []byte
	columns    []Column
}

func (c *CSV) Clean(ctx context.Context, plan Plan, engine string, mb int, report func(int)) (*Output, error) {
	return c.ExecutePlan(ctx, plan, engine, mb, report, nil)
}

func (c *CSV) ExecutePlan(ctx context.Context, plan Plan, engine string, mb int, report func(int), enter func(int) error) (*Output, error) {
	result, counts, err := c.evaluate(ctx, plan, c.Count, report, enter)
	if err != nil {
		return nil, err
	}
	if enter != nil {
		if err := enter(len(plan.Steps) + 1); err != nil {
			return nil, err
		}
	}
	return stageOutput(ctx, result, counts, engine, mb, report)
}

func stageOutput(ctx context.Context, result *CSV, counts []Counts, engine string, mb int, report func(int)) (*Output, error) {
	data, err := json.Marshal(snapshot{result.Columns, result.rows})
	if err != nil || len(data) > MaxCSVBytes {
		return nil, ErrCapacity
	}
	// Verify final cardinality and count exact repeated records with the
	// same DuckDB aggregation as Quality profile.
	profile, err := result.Analyze(ctx, engine, mb, func(n int) { report(70 + n/4) })
	if err != nil {
		return nil, err
	}
	if profile.Rows != counts[len(counts)-1].Kept {
		return nil, ErrIntegrity
	}
	return &Output{Checksum: checksum(data), Counts: counts, Duplicates: profile.Duplicates, data: data, columns: result.Columns}, nil
}

func verifyTyped(ctx context.Context, data []byte, hash string, cols []Column, count int) (*CSV, error) {
	var s snapshot
	if json.Unmarshal(data, &s) != nil || !slices.Equal(s.Columns, cols) || len(s.Rows) != count || count*len(cols) > 400000 {
		return nil, ErrIntegrity
	}
	for _, row := range s.Rows {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if len(row) != len(cols) {
			return nil, ErrIntegrity
		}
		for i, v := range row {
			if v != nil && (len(*v) > 16384 || *v != "" && !validScalar(*v, cols[i].Type)) {
				return nil, ErrIntegrity
			}
		}
	}
	return &CSV{Columns: cols, Count: count, rows: s.Rows, Checksum: hash, Dialect: "typed-v1"}, nil
}

type Suggestion struct {
	First    int     `json:"first,omitempty"`
	Step     Step    `json:"step"`
	Affected int     `json:"affected"`
	Row      int     `json:"row"`
	Before   string  `json:"before"`
	After    *string `json:"after"`
}

type Review struct {
	Suggestions []Suggestion `json:"suggestions"`
	Counts      []Counts     `json:"counts"`
	Columns     []Column     `json:"columns"`
	Sample      [][]*string  `json:"sample"`
}

func (s *Store) Review(ctx context.Context, scope DatasetScope, in Input, p Plan) (Review, error) {
	c, err := s.loadVersion(ctx, scope, in.Dataset, in.Version)
	if err != nil {
		return Review{}, err
	}
	review := Review{Suggestions: []Suggestion{}, Counts: []Counts{}}
	if len(p.Steps) == 0 {
		if p.Engine != "clean-v1" || p.Graph != nil || p.Steps == nil {
			return Review{}, &CSVError{"invalid_plan", 0}
		}
		review.Columns = c.Columns
		review.Sample = c.rows[:min(5, c.Count)]
		// The first changed record illustrates each rule.
		for j, col := range c.Columns {
			if ctx.Err() != nil {
				return Review{}, ctx.Err()
			}
			trim := Suggestion{Step: Step{Op: "trim", Column: col.Name}}
			empty := Suggestion{Step: Step{Op: "missing", Column: col.Name, Mode: "empty_to_null"}}
			for i, row := range c.rows {
				v := row[j]
				if v == nil {
					continue
				}
				if *v == "" {
					empty.Affected++
					if empty.Row == 0 {
						empty.Row = i + 1
					}
				} else if t := strings.TrimSpace(*v); col.Type == "text" && t != *v {
					trim.Affected++
					if trim.Row == 0 {
						trim.Row = i + 1
						trim.Before = *v
						trim.After = &t
					}
				}
			}
			var cast Suggestion
			if col.Type == "text" {
				cast = c.castSuggestion(j)
			}
			for _, a := range []Suggestion{trim, empty, cast} {
				if a.Affected > 0 {
					review.Suggestions = append(review.Suggestions, a)
				}
			}
		}
		duplicate, err := c.repeats(ctx)
		if err != nil {
			return Review{}, err
		}
		if duplicate.Affected > 0 {
			review.Suggestions = append(review.Suggestions, duplicate)
		}
		slices.SortStableFunc(review.Suggestions, func(a, b Suggestion) int { return b.Affected - a.Affected })
		review.Suggestions = review.Suggestions[:min(12, len(review.Suggestions))]
		return review, nil
	}
	result, counts, err := c.transform(ctx, p, 100, nil)
	if err != nil {
		return Review{}, err
	}
	review.Columns = result.Columns
	review.Counts = counts
	review.Sample = result.rows[:min(5, result.Count)]
	return review, nil
}

// A strict majority of non-null cells must pass the same cast that would
// run in the worker. Never suggest converting an entirely valid text ID.
func (c *CSV) castSuggestion(index int) Suggestion {
	counts := map[string]int{}
	total := 0
	for _, row := range c.rows {
		if v := row[index]; v != nil {
			kind := infer(*v)
			if kind == "integer" {
				kind = "decimal"
			}
			counts[kind]++
			total++
		}
	}
	for _, kind := range []string{"decimal", "date", "boolean"} {
		if counts[kind]*2 <= total || counts[kind] == total {
			continue
		}
		for i, row := range c.rows {
			if v := row[index]; v != nil && !validScalar(*v, kind) {
				return Suggestion{Step: Step{Op: "cast", Column: c.Columns[index].Name, Target: kind, Mode: "null"}, Affected: total - counts[kind], Row: i + 1, Before: *v}
			}
		}
	}
	return Suggestion{}
}

func (c *CSV) repeats(ctx context.Context) (Suggestion, error) {
	step := Step{Op: "deduplicate"}
	for _, col := range c.Columns {
		step.Columns = append(step.Columns, col.Name)
	}
	op, _ := step.compile(c.Columns)
	seen := map[string]int{}
	duplicate := Suggestion{Step: step}
	for i, row := range c.rows {
		if i%256 == 0 && ctx.Err() != nil {
			return Suggestion{}, ctx.Err()
		}
		key := op.key(row, c.Columns)
		if first, ok := seen[key]; ok {
			duplicate.Affected++
			if duplicate.Row == 0 {
				duplicate.Row = i + 1
				duplicate.First = first
			}
		} else {
			seen[key] = i + 1
		}
	}
	return duplicate, nil
}
