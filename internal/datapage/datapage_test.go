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
		"a": {Name: "geräte.csv", Head: []string{"Name", "IP", "Typ"}, Rows: [][]string{{"sw1", "port-1", "Switch"}, {"r1", "port-2", "Router"}, {"sw2", "port-3", "Switch"}}},
		"b": {Name: "lager.csv", Head: []string{"hostname", "adresse"}, Rows: [][]string{{"ap1", "port-9"}}},
	}
	read := func(source string) (Rows, error) {
		if r, ok := files[source]; ok {
			return r, nil
		}
		return Rows{}, errors.New("A source is not to be found, or may not be read.")
	}
	spec, _ := Parse("```data\nsource: a\ntitle: Switches\nfilter: Typ=Switch\ncolumns: Name, IP\n```")
	got := Build(spec, read, 1)
	if got.Title != "Switches" || !slices.Equal(got.Head, []string{"Name", "IP"}) || got.Total != 2 || len(got.Rows) != 1 || !slices.Equal(got.Rows[0], []string{"sw1", "port-1"}) || len(got.Notes) != 0 {
		t.Errorf("one source: %+v", got)
	}
	spec, _ = Parse("```data\nsource: a\n```")
	if got := Build(spec, read, 0); len(got.Head) != 3 || got.Total != 3 {
		t.Errorf("all columns: %+v", got)
	}
	spec, _ = Parse("```data\ncolumns: Name, Adresse, Lager\nsources:\n  - source: a\n    filter: Typ=Router\n    columns: Name, IP, \"Haus\"\n  - source: b\n    columns: hostname, adresse, \"Keller\"\n```")
	got = Build(spec, read, 0)
	if !slices.Equal(got.Head, []string{"Name", "Adresse", "Lager"}) || got.Total != 2 || !slices.Equal(got.Rows[0], []string{"r1", "port-2", "Haus"}) ||
		!slices.Equal(got.Rows[1], []string{"ap1", "port-9", "Keller"}) {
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
	// Names of columns as a team wiki matches them (T-189): lower case, by letters a to z and digits alone; a name with
	// none of them in lower case as it is.
	files["d"] = Rows{Name: "räume.csv", Head: []string{"Raum-Nr.", "Größe in m²", "Ø", "Key"}, Rows: [][]string{{"1.01", "20", "x", "k1"}, {"1.02", "", "y", "k2"}}}
	spec, _ = Parse("```data\nsource: d\nfilter: raum nr~1.0 & größeinm\ncolumns: RAUMNR, gr-ein-m, ø, KEY\n```")
	if got := Build(spec, read, 0); got.Total != 1 || len(got.Notes) != 0 || !slices.Equal(got.Rows[0], []string{"1.01", "20", "x", "k1"}) {
		t.Errorf("names as a team wiki matches them: %+v", got)
	}

	// The order of the block (T-196) comes before the limit; the address of each row and the column that links to it go
	// with it, the notes of the source too.
	files["p"] = Rows{Name: "pages", Head: []string{"title", "owner"}, Link: "title", Notes: []string{"More pages."},
		Rows: [][]string{{"Zeta", "AB"}, {"alpha", ""}, {"Beta", "CD"}}, Refs: []string{"z1", "a1", "b1"}}
	spec, _ = Parse("```data\nsource: p\ncolumns: owner, title\nsort: title\n```")
	got = Build(spec, read, 2)
	if got.Total != 3 || len(got.Rows) != 2 || got.Rows[0][1] != "alpha" || got.Rows[1][1] != "Beta" || !slices.Equal(got.Refs, []string{"a1", "b1"}) ||
		got.Link != 1 || !slices.Equal(got.Notes, []string{"More pages."}) {
		t.Errorf("sorted, with addresses: %+v", got)
	}
	spec, _ = Parse("```data\nsource: p\nfilter: owner\nsort: -title, colour\n```")
	got = Build(spec, read, 0)
	if got.Total != 2 || got.Rows[0][0] != "Zeta" || !slices.Equal(got.Refs, []string{"z1", "b1"}) || got.Link != 0 ||
		!strings.Contains(strings.Join(got.Notes, " "), `no column "colour", which the order names`) {
		t.Errorf("filtered and sorted down: %+v", got)
	}
	spec, _ = Parse("```data\nsource: a\nsort: Typ=Router, Name\n```")
	if got := Build(spec, read, 0); got.Rows[0][0] != "r1" || got.Rows[1][0] != "sw1" || got.Link != -1 || !slices.Equal(got.Refs, []string{"", "", ""}) {
		t.Errorf("a file sorted: %+v", got)
	}
	spec, _ = Parse("```data\nsource: a\nsort: \"open\n```")
	if got := Build(spec, read, 0); got.Total != 0 || len(got.Notes) != 1 {
		t.Errorf("an order that does not read: %+v", got)
	}
}

// TestFieldsOfAnOutsideSystem: a column <system>:<field> takes its values from the outside system (T-31), keyed by the
// column named by key (the first column without it), asked once per column for the rows that show only, in their order;
// an error of the system is a note and leaves the column empty; a key column the file does not have is said.
func TestFieldsOfAnOutsideSystem(t *testing.T) {
	read := func(string) (Rows, error) {
		return Rows{Name: "devices.csv", Head: []string{"Name", "Asset", "Type"}, Rows: [][]string{
			{"sw1", "A-1", "Switch"}, {"r1", "A-2", "Router"}, {"sw2", "A-3", "Switch"}, {"sw3", "A-4", "Switch"}}}, nil
	}
	var asked []string
	fields := func(system, field string, keys []string) ([]string, error) {
		asked = append(asked, system+"."+field+"("+strings.Join(keys, ",")+")")
		if system == "down" {
			return nil, errors.New("down: did not answer within 10s")
		}
		out := make([]string, len(keys))
		for i, k := range keys {
			out[i] = field + "-" + k
		}
		return out, nil
	}
	spec, err := Parse("```data\nsource: underdoc:x\nkey: Asset\nfilter: Type=Switch\ncolumns: Name, crm:status, down:owner\n```")
	if err != nil {
		t.Fatal(err)
	}
	table := BuildWith(spec, read, fields, 2)
	if want := [][]string{{"sw1", "status-A-1", ""}, {"sw2", "status-A-3", ""}}; !reflect.DeepEqual(table.Rows, want) || table.Total != 3 {
		t.Errorf("rows %q of %d", table.Rows, table.Total)
	}
	if strings.Join(asked, " ") != "crm.status(A-1,A-3) down.owner(A-1,A-3)" {
		t.Errorf("asked %q: once per column, for the rows that show", asked)
	}
	if !slices.Contains(table.Notes, "down: did not answer within 10s") || slices.ContainsFunc(table.Notes, func(n string) bool { return strings.Contains(n, "not connected") }) {
		t.Errorf("notes %q", table.Notes)
	}

	// Without key: the first column; joined: the second source shows no row beyond the limit and is not asked.
	asked = nil
	spec, _ = Parse("```data\ncolumns: Device, Status\nsources:\n  - source: underdoc:x\n    columns: Name, crm:status\n  - source: underdoc:y\n    columns: Name, crm:status\n```")
	table = BuildWith(spec, read, fields, 4)
	if strings.Join(asked, " ") != "crm.status(sw1,r1,sw2,sw3)" || len(table.Rows) != 4 || table.Rows[3][1] != "status-sw3" {
		t.Errorf("joined: asked %q, rows %q", asked, table.Rows)
	}

	// A key column the file does not have.
	spec, _ = Parse("```data\nsource: underdoc:x\nkey: Inventory\ncolumns: Name, crm:status\n```")
	if table := BuildWith(spec, read, fields, 0); !slices.Contains(table.Notes, `devices.csv has no column "Inventory" for the keys of the outside system.`) {
		t.Errorf("notes %q", table.Notes)
	}
	// Not connected: the note of before, and nothing asked.
	asked = nil
	if table := BuildWith(spec, read, nil, 0); len(asked) != 0 || !slices.ContainsFunc(table.Notes, func(n string) bool { return strings.Contains(n, "not connected yet") }) {
		t.Errorf("without fields: %q", table.Notes)
	}
}
