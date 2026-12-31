// SPDX-License-Identifier: MIT

package datapage

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// TestSort: an order puts the rows of a value first, rises and falls by a column, numbers as numbers, text without regard
// to case, empty cells last either way, and keeps the order of rows that compare the same; one that does not read is
// refused.
func TestSort(t *testing.T) {
	type row struct{ title, status, plus string }
	rows := []row{
		{"beta", "done", "2"}, {"Alpha", "open", "10"}, {"gamma", "open", "9"}, {"delta", "", ""}, {"epsilon", "OPEN", "9"}, {"zeta", "done", ""},
	}
	cell := func(r row, c string) string {
		switch c {
		case "title":
			return r.title
		case "status":
			return r.status
		case "plus":
			return r.plus
		}
		return ""
	}
	order := func(spec string) string {
		t.Helper()
		s, err := ParseSort(spec)
		if err != nil {
			t.Fatalf("%s: %v", spec, err)
		}
		got := slices.Clone(rows)
		SortRows(s, got, cell)
		var titles []string
		for _, r := range got {
			titles = append(titles, r.title)
		}
		return strings.Join(titles, " ")
	}
	for spec, want := range map[string]string{
		"":                          "beta Alpha gamma delta epsilon zeta",
		"title":                     "Alpha beta delta epsilon gamma zeta",
		"-title":                    "zeta gamma epsilon delta beta Alpha",
		"plus":                      "beta gamma epsilon Alpha delta zeta",
		"-plus":                     "Alpha gamma epsilon beta delta zeta",
		`status=open, -plus, title`: "Alpha epsilon gamma beta delta zeta",
		`status="open"`:             "Alpha gamma epsilon beta delta zeta",
		"status, title":             "beta zeta Alpha epsilon gamma delta",
		"unknown":                   "beta Alpha gamma delta epsilon zeta",
	} {
		if got := order(spec); got != want {
			t.Errorf("%q: %s, want %s", spec, got, want)
		}
	}
	for _, spec := range []string{"a, , b", `x="open`, "-", "=x", "a, b, c, d, e, f", "a~b", "two\nlines", strings.Repeat("x", MaxSort+1)} {
		if _, err := ParseSort(spec); !errors.Is(err, ErrSort) {
			t.Errorf("%q: %v", spec, err)
		}
	}
}
