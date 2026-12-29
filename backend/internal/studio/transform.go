package studio

import (
	"cmp"
	"context"
	"encoding/json"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Engine pins all operator and scalar semantics together.
type Plan struct {
	Graph  *Graph `json:"graph,omitempty"`
	Engine string `json:"engine"`
	Steps  []Step `json:"steps"`
}

type Step struct {
	Op      string   `json:"op"`
	Column  string   `json:"column,omitempty"`
	Columns []string `json:"columns,omitempty"`
	Name    string   `json:"name,omitempty"`
	Mode    string   `json:"mode,omitempty"`
	Target  string   `json:"target,omitempty"`
	Value   *string  `json:"value,omitempty"`
}

type Counts struct {
	Input    int `json:"input"`
	Kept     int `json:"kept"`
	Removed  int `json:"removed"`
	Rejected int `json:"rejected"`
	Invalid  int `json:"invalid"`
}

type operation struct {
	Step
	indexes []int
	kind    string
	schema  []Column
}

func validScalar(v, kind string) bool {
	if kind == "text" {
		return true
	}
	t := infer(v)
	return kind == t || kind == "decimal" && t == "integer"
}

func (p Plan) compile(schema []Column) ([]operation, error) {
	if p.Engine != "clean-v1" || p.Graph != nil || len(p.Steps) < 1 || len(p.Steps) > 16 {
		return nil, &CSVError{"invalid_plan", 0}
	}
	var ops []operation
	for i, s := range p.Steps {
		op, ok := s.compile(schema)
		if !ok {
			return nil, &CSVError{"invalid_step", i + 1}
		}
		ops = append(ops, op)
		schema = op.schema
	}
	return ops, nil
}

func (s Step) compile(schema []Column) (operation, bool) {
	op := operation{Step: s, schema: slices.Clone(schema)}
	names := s.Columns
	multi := s.Op == "select" || s.Op == "deduplicate"
	if multi {
		if len(names) == 0 || len(names) > len(schema) || s.Column != "" {
			return op, false
		}
	} else {
		if names != nil {
			return op, false
		}
		names = []string{s.Column}
	}
	for _, name := range names {
		i := slices.IndexFunc(schema, func(c Column) bool { return c.Name == name })
		if i < 0 || slices.Contains(op.indexes, i) {
			return op, false
		}
		op.indexes = append(op.indexes, i)
	}
	idx := op.indexes[0]
	op.kind = schema[idx].Type
	if s.Op == "derive" || s.Op == "rename" {
		if len(s.Name) > 256 || strings.TrimSpace(s.Name) == "" || strings.IndexFunc(s.Name, unicode.IsControl) >= 0 {
			return op, false
		}
		for j, c := range schema {
			if (j != idx || s.Op == "derive") && strings.TrimSpace(c.Name) == strings.TrimSpace(s.Name) {
				return op, false
			}
		}
	} else if s.Name != "" {
		return op, false
	}
	if s.Op != "cast" && s.Target != "" {
		return op, false
	}
	if s.Value != nil && (len(*s.Value) > 1024 || strings.ContainsRune(*s.Value, 0) || !validScalar(*s.Value, op.kind)) {
		return op, false
	}
	simple := s.Mode == "" && s.Value == nil
	switch s.Op {
	case "select":
		op.schema = nil
		for _, j := range op.indexes {
			op.schema = append(op.schema, schema[j])
		}
		return op, simple
	case "rename":
		op.schema[idx].Name = s.Name
		return op, simple
	case "deduplicate":
		return op, simple
	case "trim":
		return op, simple && op.kind == "text"
	case "cast":
		op.schema[idx].Type = s.Target
		return op, s.Value == nil && (s.Mode == "null" || s.Mode == "reject") && slices.Contains([]string{"integer", "decimal", "boolean", "date", "text"}, s.Target)
	case "missing":
		return op, s.Mode == "fill" && s.Value != nil || (s.Mode == "drop" || s.Mode == "empty_to_null") && s.Value == nil
	case "filter":
		switch s.Mode {
		case "is_null", "present", "empty":
			return op, s.Value == nil
		case "eq", "ne", "gt", "lt":
			return op, s.Value != nil
		case "contains":
			return op, s.Value != nil && op.kind == "text"
		}
	case "derive":
		kind := "text"
		if s.Mode == "length" {
			kind = "integer"
		}
		op.schema = append(op.schema, Column{s.Name, kind})
		return op, len(schema) < 128 && s.Value == nil && op.kind == "text" && (s.Mode == "upper" || s.Mode == "lower" || s.Mode == "length")
	}
	return op, false
}

func numeric(kind string) bool { return kind == "integer" || kind == "decimal" }

func (op operation) matches(v *string) bool {
	if v == nil {
		return op.Mode == "is_null"
	}
	switch op.Mode {
	case "is_null":
		return false
	case "present":
		return true
	case "empty":
		return *v == ""
	case "contains":
		return strings.Contains(*v, *op.Value)
	}
	d := cmp.Compare(*v, *op.Value)
	if numeric(op.kind) && *v != "" {
		a, _ := new(big.Rat).SetString(*v)
		b, _ := new(big.Rat).SetString(*op.Value)
		d = a.Cmp(b)
	}
	return op.Mode == "eq" && d == 0 || op.Mode == "ne" && d != 0 || op.Mode == "lt" && d < 0 || op.Mode == "gt" && d > 0
}

// JSON tuples separate null, empty and arbitrary delimiters. Numeric keys
// compare by exact value even if their source strings have different scales.
func (op operation) key(row []*string, cols []Column) string {
	parts := make([]*string, len(op.indexes))
	for k, i := range op.indexes {
		v := row[i]
		if numeric(cols[i].Type) && v != nil && *v != "" {
			n, _ := new(big.Rat).SetString(*v)
			canonical := n.RatString()
			v = &canonical
		}
		parts[k] = v
	}
	data, _ := json.Marshal(parts)
	return string(data)
}

func (c *CSV) transform(ctx context.Context, p Plan, limit int, progress func(int)) (*CSV, []Counts, error) {
	return c.evaluate(ctx, p, limit, progress, nil)
}

func (c *CSV) evaluate(ctx context.Context, p Plan, limit int, progress func(int), enter func(int) error) (*CSV, []Counts, error) {
	ops, err := p.compile(c.Columns)
	if err != nil {
		return nil, nil, err
	}
	// Own the row slices, share only immutable cell strings.
	rows := make([][]*string, min(limit, len(c.rows)))
	for i := range rows {
		rows[i] = slices.Clone(c.rows[i])
	}
	cols := c.Columns
	counts := make([]Counts, len(ops))
	for i, op := range ops {
		if enter != nil {
			if err := enter(i + 1); err != nil {
				return nil, nil, err
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if len(rows)*len(op.schema) > 400000 {
			return nil, nil, ErrCapacity
		}
		n := &counts[i]
		n.Input = len(rows)
		seen := map[string]bool{}
		idx := op.indexes[0]
		kept := rows[:0]
		bytes := 0
		for j, row := range rows {
			if j%256 == 0 && ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			v := row[idx]
			switch op.Op {
			case "select":
				selected := make([]*string, len(op.indexes))
				for k, index := range op.indexes {
					selected[k] = row[index]
				}
				row = selected
			case "trim":
				if v != nil {
					t := strings.TrimSpace(*v)
					row[idx] = &t
				}
			case "filter":
				if !op.matches(v) {
					n.Removed++
					continue
				}
			case "deduplicate":
				key := op.key(row, cols)
				if seen[key] {
					n.Removed++
					continue
				}
				seen[key] = true
			case "cast":
				if v != nil && !validScalar(*v, op.Target) {
					n.Invalid++
					if op.Mode == "reject" {
						n.Rejected++
						continue
					}
					row[idx] = nil
				}
			case "missing":
				if op.Mode == "empty_to_null" && v != nil && *v == "" {
					row[idx] = nil
				}
				if v == nil {
					if op.Mode == "drop" {
						n.Removed++
						continue
					}
					if op.Mode == "fill" {
						row[idx] = op.Value
					}
				}
			case "derive":
				var result *string
				if v != nil {
					var t string
					switch op.Mode {
					case "length":
						t = strconv.Itoa(utf8.RuneCountInString(*v))
					case "upper":
						t = strings.ToUpper(*v)
					case "lower":
						t = strings.ToLower(*v)
					}
					result = &t
				}
				row = append(row, result)
			}
			for _, cell := range row {
				if cell != nil {
					bytes += len(*cell)
					if len(*cell) > 16384 || bytes > MaxCSVBytes {
						return nil, nil, ErrCapacity
					}
				}
			}
			kept = append(kept, row)
		}
		rows, cols = kept, op.schema
		n.Kept = len(rows)
		if n.Kept+n.Removed+n.Rejected != n.Input {
			return nil, nil, ErrIntegrity
		}
		if progress != nil {
			progress(10 + 60*(i+1)/len(ops))
		}
	}
	return &CSV{Columns: cols, rows: rows, Count: len(rows), Dialect: "typed-v1"}, counts, nil
}
