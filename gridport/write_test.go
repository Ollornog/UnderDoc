// SPDX-License-Identifier: MIT

package gridport

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"
)

// written writes a workbook in a format and reads it back with the reader.
func written(t *testing.T, wb *Workbook, contentType string, l Lang) *Workbook {
	t.Helper()
	var b bytes.Buffer
	var err error
	switch contentType {
	case TypeXLSX:
		err = WriteXLSX(&b, wb)
	case TypeODS:
		err = WriteODS(&b, wb, l)
	}
	if err != nil {
		t.Fatal(err)
	}
	back, err := Read(context.Background(), bytes.NewReader(b.Bytes()), int64(b.Len()), contentType, "x")
	if err != nil {
		t.Fatalf("the written %s does not read: %v", contentType, err)
	}
	return back
}

// TestWrittenFilesShowAsTheyCame: the visible part of the workbook LibreOffice made, written as XLSX and as ODS and read
// again, shows every cell as LibreOffice showed it, in English and German; the hidden row and column do not come along.
func TestWrittenFilesShowAsTheyCame(t *testing.T) {
	wb := readFixture(t, "budget.xlsx", TypeXLSX)
	s, _ := wb.Sheet("Budget")
	part, err := wb.Extract(s, s.Used())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(shown(part, English)["Budget"]); n < 20 {
		t.Fatalf("the fixture shows only %d cells", n)
	}
	for _, l := range []Lang{English, German} {
		want := shown(part, l)
		for _, contentType := range []string{TypeXLSX, TypeODS} {
			got := shown(written(t, part, contentType, l), l)
			for cell, text := range want["Budget"] {
				if got["Budget"][cell] != text {
					t.Errorf("%s %s %s: %q, want %q", l.Code, contentType, cell, got["Budget"][cell], text)
				}
			}
			if len(got["Budget"]) != len(want["Budget"]) {
				t.Errorf("%s %s: %d cells, want %d", l.Code, contentType, len(got["Budget"]), len(want["Budget"]))
			}
		}
	}
	for _, r := range s.Rows {
		for _, c := range r.Cells {
			if (r.N == 7 || c.Col == 7) && c.Value != "" {
				for _, x := range part.Sheets[0].Rows {
					for _, y := range x.Cells {
						if y.Value == c.Value && y.Kind == c.Kind && c.Kind == Text {
							t.Errorf("the hidden cell %s came along: %q", CellName(r.N, c.Col), c.Value)
						}
					}
				}
			}
		}
	}
}

// TestATextIsNeverAFormula: a text that starts with = is written as text in both formats and reads back as that text;
// a number stays a number, and a text that only looks like one (leading zeros, a comma) stays text.
func TestATextIsNeverAFormula(t *testing.T) {
	wb, err := FromRows("Data", [][]string{{"Name", "Value"}, {"=1+1", "12.5"}, {"@SUM(A1)", "007"}, {"-2+3", "1,5"}, {"x", "-3"}})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]byte{}
	for _, r := range wb.Sheets[0].Rows {
		for _, c := range r.Cells {
			kinds[c.Value] = c.Kind
		}
	}
	for value, kind := range map[string]byte{"=1+1": Text, "12.5": Number, "007": Text, "1,5": Text, "-3": Number, "-2+3": Text} {
		if kinds[value] != kind {
			t.Errorf("%q is of kind %c, want %c", value, kinds[value], kind)
		}
	}
	back := written(t, wb, TypeXLSX, English)
	for _, r := range back.Sheets[0].Rows {
		for _, c := range r.Cells {
			if c.Kind == Uncomputed || (strings.HasPrefix(c.Value, "=") && c.Kind != Text) {
				t.Errorf("%s became %c %q", CellName(r.N, c.Col), c.Kind, c.Value)
			}
		}
	}
	if got := shown(back, English)["Data"]; got["A2"] != "=1+1" || got["B2"] != "12.5" || got["B3"] != "007" {
		t.Errorf("xlsx: %v", got)
	}
	var b bytes.Buffer
	if err := WriteXLSX(&b, wb); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(unzipAll(t, b.Bytes()), []byte("<f>")) {
		t.Error("the XLSX holds a formula")
	}
	b.Reset()
	if err := WriteODS(&b, wb, English); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(unzipAll(t, b.Bytes()), []byte("formula")) {
		t.Error("the ODS holds a formula")
	}
	if got := shown(written(t, wb, TypeODS, English), English)["Data"]; got["A2"] != "=1+1" || got["B2"] != "12.5" || got["B3"] != "007" {
		t.Errorf("ods: %v", got)
	}
}

func unzipAll(t *testing.T, b []byte) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for _, f := range z.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(&out, rc)
		_ = rc.Close()
	}
	return out.Bytes()
}

// TestTextKeepsItsSpaces: spaces, tabs, line breaks, markup and characters XML cannot hold survive both formats.
func TestTextKeepsItsSpaces(t *testing.T) {
	texts := []string{"  two before", "a  b   c", "tab\there", "line\nbreak", "<b>&amp;\"'</b>", "trailing  ", "ümlaut ✓"}
	rows := [][]string{texts}
	wb, err := FromRows("S", rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, contentType := range []string{TypeXLSX, TypeODS} {
		got := shown(written(t, wb, contentType, English), English)["S"]
		for i, want := range texts {
			if cell := CellName(1, i+1); got[cell] != want {
				t.Errorf("%s %s: %q, want %q", contentType, cell, got[cell], want)
			}
		}
	}
	// OpenDocument collapses white space in a paragraph, so the file itself must carry it as text:s (LibreOffice reads
	// it so; the reader of gridport would keep plain spaces as well, so the file is looked at).
	var ods bytes.Buffer
	if err := WriteODS(&ods, wb, English); err != nil {
		t.Fatal(err)
	}
	content := string(unzipAll(t, ods.Bytes()))
	for _, want := range []string{`<text:p><text:s text:c="2"/>two before</text:p>`, `<text:p>a <text:s text:c="1"/>b <text:s text:c="2"/>c</text:p>`, `tab<text:tab/>here`, `<text:p>trailing<text:s text:c="2"/></text:p>`} {
		if !strings.Contains(content, want) {
			t.Errorf("the ODS lacks %s", want)
		}
	}
	// A control character XML cannot hold becomes the replacement character, never a broken file.
	wb, _ = FromRows("S", [][]string{{"a\x01b"}})
	for _, contentType := range []string{TypeXLSX, TypeODS} {
		if got := shown(written(t, wb, contentType, English), English)["S"]["A1"]; got != "a�b" {
			t.Errorf("%s: %q", contentType, got)
		}
	}
}

// TestExtractTakesWhatShows: hidden rows and columns stay out and the rest moves together; the text of a merge whose
// first cell is hidden comes along in its first visible cell; a range of more than MaxArea visible cells is refused.
func TestExtractTakesWhatShows(t *testing.T) {
	wb := &Workbook{Formats: []string{"General", "0.00"}}
	s := &Sheet{Name: "S", HiddenRows: []int{2}, HiddenCols: []int{2}, Merges: []Rect{{R1: 2, C1: 1, R2: 3, C2: 1}},
		Rows: []Row{
			{N: 1, Cells: []Cell{{Col: 1, Kind: Text, Value: "a"}, {Col: 2, Kind: Text, Value: "hidden column"}, {Col: 3, Kind: Number, Value: "3", Format: 1}}},
			{N: 2, Cells: []Cell{{Col: 1, Kind: Text, Value: "merged"}, {Col: 3, Kind: Text, Value: "hidden row"}}},
			{N: 4, Cells: []Cell{{Col: 3, Kind: Text, Value: "d"}}}}}
	part, err := wb.Extract(s, Rect{R1: 1, C1: 1, R2: 4, C2: 3})
	if err != nil {
		t.Fatal(err)
	}
	got := shown(part, English)["S"]
	want := map[string]string{"A1": "a", "B1": "3.00", "A2": "merged", "B3": "d"}
	if len(got) != len(want) {
		t.Errorf("cells %v, want %v", got, want)
	}
	for cell, text := range want {
		if got[cell] != text {
			t.Errorf("%s: %q, want %q (all: %v)", cell, got[cell], text, got)
		}
	}
	if len(part.Sheets[0].Merges) != 0 || len(part.Sheets[0].HiddenRows) != 0 {
		t.Errorf("merges or hidden rows came along: %+v", part.Sheets[0])
	}
	far := &Sheet{Name: "F", Rows: []Row{{N: 1, Cells: []Cell{{Col: 1, Kind: Number, Value: "1"}}}, {N: MaxRows, Cells: []Cell{{Col: MaxCols, Kind: Number, Value: "2"}}}}}
	_, err = wb.Extract(far, far.Used())
	if le, ok := err.(*LimitError); !ok || le.Limit != MaxArea {
		t.Errorf("a range of the whole grid: %v", err)
	}
}

// TestSheetNamesExcelTakes: a name Excel would refuse is mended, and two names that differ only in case stay apart.
func TestSheetNamesExcelTakes(t *testing.T) {
	got := sheetNames([]*Sheet{{Name: "a/b:c*?[d]\\"}, {Name: strings.Repeat("x", 40)}, {Name: "Same"}, {Name: "same"}, {Name: "'quoted'"}, {Name: "  "}})
	want := []string{"a_b_c___d__", strings.Repeat("x", 31), "Same", "same (2)", "quoted", "Sheet6"}
	if !slices.Equal(got, want) {
		t.Errorf("%q\nwant %q", got, want)
	}
}

// TestWritingIsBounded: rows of more than Excel's columns, and more text than MaxText, are refused before anything is
// written.
func TestWritingIsBounded(t *testing.T) {
	if _, err := FromRows("S", [][]string{make([]string, MaxCols+1)}); err != nil {
		t.Errorf("empty cells beyond the grid count nothing: %v", err)
	}
	wide := make([]string, MaxCols+1)
	wide[MaxCols] = "x"
	_, err := FromRows("S", [][]string{wide})
	wantLimit(t, err, "columns")
	long := strings.Repeat("y", MaxCellText)
	var rows [][]string
	for range MaxText/MaxCellText + 1 {
		rows = append(rows, []string{long})
	}
	_, err = FromRows("S", rows)
	wantLimit(t, err, textLimit)
}
