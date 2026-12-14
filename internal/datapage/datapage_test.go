// SPDX-License-Identifier: MIT

package datapage

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestParseAndWriteBack: a data block is read with every value as written, unknown keys and a source not resolved yet
// kept, and written back so that reading it again gives the same (the round trip of T-28).
func TestParseAndWriteBack(t *testing.T) {
	for name, body := range map[string]string{
		"one":    "```data\nsource: underdoc:7k2m9q4x1c\ntitle: Switches\nfilter: Typ=Switch & Ort~\"Haus | A\"\ncolumns: Name,  IP , \"fest\"\nlater_key: kept as it is\n```",
		"joined": "```data\ntitle: Alle Geräte\ncolumns: Name, Adresse, Quelle\nsources:\n  - source: file:geräte.csv\n    filter: !Ausgemustert\n    columns: Hostname, IP, \"Büro\"\n  - source: underdoc:7k2m9q4x1d\n    columns: name, ip, inventar:standort\n    extra: 1\n```",
	} {
		spec, err := Parse(body)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := Parse(spec.Markdown())
		if err != nil || !reflect.DeepEqual(spec, again) {
			t.Errorf("%s: the round trip changed it:\n%+v\n%+v\n%s", name, spec, again, spec.Markdown())
		}
	}
	spec, _ := Parse("```data\nsource: underdoc:7k2m9q4x1c\nfilter: Typ=Switch & Ort~\"Haus | A\"\ncolumns: Name,  IP , \"fest\"\nlater_key: kept as it is\n```")
	if spec.Get(KeyFilter) != `Typ=Switch & Ort~"Haus | A"` || spec.Get(KeyColumns) != `Name,  IP , "fest"` || spec.Get("later_key") != "kept as it is" {
		t.Errorf("the values as written: %+v", spec)
	}
	joined, _ := Parse("```data\ncolumns: A\nsources:\n  - source: file:geräte.csv\n```")
	if len(joined.Sources) != 1 || joined.Sources[0].Get(KeySource) != "file:geräte.csv" {
		t.Errorf("a source by its name: %+v", joined)
	}
	for name, body := range map[string]string{
		"no fence":         "source: underdoc:7k2m9q4x1c",
		"another language": "```yaml\nsource: x\n```",
		"no source":        "```data\ntitle: Nothing\n```",
		"a source without": "```data\ncolumns: A\nsources:\n  - title: x\n```",
		"empty sources":    "```data\ncolumns: A\nsources:\n```",
		"not a field":      "```data\nsource: x\njust words\n```",
		"two blocks":       "```data\nsource: x\n```\n\n```data\nsource: y\n```",
		"ten sources":      "```data\ncolumns: A\nsources:\n" + strings.Repeat("  - source: x\n", 10) + "```",
	} {
		if _, err := Parse(body); !errors.Is(err, ErrSpec) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if !IsBlock("```data\nsource: x\n```") || IsBlock("Text.\n```data\nsource: x\n```") || IsBlock("````data\nsource: x\n````") || IsBlock("```data\nsource: x\n```\n\n```data\nsource: y\n```") {
		t.Error("IsBlock")
	}
}

// TestFilter: | is or, & is and and binds closer; = != ~, !Column empty, Column not empty; a value with | or & in quotes,
// column names with umlauts and spaces; case and spaces around a cell do not count.
func TestFilter(t *testing.T) {
	row := map[string]string{"Typ": " switch ", "Standort Name": "Haus A & B", "Kürzel": "", "Notiz": `sagt "hallo"`}
	cell := func(c string) string { return row[c] }
	for filter, want := range map[string]bool{
		"":                                  true,
		"Typ=Switch":                        true,
		"Typ!=Switch":                       false,
		"Typ=Router | Typ=Switch":           true,
		"Typ=Router & Typ=Switch":           false,
		"Typ=Router | Typ=Switch & !Kürzel": true,
		"Typ=Switch & Kürzel":               false,
		`Standort Name="Haus A & B"`:        true,
		`Standort Name~"A & B" | Typ=x`:     true,
		`Standort Name~"A | B"`:             false,
		`Notiz="sagt ""hallo"""`:            true,
		"Standort Name~haus":                true,
		"Fehlt":                             false,
		"!Fehlt":                            true,
	} {
		f, err := ParseFilter(filter)
		if err != nil {
			t.Errorf("%q: %v", filter, err)
			continue
		}
		if got := f.Match(cell); got != want {
			t.Errorf("%q = %v", filter, got)
		}
	}
	for _, bad := range []string{"Typ=\"open", "&", "Typ=a | ", `"Typ"=a`, `Typ=a"b`, strings.Repeat("a", MaxFilter+1)} {
		if _, err := ParseFilter(bad); !errors.Is(err, ErrFilter) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// TestBuild: a table of one source takes its columns and the rows its filter lets through, at most the limit with the
// total; joined sources give one table under its own columns, a fixed text per source; what is missing is told.
func TestBuild(t *testing.T) {
	files := map[string]Rows{
		"a": {Name: "geräte.csv", Head: []string{"Name", "IP", "Typ"}, Rows: [][]string{{"sw1", "10.0.0.1", "Switch"}, {"r1", "10.0.0.2", "Router"}, {"sw2", "10.0.0.3", "Switch"}}},
		"b": {Name: "lager.csv", Head: []string{"hostname", "adresse"}, Rows: [][]string{{"ap1", "10.0.1.1"}}},
	}
	read := func(source string) (Rows, error) {
		if r, ok := files[source]; ok {
			return r, nil
		}
		return Rows{}, errors.New("A source is not to be found, or may not be read.")
	}
	spec, _ := Parse("```data\nsource: a\ntitle: Switches\nfilter: Typ=Switch\ncolumns: Name, IP\n```")
	got := Build(spec, read, 1)
	if got.Title != "Switches" || !slices.Equal(got.Head, []string{"Name", "IP"}) || got.Total != 2 || len(got.Rows) != 1 || !slices.Equal(got.Rows[0], []string{"sw1", "10.0.0.1"}) || len(got.Notes) != 0 {
		t.Errorf("one source: %+v", got)
	}
	spec, _ = Parse("```data\nsource: a\n```")
	if got := Build(spec, read, 0); len(got.Head) != 3 || got.Total != 3 {
		t.Errorf("all columns: %+v", got)
	}
	spec, _ = Parse("```data\ncolumns: Name, Adresse, Lager\nsources:\n  - source: a\n    filter: Typ=Router\n    columns: Name, IP, \"Haus\"\n  - source: b\n    columns: hostname, adresse, \"Keller\"\n```")
	got = Build(spec, read, 0)
	if !slices.Equal(got.Head, []string{"Name", "Adresse", "Lager"}) || got.Total != 2 || !slices.Equal(got.Rows[0], []string{"r1", "10.0.0.2", "Haus"}) ||
		!slices.Equal(got.Rows[1], []string{"ap1", "10.0.1.1", "Keller"}) {
		t.Errorf("joined: %+v", got)
	}
	spec, _ = Parse("```data\nsource: a\nfilter: Farbe=rot\ncolumns: Name, Ort, inventar:raum\n```")
	got = Build(spec, read, 0)
	notes := strings.Join(got.Notes, " ")
	if !strings.Contains(notes, `no column "Farbe"`) || !strings.Contains(notes, `no column "Ort"`) || !strings.Contains(notes, "inventar:raum") {
		t.Errorf("what is missing: %+v", got.Notes)
	}
	spec, _ = Parse("```data\nsource: c\n```")
	if got := Build(spec, read, 0); got.Total != 0 || len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "may not be read") {
		t.Errorf("a source not to be read: %+v", got)
	}
	spec, _ = Parse("```data\ncolumns: A, B\nsources:\n  - source: a\n    columns: Name\n```")
	if got := Build(spec, read, 0); got.Total != 0 || !strings.Contains(strings.Join(got.Notes, " "), "gives 1 columns") {
		t.Errorf("a source with too few columns: %+v", got)
	}
}
