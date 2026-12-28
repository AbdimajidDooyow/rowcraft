package studio

import (
	"cmp"
	"math/big"
	"slices"
	"strings"
)

type Query struct {
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
	Sort   *int   `json:"sort"`
	Desc   bool   `json:"desc"`
	Search string `json:"search"`
}

type Record struct {
	Number int       `json:"number"`
	Values []*string `json:"values"`
}
type Page struct {
	Columns []Column `json:"columns"`
	Rows    []Record `json:"rows"`
	Total   int      `json:"total"`
}

func (c *CSV) Page(q Query) (Page, error) {
	if q.Offset < 0 || q.Limit < 1 || q.Limit > 50 || len(q.Search) > 512 || q.Sort != nil && (*q.Sort < 0 || *q.Sort >= len(c.Columns)) {
		return Page{}, &CSVError{"invalid_query", 0}
	}
	search := strings.ToLower(q.Search)
	rows := make([]Record, 0, len(c.rows))
	for i, row := range c.rows {
		if search != "" && !slices.ContainsFunc(row, func(v *string) bool { return v != nil && strings.Contains(strings.ToLower(*v), search) }) {
			continue
		}
		rows = append(rows, Record{i + 1, row})
	}
	if q.Sort != nil {
		col := *q.Sort
		kind := c.Columns[col].Type
		// Precompute exact values once. Never round string identifiers through floats.
		var numbers []*big.Rat
		if kind == "integer" || kind == "decimal" {
			numbers = make([]*big.Rat, len(c.rows)+1)
			for _, r := range rows {
				if v := r.Values[col]; v != nil && *v != "" {
					numbers[r.Number], _ = new(big.Rat).SetString(*v)
				}
			}
		}
		slices.SortStableFunc(rows, func(a, b Record) int {
			x, y := a.Values[col], b.Values[col]
			if x == nil && y == nil {
				return 0
			}
			if x == nil {
				return 1
			}
			if y == nil {
				return -1
			}
			d := cmp.Compare(*x, *y)
			if numbers != nil && numbers[a.Number] != nil && numbers[b.Number] != nil {
				d = numbers[a.Number].Cmp(numbers[b.Number])
			}
			if q.Desc {
				return -d
			}
			return d
		})
	}
	start := min(q.Offset, len(rows))
	return Page{c.Columns, rows[start:min(start+q.Limit, len(rows))], len(rows)}, nil
}
