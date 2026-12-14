// SPDX-License-Identifier: MIT

package datapage

import (
	"fmt"
	"strings"
)

// Rows is what a source gives: its head (the first row) and the rows below it, as text.
type Rows struct {
	// Name is how the source is named to the reader, such as the title of the file.
	Name string
	Head []string
	Rows [][]string
}

// Reader reads a source of a table for the reader of the page: the rows of the file a source names. An error is a
// sentence the reader may see: it never tells whether a file exists that the reader may not read.
type Reader func(source string) (Rows, error)

// Table is a data table as it shows: its title, its head, the first rows that pass the filter, how many pass in all,
// and what the reader should know (a column that is not there, a source that cannot be read).
type Table struct {
	Title string
	Head  []string
	Rows  [][]string
	Total int
	Notes []string
}

// Build computes the table of a spec, at most limit rows (all with limit 0).
func Build(spec Spec, read Reader, limit int) Table {
	t := Table{Title: spec.Get(KeyTitle)}
	if spec.Sources == nil {
		head, rows, notes := one(spec.Source, nil, read)
		t.Head, t.Notes = head, notes
		t.add(rows, limit)
		return t
	}
	for _, c := range Columns(spec.Get(KeyColumns)) {
		name := c.Name
		if c.IsFixed {
			name = c.Fixed
		}
		t.Head = append(t.Head, name)
	}
	if len(t.Head) == 0 {
		t.Notes = append(t.Notes, "A table that joins sources names its columns.")
		return t
	}
	for _, src := range spec.Sources {
		_, rows, notes := one(src, t.Head, read)
		t.Notes = append(t.Notes, notes...)
		t.add(rows, limit)
	}
	return t
}

func (t *Table) add(rows [][]string, limit int) {
	for _, r := range rows {
		t.Total++
		if limit == 0 || len(t.Rows) < limit {
			t.Rows = append(t.Rows, r)
		}
	}
}

// one reads a source and gives its rows that pass its filter, in its columns; with joined, the columns of the source
// stand for those of the joined table in their order.
func one(src Source, joined []string, read Reader) ([]string, [][]string, []string) {
	data, err := read(src.Get(KeySource))
	if err != nil {
		return nil, nil, []string{err.Error()}
	}
	index := map[string]int{}
	for i, h := range data.Head {
		if key := strings.ToLower(strings.TrimSpace(h)); key != "" {
			if _, seen := index[key]; !seen {
				index[key] = i
			}
		}
	}
	var notes []string
	filter, err := ParseFilter(src.Get(KeyFilter))
	if err != nil {
		return nil, nil, []string{fmt.Sprintf("%s: %v", data.Name, err)}
	}
	for _, c := range filter.Columns() {
		if _, ok := index[strings.ToLower(c)]; !ok {
			notes = append(notes, fmt.Sprintf("%s has no column %q, which the filter names.", data.Name, c))
		}
	}
	columns := Columns(src.Get(KeyColumns))
	if len(columns) == 0 {
		if joined != nil {
			return nil, nil, append(notes, fmt.Sprintf("%s names no columns for the joined table.", data.Name))
		}
		for _, h := range data.Head {
			columns = append(columns, Column{Name: h})
		}
	}
	if joined != nil && len(columns) != len(joined) {
		return nil, nil, append(notes, fmt.Sprintf("%s gives %d columns, the joined table has %d.", data.Name, len(columns), len(joined)))
	}
	var head []string
	for _, c := range columns {
		switch {
		case c.IsFixed:
			head = append(head, c.Fixed)
		case c.External != "":
			head = append(head, c.Name)
			notes = append(notes, fmt.Sprintf("%s:%s comes from an outside system, which is not connected yet.", c.External, c.Name))
		default:
			head = append(head, c.Name)
			if _, ok := index[strings.ToLower(strings.TrimSpace(c.Name))]; !ok {
				notes = append(notes, fmt.Sprintf("%s has no column %q.", data.Name, c.Name))
			}
		}
	}
	cell := func(row []string, name string) string {
		if i, ok := index[strings.ToLower(strings.TrimSpace(name))]; ok && i < len(row) {
			return row[i]
		}
		return ""
	}
	var out [][]string
	for _, row := range data.Rows {
		if !filter.Match(func(c string) string { return cell(row, c) }) {
			continue
		}
		line := make([]string, len(columns))
		for i, c := range columns {
			switch {
			case c.IsFixed:
				line[i] = c.Fixed
			case c.External == "":
				line[i] = cell(row, c.Name)
			}
		}
		out = append(out, line)
	}
	return head, out, notes
}
