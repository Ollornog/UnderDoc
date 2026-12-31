// SPDX-License-Identifier: MIT

package datapage

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The order of the rows of a table (B-19, T-196): one line of terms apart by commas, the first deciding first, each one of
//
//	Column           rising by the cell
//	-Column          falling by the cell
//	Column=value     the rows whose cell is the value first
//
// Cells that both read as numbers compare as numbers, others as text without regard to case; an empty cell comes last
// either way. Rows that compare the same keep their order.

// MaxSort is the longest order taken, and MaxSortTerms the most terms in it.
const (
	MaxSort      = 300
	MaxSortTerms = 5
)

// ErrSort is an order that cannot be read.
var ErrSort = errors.New("the order cannot be read: columns apart by commas, such as status=open, -plus, title; at most 5")

// SortTerm is one term of an order.
type SortTerm struct {
	Column string
	// Desc is a falling term.
	Desc bool
	// First is the value whose rows come first, where HasFirst.
	First    string
	HasFirst bool
}

// Sort is an order of rows; none keeps the order they come in.
type Sort []SortTerm

// ParseSort reads an order.
func ParseSort(s string) (Sort, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if len(s) > MaxSort || !utf8.ValidString(s) || strings.ContainsAny(s, "\r\n") {
		return nil, ErrSort
	}
	var out Sort
	for _, part := range splitOutside(s, ',') {
		part = strings.TrimSpace(part)
		var term SortTerm
		if column, value, ok := strings.Cut(part, "="); ok {
			v, err := unquote(strings.TrimSpace(value))
			if err != nil {
				return nil, ErrSort
			}
			term = SortTerm{Column: strings.TrimSpace(column), First: v, HasFirst: true}
		} else if column, ok := strings.CutPrefix(part, "-"); ok {
			term = SortTerm{Column: strings.TrimSpace(column), Desc: true}
		} else {
			term = SortTerm{Column: part}
		}
		if term.Column == "" || strings.ContainsAny(term.Column, `"=~|&`) {
			return nil, ErrSort
		}
		out = append(out, term)
	}
	if len(out) > MaxSortTerms {
		return nil, ErrSort
	}
	return out, nil
}

// Columns names the columns the order compares, so a missing one is told.
func (s Sort) Columns() []string {
	out := make([]string, 0, len(s))
	for _, t := range s {
		out = append(out, t.Column)
	}
	return out
}

// Compare compares two rows by the order, each given by the text of its cell in a column.
func (s Sort) Compare(a, b func(column string) string) int {
	for _, t := range s {
		x, y := strings.TrimSpace(a(t.Column)), strings.TrimSpace(b(t.Column))
		if t.HasFirst {
			want := strings.TrimSpace(t.First)
			if c := boolFirst(strings.EqualFold(x, want), strings.EqualFold(y, want)); c != 0 {
				return c
			}
			continue
		}
		// Empty cells last, whichever way.
		if c := boolFirst(x != "", y != ""); c != 0 {
			return c
		}
		c := compareCells(x, y)
		if t.Desc {
			c = -c
		}
		if c != 0 {
			return c
		}
	}
	return 0
}

// SortRows orders rows in place by the order, stable; cell gives the text of a column of a row.
func SortRows[T any](s Sort, rows []T, cell func(row T, column string) string) {
	if len(s) == 0 {
		return
	}
	slices.SortStableFunc(rows, func(a, b T) int {
		return s.Compare(func(c string) string { return cell(a, c) }, func(c string) string { return cell(b, c) })
	})
}

// boolFirst puts what holds before what does not.
func boolFirst(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return -1
	}
	return 1
}

// compareCells compares two cells that are not empty: as numbers where both are, else as text without regard to case.
func compareCells(x, y string) int {
	if a, err := strconv.ParseFloat(x, 64); err == nil {
		if b, err := strconv.ParseFloat(y, 64); err == nil {
			switch {
			case a < b:
				return -1
			case a > b:
				return 1
			}
			return 0
		}
	}
	return strings.Compare(strings.ToLower(x), strings.ToLower(y))
}
