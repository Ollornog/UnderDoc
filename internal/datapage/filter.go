// SPDX-License-Identifier: MIT

package datapage

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// The filter of a data table: one line, | is or, & is and (and binds closer), each condition one of
//
//	Column=value     the cell is the value
//	Column!=value    the cell is not the value
//	Column~value     the cell holds the value
//	!Column          the cell is empty
//	Column           the cell is not empty
//
// Column names may hold spaces and any letters; a value in double quotes may hold | & = ~ and spaces, "" is a quote.
// Comparing ignores case and the spaces around a cell.

// MaxFilter is the longest filter taken.
const MaxFilter = 1000

// ErrFilter is a filter that cannot be read.
var ErrFilter = errors.New("the filter cannot be read: conditions such as Status=open & Owner~ann | !Done, values with | or & in double quotes")

// Op is how a condition compares.
type Op string

// The operators of a condition.
const (
	OpEqual    Op = "="
	OpNotEqual Op = "!="
	OpContains Op = "~"
	OpEmpty    Op = "empty"
	OpFilled   Op = "filled"
)

// Condition is one comparison of a column with a value.
type Condition struct {
	Column string
	Op     Op
	Value  string
}

// Filter is an or of ands: a row passes when all conditions of one group hold. No groups lets every row pass.
type Filter [][]Condition

// ParseFilter reads a filter line.
func ParseFilter(s string) (Filter, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if len(s) > MaxFilter || !utf8.ValidString(s) {
		return nil, ErrFilter
	}
	var out Filter
	for _, group := range splitOutside(s, '|') {
		var and []Condition
		for _, part := range splitOutside(group, '&') {
			c, err := parseCondition(part)
			if err != nil {
				return nil, err
			}
			and = append(and, c)
		}
		out = append(out, and)
	}
	return out, nil
}

// splitOutside splits at sep where it stands outside double quotes.
func splitOutside(s string, sep rune) []string {
	var parts []string
	var b strings.Builder
	quoted := false
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
			b.WriteRune(r)
		case r == sep && !quoted:
			parts = append(parts, b.String())
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	return append(parts, b.String())
}

// parseCondition reads one condition.
func parseCondition(s string) (Condition, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Condition{}, ErrFilter
	}
	at, op := operatorAt(s)
	if at < 0 {
		if column, ok := strings.CutPrefix(s, "!"); ok {
			if column = strings.TrimSpace(column); column == "" || strings.ContainsRune(column, '"') {
				return Condition{}, ErrFilter
			}
			return Condition{Column: column, Op: OpEmpty}, nil
		}
		if strings.ContainsRune(s, '"') {
			return Condition{}, ErrFilter
		}
		return Condition{Column: s, Op: OpFilled}, nil
	}
	column := strings.TrimSpace(s[:at])
	value, err := unquote(strings.TrimSpace(s[at+len(op):]))
	if column == "" || strings.ContainsRune(column, '"') || err != nil {
		return Condition{}, ErrFilter
	}
	return Condition{Column: column, Op: op, Value: value}, nil
}

// operatorAt finds the first operator outside quotes: != before =.
func operatorAt(s string) (int, Op) {
	quoted := false
	for i, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '!' && strings.HasPrefix(s[i:], "!="):
			return i, OpNotEqual
		case r == '=':
			return i, OpEqual
		case r == '~':
			return i, OpContains
		}
	}
	return -1, ""
}

// unquote takes a value out of its double quotes, "" standing for one quote; a value without quotes stays as it is.
func unquote(v string) (string, error) {
	if !strings.HasPrefix(v, `"`) {
		if strings.ContainsRune(v, '"') {
			return "", ErrFilter
		}
		return v, nil
	}
	if len(v) < 2 || !strings.HasSuffix(v, `"`) {
		return "", ErrFilter
	}
	inner := v[1 : len(v)-1]
	if strings.Count(inner, `"`)%2 != 0 || strings.Contains(strings.ReplaceAll(inner, `""`, ""), `"`) {
		return "", ErrFilter
	}
	return strings.ReplaceAll(inner, `""`, `"`), nil
}

// Columns names the columns the filter compares, so a missing one is told.
func (f Filter) Columns() []string {
	var out []string
	for _, and := range f {
		for _, c := range and {
			out = append(out, c.Column)
		}
	}
	return out
}

// Match tells whether a row passes; cell gives the text of a column of the row, ok false for a column the row lacks.
func (f Filter) Match(cell func(column string) string) bool {
	if len(f) == 0 {
		return true
	}
	for _, and := range f {
		all := true
		for _, c := range and {
			if !c.holds(cell(c.Column)) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

func (c Condition) holds(cell string) bool {
	cell = strings.TrimSpace(cell)
	switch c.Op {
	case OpEmpty:
		return cell == ""
	case OpFilled:
		return cell != ""
	case OpEqual:
		return strings.EqualFold(cell, strings.TrimSpace(c.Value))
	case OpNotEqual:
		return !strings.EqualFold(cell, strings.TrimSpace(c.Value))
	case OpContains:
		return strings.Contains(strings.ToLower(cell), strings.ToLower(c.Value))
	}
	return false
}
