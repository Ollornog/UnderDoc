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

// Fields gives the values of one field of records of an outside system (T-31): one per key in their order, "" where
// the reader may not see the record. An error is a sentence the reader may see, the same for a system that is not there
// and one the reader may not use.
type Fields func(system, field string, keys []string) ([]string, error)

// Table is a data table as it shows: its title, its head, the first rows that pass the filter, how many pass in all,
// and what the reader should know (a column that is not there, a source that cannot be read).
type Table struct {
	Title string
	Head  []string
	Rows  [][]string
	Total int
	Notes []string
}

// Build computes the table of a spec, at most limit rows (all with limit 0), without outside systems.
func Build(spec Spec, read Reader, limit int) Table { return BuildWith(spec, read, nil, limit) }

// BuildWith computes the table of a spec with the fields of outside systems from fields (nil: none are connected). It
// asks for the fields of the rows that show only.
func BuildWith(spec Spec, read Reader, fields Fields, limit int) Table {
	t := Table{Title: spec.Get(KeyTitle)}
	if spec.Sources == nil {
		head, rows, notes := one(spec.Source, nil, read, fields, limit)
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
		want := 0 // all
		if limit > 0 {
			if want = limit - len(t.Rows); want <= 0 {
				want = -1 // none of its rows shows
			}
		}
		_, rows, notes := one(src, t.Head, read, fields, want)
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
// stand for those of the joined table in their order. The fields of outside systems are asked for the first want rows
// (all with want 0, none with want < 0), the ones that show.
func one(src Source, joined []string, read Reader, fields Fields, want int) ([]string, [][]string, []string) {
	data, err := read(src.Get(KeySource))
	if err != nil {
		return nil, nil, []string{err.Error()}
	}
	index := map[string]int{}
	for i, h := range data.Head {
		if key := columnKey(h); key != "" {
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
		if _, ok := index[columnKey(c)]; !ok {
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
			if fields == nil {
				notes = append(notes, fmt.Sprintf("%s:%s comes from an outside system, which is not connected yet.", c.External, c.Name))
			}
		default:
			head = append(head, c.Name)
			if _, ok := index[columnKey(c.Name)]; !ok {
				notes = append(notes, fmt.Sprintf("%s has no column %q.", data.Name, c.Name))
			}
		}
	}
	cell := func(row []string, name string) string {
		if i, ok := index[columnKey(name)]; ok && i < len(row) {
			return row[i]
		}
		return ""
	}
	key := strings.TrimSpace(src.Get(KeyKey))
	if key == "" && len(data.Head) > 0 {
		key = data.Head[0]
	}
	var out [][]string
	var keys []string
	for _, row := range data.Rows {
		if !filter.Match(func(c string) string { return cell(row, c) }) {
			continue
		}
		keys = append(keys, cell(row, key))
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
	if fields != nil && len(out) > 0 {
		notes = append(notes, external(columns, out, keys, data.Name, key, index, fields, want)...)
	}
	return head, out, notes
}

// columnKey is how a name of a column is compared, as a team wiki compares it: in lower case, with only the letters a
// to z and the digits, so `Raum-Nr.` finds `raum nr`. A name with none of them is compared in lower case as it is.
func columnKey(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	key := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, lower)
	if key == "" {
		return lower
	}
	return key
}

// external fills the columns of outside systems of the first want rows (all with 0, none below), asking each system once per
// column with the keys of those rows.
func external(columns []Column, out [][]string, keys []string, name, key string, index map[string]int, fields Fields, want int) []string {
	var notes []string
	n := len(out)
	switch {
	case want < 0:
		return nil
	case want > 0:
		n = min(n, want)
	}
	asked := false
	for i, c := range columns {
		if c.External == "" || c.IsFixed {
			continue
		}
		if !asked {
			asked = true
			if _, ok := index[columnKey(key)]; !ok {
				return []string{fmt.Sprintf("%s has no column %q for the keys of the outside system.", name, key)}
			}
		}
		values, err := fields(c.External, c.Name, keys[:n])
		if err != nil {
			notes = append(notes, err.Error())
			continue
		}
		for j := range n {
			if j < len(values) {
				out[j][i] = values[j]
			}
		}
	}
	return notes
}
