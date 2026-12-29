// SPDX-License-Identifier: MIT

package gridport

import (
	"bytes"
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The written files as LibreOffice accepted them (testdata/libreoffice/written): gridport writes a workbook of the
// fixture's visible cells and of many number formats as .xlsx and as .ods in English and German, LibreOffice opens
// each and records what every cell shows, whether it holds a value or a text, and the value
// (tools/libreoffice/make.py accept). The test holds the writer to those files and gridport's display to what
// LibreOffice showed. When the writer changes, write the files again and have LibreOffice accept them:
//
//	tools/libreoffice/run.sh accept   (which runs go test -run TestWrittenFilesAcceptedByLibreOffice -update first)
var update = flag.Bool("update", false, "write the files of testdata/libreoffice/written again, for LibreOffice to accept")

const acceptDir = "testdata/libreoffice/written"

// acceptFormats are format codes with the values each is shown with: plain numbers, then dates and times. The codes
// marked text are written as text in ODS (odsDataStyle cannot hold them).
var acceptFormats = []struct {
	code string
	date bool
	text bool
}{
	{code: "0"}, {code: "0.00"}, {code: "#,##0"}, {code: "#,##0.00"}, {code: "0.0#"}, {code: "#.00"}, {code: "00000"},
	{code: `#,##0.00 [$€-407]`}, {code: `"$"#,##0.00`}, {code: `"Total: "0.00" units"`}, {code: `0.00\ "kg"`},
	{code: "0%"}, {code: "0.00%"}, {code: "0.00E+00"}, {code: "##0.0E+0"}, {code: "0.0E-00"},
	{code: "# ?/?"}, {code: "# ??/??"}, {code: "# ?/8"}, {code: "0 ?/4"},
	{code: `#,##0.0,,"M"`}, {code: `#,##0,"k"`},
	{code: "0.00;[Red]-0.00"}, {code: "0.00;(0.00)"}, {code: "0.00;[Red]0.00"}, {code: `0;-0;"zero"`}, {code: "0;-0;"},
	{code: `#,##0.00_);\(#,##0.00\)`}, {code: "\x007"}, {code: "\x005"},
	{code: "dd.mm.yyyy", date: true}, {code: "yyyy-mm-dd hh:mm:ss", date: true}, {code: "d/m/yy", date: true},
	{code: "ddd, d mmm yyyy", date: true}, {code: "dddd d mmmm yyyy", date: true}, {code: "hh:mm", date: true},
	{code: "h:mm AM/PM", date: true}, {code: "hh:mm:ss.000", date: true}, {code: "[h]:mm", date: true},
	{code: "[hh]:mm:ss", date: true}, {code: "[mm]:ss", date: true}, {code: "mm:ss.0", date: true},
	{code: "\x0014", date: true}, {code: "\x0022", date: true},
	{code: "0.0?", text: true}, {code: "[<100]0;0.0", text: true}, {code: "000-000", text: true}, {code: `General" kg"`, text: true},
	{code: "?/?", text: true}, {code: "mmmmm yyyy", date: true, text: true}, {code: "h:mm a/p", date: true, text: true},
}

var (
	acceptNumbers = []float64{1234.5678, -1234.5678, 0, 0.125, 1500000, -0.004}
	acceptDates   = []float64{45031.75, 61.5, 0.25, 1.5, 45031.123456, 61}
)

// acceptWorkbook is the workbook of the acceptance: the fixture's visible cells as Extract takes them, and a sheet of
// formats, a row each: the code, then the numbers shown with it.
func acceptWorkbook(t *testing.T) *Workbook {
	t.Helper()
	fixture := readFixture(t, "budget.xlsx", TypeXLSX)
	s, _ := fixture.Sheet("Budget")
	wb, err := fixture.Extract(s, s.Used())
	if err != nil {
		t.Fatal(err)
	}
	formats := Sheet{Name: "Formats"}
	for i, f := range acceptFormats {
		wb.Formats = append(wb.Formats, f.code)
		row := Row{N: i + 1, Cells: []Cell{{Col: 1, Kind: Text, Value: strconv.Quote(f.code)}}}
		values := acceptNumbers
		if f.date {
			values = acceptDates
		}
		for j, v := range values {
			row.Cells = append(row.Cells, Cell{Col: j + 2, Kind: Number, Value: strconv.FormatFloat(v, 'g', -1, 64), Format: len(wb.Formats) - 1})
		}
		formats.Rows = append(formats.Rows, row)
	}
	wb.Sheets = append(wb.Sheets, formats)
	return wb
}

// acceptFiles writes the files of the acceptance, by name.
func acceptFiles(t *testing.T, wb *Workbook) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	var b bytes.Buffer
	if err := WriteXLSX(&b, wb); err != nil {
		t.Fatal(err)
	}
	out["written.xlsx"] = bytes.Clone(b.Bytes())
	for _, l := range []Lang{English, German} {
		b.Reset()
		if err := WriteODS(&b, wb, l); err != nil {
			t.Fatal(err)
		}
		out["written-"+l.Code+".ods"] = bytes.Clone(b.Bytes())
	}
	return out
}

// acceptCell is what LibreOffice showed in a cell: its text, VALUE or TEXT, and its value.
type acceptCell struct {
	Text  string  `json:"text"`
	Type  string  `json:"type"`
	Value float64 `json:"value"`
}

// TestWrittenFilesAcceptedByLibreOffice: the files gridport writes are the ones LibreOffice accepted, and LibreOffice
// shows every cell of them as gridport does; a number with a format OpenDocument holds stays a number with its value.
func TestWrittenFilesAcceptedByLibreOffice(t *testing.T) {
	wb := acceptWorkbook(t)
	files := acceptFiles(t, wb)
	if *update {
		if err := os.MkdirAll(acceptDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, b := range files {
			if err := os.WriteFile(filepath.Join(acceptDir, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		t.Log("written; now have LibreOffice accept them (tools/libreoffice/run.sh accept)")
		return
	}
	for name, b := range files {
		accepted, err := os.ReadFile(filepath.Join(acceptDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(unzipAll(t, b), unzipAll(t, accepted)) {
			t.Errorf("%s is no longer the file LibreOffice accepted: write it again with -update and run tools/libreoffice/run.sh accept", name)
		}
	}
	for _, l := range []Lang{English, German} {
		raw, err := os.ReadFile(filepath.Join(acceptDir, "display-"+l.Code+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var lo map[string]map[string]map[string]acceptCell
		if err := json.Unmarshal(raw, &lo); err != nil {
			t.Fatal(err)
		}
		var english map[string]map[string]map[string]acceptCell
		raw, _ = os.ReadFile(filepath.Join(acceptDir, "display-en.json"))
		_ = json.Unmarshal(raw, &english)
		styles := odsStyles(wb, visibleSheets(wb), l)
		for _, name := range []string{"written-" + l.Code + ".ods", "written.xlsx"} {
			if len(lo[name]) != 2 {
				t.Errorf("%s %s: LibreOffice shows %d sheets, want 2", l.Code, name, len(lo[name]))
			}
			for _, s := range wb.Sheets {
				for _, r := range s.Rows {
					for _, c := range r.Cells {
						ref := CellName(r.N, c.Col)
						got, want := lo[name][s.Name][ref], wb.Display(c, l)
						if got.Text != want && knownDifference(name, l, wb, c, got.Text, english[name][s.Name][ref].Text) == "" {
							t.Errorf("%s %s %s!%s: LibreOffice shows %q, gridport %q", l.Code, name, s.Name, ref, got.Text, want)
						}
						if c.Kind != Number {
							continue
						}
						v, _ := strconv.ParseFloat(c.Value, 64)
						_, number := odsValue(wb, c, l, styles)
						text := name != "written.xlsx" && !number
						switch {
						case text && got.Type != "TEXT":
							t.Errorf("%s %s %s!%s: %s, want the text", l.Code, name, s.Name, ref, got.Type)
						case !text && got.Type != "VALUE":
							t.Errorf("%s %s %s!%s: %s %q, want a number", l.Code, name, s.Name, ref, got.Type, got.Text)
						case !text && math.Abs(got.Value-v) > 1e-8*math.Max(1, math.Abs(v)):
							t.Errorf("%s %s %s!%s: the value %v, want %v", l.Code, name, s.Name, ref, got.Value, v)
						}
					}
				}
			}
		}
	}
}

// knownDifference names why LibreOffice shows a cell otherwise than gridport where gridport keeps to Excel or to its
// own rule, "" where it does not. Each is a difference of showing, not of writing: LibreOffice shows the XLSX that way
// too, or the file holds the value and the format that gridport read.
func knownDifference(file string, l Lang, wb *Workbook, c Cell, lo, loEnglish string) string {
	gp := wb.Display(c, l)
	code := wb.Format(c.Format, l)
	v, _ := strconv.ParseFloat(c.Value, 64)
	date := c.Kind == Number && parseSection(splitSections(code)[0]).date
	xlsx := file == "written.xlsx"
	// ? holds the place of a digit: LibreOffice with a figure space, kept at the end; gridport with a space, trimmed at
	// the end of a fraction, as Excel shows it.
	fig := func(s string) string { return strings.TrimRight(strings.ReplaceAll(s, "\u2007", " "), " ") }
	switch {
	case fig(lo) == fig(gp):
		return "? as a figure space"
	case xlsx && date && v < 61:
		return "LibreOffice counts the serial numbers before 1 March 1900 from 30 December 1899, Excel from 0 January 1900"
	case xlsx && l.Code != English.Code && lo == loEnglish:
		return "LibreOffice reads a format code of SpreadsheetML in English whatever its locale (Excel takes the separators of the system)"
	case xlsx && strings.Contains(code, ";[Red]") && !strings.ContainsAny(code[strings.Index(code, ";"):], "-()") && v < 0:
		return "a negative number marked only by colour keeps its minus in gridport"
	case date && !strings.Contains(code, "s.0") && math.Mod(v*86400, 1) >= 0.5 && strings.Contains(code, "s"):
		return "LibreOffice cuts the fraction of a second off, Excel rounds it"
	case strings.Contains(code, "/") && !date && fractionHalf(v, code):
		return "LibreOffice rounds a half of the denominator to even, Excel up"
	case xlsx && l.Code == "de" && date && strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(gp, "/", "."), "AM", "vorm."), "PM", "nachm.") == lo:
		return "LibreOffice in German writes / of a date as its separator and AM/PM as vorm./nachm."
	case xlsx && l.Code == "de" && strings.Replace(gp, "%", "\u00a0%", 1) == lo:
		return "LibreOffice in German puts a no-break space before %"
	}
	return ""
}

// fractionHalf tells whether a number with a fixed denominator lies exactly on a half of it.
func fractionHalf(v float64, code string) bool {
	_, den, ok := strings.Cut(code, "/")
	d, err := strconv.Atoi(strings.TrimSpace(den))
	if !ok || err != nil || d <= 0 {
		return false
	}
	x := math.Abs(v-math.Floor(v)) * float64(d)
	return math.Abs(x-math.Floor(x)-0.5) < 1e-9
}
