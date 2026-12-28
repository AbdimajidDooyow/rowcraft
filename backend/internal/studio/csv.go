package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxCSVBytes = 4 << 20

type CSVError struct {
	Code string
	Line int
}

func (e *CSVError) Error() string { return e.Code }

type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type CSVOptions struct {
	Dialect     string `json:"dialect"`
	LiteralNull bool   `json:"literalNull"`
	Text        []int  `json:"text"`
}

type CSV struct {
	Dialect  string      `json:"dialect"`
	Columns  []Column    `json:"columns"`
	Checksum string      `json:"checksum"`
	Count    int         `json:"count"`
	Sample   [][]*string `json:"sample"`
	rows     [][]*string
}

func checksum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

var number = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

func infer(v string) string {
	if v == "true" || v == "false" {
		return "boolean"
	}
	if len(v) <= 64 && number.MatchString(v) {
		if strings.Contains(v, ".") {
			return "decimal"
		}
		return "integer"
	}
	if len(v) == 10 && v[4] == '-' {
		if _, err := time.Parse("2006-01-02", v); err == nil {
			return "date"
		}
	}
	return "text"
}

func widen(kind, value string) string {
	if kind == "text" || value == "" {
		return kind
	}
	t := infer(value)
	if kind == "" || kind == t {
		return t
	}
	if kind == "integer" && t == "decimal" || kind == "decimal" && t == "integer" {
		return "decimal"
	}
	return "text"
}

var delimiters = map[string]rune{"comma": ',', "semicolon": ';', "tab": '\t'}

// Bound the number of field offsets encoding/csv can allocate for any record.
// A doubled quote toggles twice. The CSV reader performs strict syntax checks.
func checkWidth(data []byte, delimiter byte) error {
	quoted := false
	width, line := 1, 1
	for _, b := range data {
		switch b {
		case '"':
			quoted = !quoted
		case '\n':
			line++
			if !quoted {
				width = 1
			}
		case delimiter:
			if !quoted {
				width++
				if width > 128 {
					return &CSVError{"too_many_columns", line}
				}
			}
		}
	}
	return nil
}

func detect(data []byte) string {
	best, width := "comma", 0
	for _, name := range []string{"comma", "semicolon", "tab"} {
		// Only the first physical line is needed to sniff a conventional header.
		first, _, _ := bytes.Cut(data, []byte{'\n'})
		if len(first) > 16384 {
			first = first[:16384]
		}
		r := csv.NewReader(bytes.NewReader(first))
		r.Comma = delimiters[name]
		if fields, err := r.Read(); err == nil && len(fields) > width {
			best, width = name, len(fields)
		}
	}
	return best
}

func Inspect(ctx context.Context, data []byte, opt CSVOptions) (*CSV, error) {
	if len(data) > MaxCSVBytes {
		return nil, &CSVError{"too_large", 0}
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, &CSVError{"invalid_encoding", 0}
	}
	result := &CSV{Checksum: checksum(data), Dialect: opt.Dialect}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if result.Dialect == "" || result.Dialect == "auto" {
		result.Dialect = detect(data)
	}
	delim, ok := delimiters[result.Dialect]
	if !ok {
		return nil, &CSVError{"invalid_dialect", 0}
	}
	if err := checkWidth(data, byte(delim)); err != nil {
		return nil, err
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = delim
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fields, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				code := "invalid_quotes"
				if errors.Is(err, csv.ErrFieldCount) {
					code = "wrong_width"
				}
				return nil, &CSVError{code, pe.Line}
			}
			return nil, err
		}
		line, _ := r.FieldPos(0)
		if result.Columns == nil {
			seen := map[string]bool{}
			for _, field := range fields {
				name := strings.TrimSpace(field)
				if name == "" || seen[name] || len(field) > 256 || strings.IndexFunc(field, unicode.IsControl) >= 0 {
					return nil, &CSVError{"invalid_header", line}
				}
				seen[name] = true
				result.Columns = append(result.Columns, Column{Name: field})
			}
			for _, i := range opt.Text {
				if i < 0 || i >= len(fields) {
					return nil, &CSVError{"invalid_column", 0}
				}
				result.Columns[i].Type = "text"
			}
			continue
		}
		if len(result.rows) >= 50000 || (len(result.rows)+1)*len(fields) > 400000 {
			return nil, &CSVError{"too_many_rows", line}
		}
		row := make([]*string, len(fields))
		for i, v := range fields {
			if len(v) > 16384 {
				return nil, &CSVError{"field_too_long", line}
			}
			if !opt.LiteralNull && v == `\N` {
				continue
			}
			row[i] = &fields[i]
			col := &result.Columns[i]
			col.Type = widen(col.Type, v)
		}
		result.rows = append(result.rows, row)
	}
	result.Count = len(result.rows)
	if result.Count == 0 {
		return nil, &CSVError{"no_records", 0}
	}
	for i := range result.Columns {
		if result.Columns[i].Type == "" {
			result.Columns[i].Type = "text"
		}
	}
	result.Sample = result.rows[:min(5, result.Count)]
	return result, nil
}
