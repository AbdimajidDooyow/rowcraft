package studio

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

type ColumnPair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

type Combine struct {
	Op         string       `json:"op"`
	Mode       string       `json:"mode,omitempty"`
	Duplicates string       `json:"duplicates,omitempty"`
	Pairs      []ColumnPair `json:"pairs"`
}

type DiffCounts struct {
	Added     int `json:"added"`
	Removed   int `json:"removed"`
	Changed   int `json:"changed"`
	Unchanged int `json:"unchanged"`
}

type combination struct {
	Combine
	left, right   operation
	before, after operation
	columns       []Column
}

func (c Combine) compile(left, right []Column) (combination, error) {
	invalid := &CSVError{"invalid_combination", 0}
	mismatch := &CSVError{"incompatible_schema", 0}
	op := combination{Combine: c}
	if len(c.Pairs) == 0 || len(c.Pairs) > min(len(left), len(right)) {
		return op, invalid
	}
	lookup := func(cols []Column, name string) int {
		return slices.IndexFunc(cols, func(col Column) bool { return col.Name == name })
	}
	for _, pair := range c.Pairs {
		l, r := lookup(left, pair.Left), lookup(right, pair.Right)
		if l < 0 || r < 0 || slices.Contains(op.left.indexes, l) || slices.Contains(op.right.indexes, r) {
			return op, invalid
		}
		if left[l].Type != right[r].Type {
			return op, mismatch
		}
		op.left.indexes = append(op.left.indexes, l)
		op.right.indexes = append(op.right.indexes, r)
	}

	switch c.Op {
	case "union":
		if c.Mode != "" || c.Duplicates != "" || len(c.Pairs) != len(left) || len(left) != len(right) {
			return op, invalid
		}
		for _, i := range op.left.indexes {
			op.columns = append(op.columns, left[i])
		}
	case "join":
		if (c.Mode != "inner" && c.Mode != "left") || (c.Duplicates != "reject" && c.Duplicates != "allow") {
			return op, invalid
		}
		op.columns = slices.Clone(left)
		for _, col := range right {
			op.columns = append(op.columns, Column{"right." + col.Name, col.Type})
		}
	case "compare":
		if c.Mode != "" || c.Duplicates != "" {
			return op, invalid
		}
		op.columns = []Column{{"change", "text"}}
		for _, i := range op.left.indexes {
			op.columns = append(op.columns, left[i])
		}
		if len(left) != len(right) {
			return op, mismatch
		}
		for l, col := range left {
			if slices.Contains(op.left.indexes, l) {
				continue
			}
			r := lookup(right, col.Name)
			if r < 0 || slices.Contains(op.right.indexes, r) || right[r].Type != col.Type {
				return op, mismatch
			}
			op.before.indexes = append(op.before.indexes, l)
			op.after.indexes = append(op.after.indexes, r)
			op.columns = append(op.columns, Column{"before." + col.Name, col.Type}, Column{"after." + col.Name, col.Type})
		}
	default:
		return op, invalid
	}
	if len(op.columns) > 128 {
		return op, mismatch
	}
	names := map[string]bool{}
	for _, col := range op.columns {
		name := strings.TrimSpace(col.Name)
		if len(col.Name) > 256 || names[name] {
			return op, mismatch
		}
		names[name] = true
	}
	return op, nil
}

func keys(ctx context.Context, c *CSV, op operation, unique bool) ([]string, map[string][]int, error) {
	keys := make([]string, len(c.rows))
	index := make(map[string][]int, len(c.rows))
	for i, row := range c.rows {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		for _, j := range op.indexes {
			if row[j] == nil || *row[j] == "" {
				return nil, nil, &CSVError{"missing_key", 0}
			}
		}
		key := op.key(row, c.Columns)
		if unique && len(index[key]) != 0 {
			return nil, nil, &CSVError{"duplicate_key", 0}
		}
		keys[i] = key
		index[key] = append(index[key], i)
	}
	return keys, index, nil
}

func (op combination) evaluate(ctx context.Context, left, right *CSV) (*CSV, *DiffCounts, error) {
	var leftKeys, rightKeys []string
	var leftIndex, rightIndex map[string][]int
	var err error
	count := left.Count + right.Count
	if op.Op != "union" {
		unique := op.Duplicates != "allow"
		leftKeys, leftIndex, err = keys(ctx, left, op.left, unique)
		if err != nil {
			return nil, nil, err
		}
		rightKeys, rightIndex, err = keys(ctx, right, op.right, unique)
		if err != nil {
			return nil, nil, err
		}
	}
	budget := min(50000, 400000/len(op.columns))
	switch op.Op {
	case "join":
		count = 0
		floor := 0
		if op.Mode == "left" {
			floor = 1
		}
		for i, key := range leftKeys {
			if i%256 == 0 && ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			count += max(floor, len(rightIndex[key]))
			if count > budget {
				return nil, nil, &CSVError{"cardinality_limit", 0}
			}
		}
	case "compare":
		count = left.Count
		for _, key := range rightKeys {
			if len(leftIndex[key]) == 0 {
				count++
			}
		}
	}
	if count > budget {
		return nil, nil, &CSVError{"cardinality_limit", 0}
	}

	result := &CSV{Columns: op.columns, Count: count, rows: make([][]*string, 0, count)}
	schema, err := json.Marshal(snapshot{op.columns, [][]*string{}})
	if err != nil {
		return nil, nil, err
	}
	bytes := len(schema)
	emit := func(row []*string) error {
		if len(result.rows)%256 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		encoded, err := json.Marshal(row)
		if err != nil {
			return err
		}
		bytes += len(encoded)
		if len(result.rows) != 0 {
			bytes++
		}
		if bytes > MaxCSVBytes {
			return ErrCapacity
		}
		result.rows = append(result.rows, row)
		return nil
	}

	switch op.Op {
	case "union":
		for side, table := range []*CSV{left, right} {
			indexes := op.left.indexes
			if side == 1 {
				indexes = op.right.indexes
			}
			for _, row := range table.rows {
				mapped := make([]*string, len(indexes))
				for i, j := range indexes {
					mapped[i] = row[j]
				}
				if err := emit(mapped); err != nil {
					return nil, nil, err
				}
			}
		}
	case "join":
		for i, key := range leftKeys {
			matches := rightIndex[key]
			if len(matches) == 0 && op.Mode == "left" {
				row := make([]*string, len(op.columns))
				copy(row, left.rows[i])
				if err := emit(row); err != nil {
					return nil, nil, err
				}
			}
			for _, j := range matches {
				row := make([]*string, len(op.columns))
				copy(row, left.rows[i])
				copy(row[len(left.Columns):], right.rows[j])
				if err := emit(row); err != nil {
					return nil, nil, err
				}
			}
		}
	case "compare":
		totals := &DiffCounts{}
		compare := func(status string, before, after []*string) error {
			row := make([]*string, 1, len(op.columns))
			row[0] = &status
			for i, l := range op.left.indexes {
				if before == nil {
					row = append(row, after[op.right.indexes[i]])
				} else {
					row = append(row, before[l])
				}
			}
			for i, l := range op.before.indexes {
				var old, next *string
				if before != nil {
					old = before[l]
				}
				if after != nil {
					next = after[op.after.indexes[i]]
				}
				row = append(row, old, next)
			}
			return emit(row)
		}
		for i, key := range leftKeys {
			before := left.rows[i]
			status := "removed"
			var after []*string
			if matches := rightIndex[key]; len(matches) == 0 {
				totals.Removed++
			} else {
				after = right.rows[matches[0]]
				if op.before.key(before, left.Columns) == op.after.key(after, right.Columns) {
					status = "unchanged"
					totals.Unchanged++
				} else {
					status = "changed"
					totals.Changed++
				}
			}
			if err := compare(status, before, after); err != nil {
				return nil, nil, err
			}
		}
		for i, key := range rightKeys {
			if len(leftIndex[key]) != 0 {
				continue
			}
			totals.Added++
			if err := compare("added", nil, right.rows[i]); err != nil {
				return nil, nil, err
			}
		}
		return result, totals, nil
	}
	return result, nil, nil
}
