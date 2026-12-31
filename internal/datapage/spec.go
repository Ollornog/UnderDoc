// SPDX-License-Identifier: MIT

// Package datapage reads the data tables of a page (T-30, ADR-27): a block that is a fenced code block of the language
// data names one or several sources (CSV files and other spreadsheets of the files), a filter and the columns, and the
// table is computed when the page shows, never stored. The block keeps what it was written with, word for word, so an
// import and an export of a wiki give back what they read (T-28).
package datapage

import (
	"errors"
	"strings"
)

// Language is the info string of the fenced code block that makes a block a data table.
const Language = "data"

// MaxSources is the most sources one table joins.
const MaxSources = 9

// Keys of a data block.
const (
	KeySource  = "source"
	KeyTitle   = "title"
	KeyFilter  = "filter"
	KeyColumns = "columns"
	KeySources = "sources"
	// KeyKey names the column whose cells are the keys of the records of an outside system that a column
	// <system>:<field> reads (T-31); without it, the first column of the file.
	KeyKey = "key"
	// KeySort orders the rows that pass the filter, before the limit (ParseSort, T-196).
	KeySort = "sort"
)

// Field is one key of a data block with its value as written.
type Field struct {
	Key, Value string
}

// Source is one source of a table: a file and what of it the table takes. Fields keeps every key in its order, also
// keys this version does not know, so nothing is lost when a block is written back.
type Source struct {
	Fields []Field
}

// Get returns the value of a key as written, "" when it is not there.
func (s Source) Get(key string) string {
	for _, f := range s.Fields {
		if f.Key == key {
			return f.Value
		}
	}
	return ""
}

// Spec is a data block: the fields of the table, and either its one source among them (source, filter, columns) or the
// sources it joins under columns of its own.
type Spec struct {
	Source
	Sources []Source
}

// ErrSpec is a data block that cannot be read.
var ErrSpec = errors.New(`a data table names its file: source: underdoc:<file>, with title, filter and columns; to join files, columns and a list of sources`)

// IsBlock tells whether the Markdown of a block is a data table: one fenced code block of the language data.
func IsBlock(body string) bool {
	_, ok := inner(body)
	return ok
}

// inner returns what stands between the fences of a data block.
func inner(body string) (string, bool) {
	body = strings.Trim(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	first, rest, ok := strings.Cut(body, "\n")
	if !ok {
		return "", false
	}
	fence := strings.TrimRight(first, " \t")
	if !strings.HasPrefix(fence, "```") || strings.TrimSpace(strings.TrimLeft(fence, "`")) != Language || strings.Count(fence, "`") != 3 {
		return "", false
	}
	end := strings.LastIndex(rest, "\n```")
	switch {
	case strings.TrimRight(rest, " \t") == "```":
		return "", true
	case end < 0 || strings.TrimRight(rest[end+1:], " \t") != "```":
		return "", false
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			return "", false
		}
	}
	return rest[:end], true
}

// Parse reads a data block. Every value stays as written, without its spaces around.
func Parse(body string) (Spec, error) {
	text, ok := inner(body)
	if !ok {
		return Spec{}, ErrSpec
	}
	var spec Spec
	var current *Source
	inSources := false
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		indented := line[0] == ' ' || line[0] == '\t'
		trimmed := strings.TrimSpace(line)
		switch {
		case !indented:
			key, value, ok := field(trimmed)
			if !ok {
				return Spec{}, ErrSpec
			}
			if key == KeySources {
				if value != "" || spec.Sources != nil {
					return Spec{}, ErrSpec
				}
				inSources, current, spec.Sources = true, nil, []Source{}
				continue
			}
			inSources = false
			spec.Fields = append(spec.Fields, Field{key, value})
		case inSources && strings.HasPrefix(trimmed, "- "):
			if len(spec.Sources) == MaxSources {
				return Spec{}, ErrSpec
			}
			spec.Sources = append(spec.Sources, Source{})
			current = &spec.Sources[len(spec.Sources)-1]
			key, value, ok := field(strings.TrimSpace(trimmed[2:]))
			if !ok {
				return Spec{}, ErrSpec
			}
			current.Fields = append(current.Fields, Field{key, value})
		case inSources && current != nil:
			key, value, ok := field(trimmed)
			if !ok {
				return Spec{}, ErrSpec
			}
			current.Fields = append(current.Fields, Field{key, value})
		default:
			return Spec{}, ErrSpec
		}
	}
	if inSources && len(spec.Sources) == 0 {
		return Spec{}, ErrSpec
	}
	if spec.Sources == nil && spec.Get(KeySource) == "" {
		return Spec{}, ErrSpec
	}
	for _, s := range spec.Sources {
		if s.Get(KeySource) == "" {
			return Spec{}, ErrSpec
		}
	}
	return spec, nil
}

// field reads "key: value"; a key is a word of letters, digits, _ and -.
func field(line string) (string, string, bool) {
	key, value, ok := strings.Cut(line, ":")
	if !ok || key == "" {
		return "", "", false
	}
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return "", "", false
		}
	}
	return key, strings.TrimSpace(value), true
}

// Markdown writes the block back, every key in its order and its value as it was read.
func (s Spec) Markdown() string {
	var b strings.Builder
	b.WriteString("```" + Language + "\n")
	for _, f := range s.Fields {
		writeField(&b, "", f)
	}
	if s.Sources != nil {
		b.WriteString(KeySources + ":\n")
		for _, src := range s.Sources {
			for i, f := range src.Fields {
				prefix := "    "
				if i == 0 {
					prefix = "  - "
				}
				writeField(&b, prefix, f)
			}
		}
	}
	b.WriteString("```")
	return b.String()
}

func writeField(b *strings.Builder, prefix string, f Field) {
	b.WriteString(prefix + f.Key + ":")
	if f.Value != "" {
		b.WriteString(" " + f.Value)
	}
	b.WriteString("\n")
}

// Column is one column a source gives to its table: a column of the file, a fixed text, or a field of an outside
// system (<source>:<field>, T-31).
type Column struct {
	// Name is the column of the file, or the field of an outside system.
	Name string
	// Fixed is a text in double quotes, the same in every row.
	Fixed    string
	IsFixed  bool
	External string
}

// Columns reads a list of columns: apart by commas outside double quotes; "text" is a fixed text, "" a quote in it;
// source:field names a field of an outside system.
func Columns(s string) []Column {
	var out []Column
	for _, part := range splitOutside(s, ',') {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.HasPrefix(part, `"`) {
			if v, err := unquote(part); err == nil {
				out = append(out, Column{Fixed: v, IsFixed: true})
				continue
			}
		}
		if src, f, ok := strings.Cut(part, ":"); ok && src != "" && f != "" && !strings.ContainsAny(src, " \t") {
			out = append(out, Column{Name: f, External: src})
			continue
		}
		out = append(out, Column{Name: part})
	}
	return out
}
