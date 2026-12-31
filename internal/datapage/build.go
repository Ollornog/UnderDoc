// SPDX-License-Identifier: MIT

package datapage

import (
	"fmt"
	"slices"
	"strings"
)

// Rows is what a source gives: its head (the first row) and the rows below it, as text.
type Rows struct {
	// Name is how the source is named to the reader, such as the title of the file.
	Name string
	Head []string
	Rows [][]string
	// Refs is the address of what each row stands for, such as a page of a query of pages (T-196), "" or nil for none;
	// Link names the column whose cells link to it. Notes are what the reader should know of the source as a whole.
	Refs  []string
	Link  string
	Notes []string
	// Open tells that any column the block names is there, empty where a row holds nothing: a query of pages has a
	// column for every reference field (T-195), also one no page the reader reads holds yet.
	Open bool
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
	// Refs is the address each row that shows stands for, "" for none, and Link the column of the head that links to
	// it, -1 for none (T-196).
	Refs []string
	Link int
}

// Build computes the table of a spec, at most limit rows (all with limit 0), without outside systems.
func Build(spec Spec, read Reader, limit int) Table { return BuildWith(spec, read, nil, limit) }

// Say puts a sentence of a table into the language of its reader: an English format and its arguments.
type Say func(format string, args ...any) string

// English says a sentence as it is written here.
func English(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}

// BuildWith computes the table of a spec with the fields of outside systems from fields (nil: none are connected). It
// asks for the fields of the rows that show only.
func BuildWith(spec Spec, read Reader, fields Fields, limit int) Table {
	return BuildIn(spec, read, fields, limit, English)
}

// BuildIn is BuildWith with its notes as say puts them. What read and fields answer is in their language already.
func BuildIn(spec Spec, read Reader, fields Fields, limit int, say Say) Table {
	t := Table{Title: spec.Get(KeyTitle), Link: -1}
	if spec.Sources == nil {
		p := one(spec.Source, nil, read, fields, limit, say)
		t.Head, t.Notes, t.Link = p.head, p.notes, p.link
		t.add(p, limit)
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
		t.Notes = append(t.Notes, say("A table that joins sources names its columns."))
		return t
	}
	for _, src := range spec.Sources {
		want := 0 // all
		if limit > 0 {
			if want = limit - len(t.Rows); want <= 0 {
				want = -1 // none of its rows shows
			}
		}
		p := one(src, t.Head, read, fields, want, say)
		t.Notes = append(t.Notes, p.notes...)
		if t.Link < 0 {
			t.Link = p.link
		}
		t.add(p, limit)
	}
	return t
}

func (t *Table) add(p part, limit int) {
	for i, r := range p.rows {
		t.Total++
		if limit == 0 || len(t.Rows) < limit {
			t.Rows = append(t.Rows, r)
			ref := ""
			if i < len(p.refs) {
				ref = p.refs[i]
			}
			t.Refs = append(t.Refs, ref)
		}
	}
}

// part is what one source gives a table: its head, its rows that pass the filter in its order, the address each row
// stands for, the column that links to it (-1 for none), and its notes.
type part struct {
	head  []string
	rows  [][]string
	refs  []string
	link  int
	notes []string
}

// one reads a source and gives its rows that pass its filter, in its columns; with joined, the columns of the source
// stand for those of the joined table in their order. The fields of outside systems are asked for the first want rows
// (all with want 0, none with want < 0), the ones that show.
func one(src Source, joined []string, read Reader, fields Fields, want int, say Say) part {
	data, err := read(src.Get(KeySource))
	if err != nil {
		return part{link: -1, notes: []string{err.Error()}}
	}
	p := part{link: -1}
	p.head, p.rows, p.refs, p.link, p.notes = rowsOf(src, data, joined, fields, want, say)
	p.notes = append(slices.Clone(data.Notes), p.notes...)
	return p
}

// rowsOf takes the rows of a source that pass its filter, in its order and its columns.
func rowsOf(src Source, data Rows, joined []string, fields Fields, want int, say Say) ([]string, [][]string, []string, int, []string) {
	none := func(notes []string) ([]string, [][]string, []string, int, []string) { return nil, nil, nil, -1, notes }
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
		return none([]string{data.Name + ": " + say(err.Error())})
	}
	order, err := ParseSort(src.Get(KeySort))
	if err != nil {
		return none([]string{data.Name + ": " + say(err.Error())})
	}
	if data.Open {
		// A column the block names that the source does not have is empty in every row (T-195).
		named := append(slices.Clone(order.Columns()), filter.Columns()...)
		for _, c := range Columns(src.Get(KeyColumns)) {
			if !c.IsFixed && c.External == "" {
				named = append(named, c.Name)
			}
		}
		for _, c := range named {
			if _, ok := index[columnKey(c)]; !ok && columnKey(c) != "" {
				index[columnKey(c)] = len(data.Head) + len(index)
			}
		}
	}
	for _, c := range order.Columns() {
		if _, ok := index[columnKey(c)]; !ok {
			notes = append(notes, say("%s has no column %q, which the order names.", data.Name, c))
		}
	}
	for _, c := range filter.Columns() {
		if _, ok := index[columnKey(c)]; !ok {
			notes = append(notes, say("%s has no column %q, which the filter names.", data.Name, c))
		}
	}
	columns := Columns(src.Get(KeyColumns))
	if len(columns) == 0 {
		if joined != nil {
			return none(append(notes, say("%s names no columns for the joined table.", data.Name)))
		}
		for _, h := range data.Head {
			columns = append(columns, Column{Name: h})
		}
	}
	if joined != nil && len(columns) != len(joined) {
		return none(append(notes, say("%s gives %d columns, the joined table has %d.", data.Name, len(columns), len(joined))))
	}
	var head []string
	for _, c := range columns {
		switch {
		case c.IsFixed:
			head = append(head, c.Fixed)
		case c.External != "":
			head = append(head, c.Name)
			if fields == nil {
				notes = append(notes, say("%s:%s comes from an outside system, which is not connected yet.", c.External, c.Name))
			}
		default:
			head = append(head, c.Name)
			if _, ok := index[columnKey(c.Name)]; !ok {
				notes = append(notes, say("%s has no column %q.", data.Name, c.Name))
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
	// The rows that pass, in the order of the block, before the limit; each keeps the address it stands for.
	var passed []int
	for i, row := range data.Rows {
		if filter.Match(func(c string) string { return cell(row, c) }) {
			passed = append(passed, i)
		}
	}
	SortRows(order, passed, func(i int, c string) string { return cell(data.Rows[i], c) })
	link := -1
	if data.Link != "" {
		for i, c := range columns {
			if !c.IsFixed && c.External == "" && columnKey(c.Name) == columnKey(data.Link) {
				link = i
				break
			}
		}
	}
	var out [][]string
	var keys, refs []string
	for _, at := range passed {
		row := data.Rows[at]
		if at < len(data.Refs) {
			refs = append(refs, data.Refs[at])
		} else {
			refs = append(refs, "")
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
		notes = append(notes, external(columns, out, keys, data.Name, key, index, fields, want, say)...)
	}
	return head, out, refs, link, notes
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
func external(columns []Column, out [][]string, keys []string, name, key string, index map[string]int, fields Fields, want int, say Say) []string {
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
				return []string{say("%s has no column %q for the keys of the outside system.", name, key)}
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
