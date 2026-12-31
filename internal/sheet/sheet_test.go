// SPDX-License-Identifier: MIT

package sheet

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/gridport"
)

// allocated is how many bytes fn allocates.
func allocated(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func text(col int, value string) gridport.Cell {
	return gridport.Cell{Col: col, Kind: gridport.Text, Value: value}
}

// TestFindingAnAnchorIsLinear: looking for the first row of a range in a sheet where every cell looks like its start
// costs a pass over the cells, not a pass over the row for each of them.
func TestFindingAnAnchorIsLinear(t *testing.T) {
	wb := &gridport.Workbook{Formats: []string{"General"}}
	s := &gridport.Sheet{Name: "S"}
	for r := 1; r <= 20; r++ {
		row := gridport.Row{N: r}
		for c := 1; c <= 500; c++ {
			row.Cells = append(row.Cells, text(c, "x"))
		}
		s.Rows = append(s.Rows, row)
	}
	anchor := make([]string, gridport.MaxGridCols)
	for i := range anchor {
		anchor[i] = "x"
	}
	anchor[len(anchor)-1] = "y"
	var found [][2]int
	n := allocated(func() { found = FindAnchor(wb, s, anchor) })
	if len(found) != 0 {
		t.Errorf("found %v", found)
	}
	if n > 8<<20 {
		t.Errorf("looking for an anchor in 10000 cells allocated %d MiB", n>>20)
	}
	s.Rows[7].Cells[499].Value = "y"
	if found := FindAnchor(wb, s, anchor); len(found) != 1 || found[0] != [2]int{8, 500 - gridport.MaxGridCols + 1} {
		t.Errorf("found %v", found)
	}
}

// TestAnchorTextsAreShort: the anchor of a range keeps at most MaxAnchorText characters of each cell, so choosing a range
// of long texts does not write megabytes for it, and a range is found again all the same.
func TestAnchorTextsAreShort(t *testing.T) {
	wb := &gridport.Workbook{Formats: []string{"General"}}
	long := strings.Repeat("z", gridport.MaxCellText)
	s := &gridport.Sheet{Name: "S", Rows: []gridport.Row{{N: 3, Cells: []gridport.Cell{text(2, long), text(3, "b")}}}}
	anchor := Anchor(wb, s, 3, 2, 3)
	if len([]rune(anchor[0])) > MaxAnchorText {
		t.Errorf("an anchor text of %d characters", len([]rune(anchor[0])))
	}
	if found := FindAnchor(wb, s, anchor); len(found) != 1 || found[0] != [2]int{3, 2} {
		t.Errorf("found %v", found)
	}
	if clipped := ClipAnchor([]string{long}); len([]rune(clipped[0])) != MaxAnchorText {
		t.Errorf("a kept anchor clipped to %d characters", len([]rune(clipped[0])))
	}
}

// TestTheAnchorOfAWideRangeIsNarrow: the anchor of a range as wide as Excel's grid holds MaxGridCols texts, and is found
// again by them.
func TestTheAnchorOfAWideRangeIsNarrow(t *testing.T) {
	wb := &gridport.Workbook{Formats: []string{"General"}}
	s := &gridport.Sheet{Name: "S", Rows: []gridport.Row{{N: 3, Cells: []gridport.Cell{text(1, "Head")}}}}
	anchor := Anchor(wb, s, 3, 1, gridport.MaxCols)
	if len(anchor) != gridport.MaxGridCols || anchor[0] != "Head" {
		t.Fatalf("anchor: %d %q", len(anchor), anchor[0])
	}
	if found := FindAnchor(wb, s, anchor); len(found) != 1 || found[0] != [2]int{3, 1} {
		t.Errorf("found: %v", found)
	}
}

// TestSearchTextStopsEarly: the text for the search stops at its size while it is built, not after a row of long texts
// was joined whole.
func TestSearchTextStopsEarly(t *testing.T) {
	wb := &gridport.Workbook{Formats: []string{"General"}}
	long := strings.Repeat("w ", gridport.MaxCellText/2)
	row := gridport.Row{N: 1}
	for c := 1; c <= 4000; c++ {
		row.Cells = append(row.Cells, text(c, long))
	}
	wb.Sheets = []gridport.Sheet{{Name: "S", Rows: []gridport.Row{row, {N: 2, Cells: []gridport.Cell{text(1, "after")}}}}}
	var out []TextSection
	n := allocated(func() { out = SearchText(wb, 1500, 1<<20) })
	if n > 32<<20 {
		t.Errorf("the search text of a row of 128 MiB allocated %d MiB", n>>20)
	}
	total := 0
	for _, s := range out {
		total += len(s.Text)
	}
	if total > 1<<20 {
		t.Errorf("search text of %d bytes", total)
	}
}

// TestSearchTextOfALoneCellFarOut: the text for the search goes through the cells there are, so a lone cell at
// XFD1048576 gives two short lines, quickly.
func TestSearchTextOfALoneCellFarOut(t *testing.T) {
	wb := &gridport.Workbook{Formats: []string{"General"}, Sheets: []gridport.Sheet{{Name: "S", Rows: []gridport.Row{
		{N: 1, Cells: []gridport.Cell{{Col: 1, Kind: gridport.Number, Value: "1"}}},
		{N: gridport.MaxRows, Cells: []gridport.Cell{{Col: gridport.MaxCols, Kind: gridport.Number, Value: "2"}}}}}}}
	start := time.Now()
	got := SearchText(wb, 1500, 1<<20)
	if len(got) != 1 || got[0].Text != "1\n2\n" || got[0].Range != "A1:XFD1048576" {
		t.Errorf("%+v", got)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %s", d)
	}
}

// TestSearchTextLeavesOutWhatIsHidden: hidden sheets, rows and columns give nothing, and the text of a merged area
// whose first cell is hidden is found in its first visible cell, where it shows (B-2).
func TestSearchTextLeavesOutWhatIsHidden(t *testing.T) {
	wb := &gridport.Workbook{Formats: []string{"General"}, Sheets: []gridport.Sheet{
		{Name: "Secret", Hidden: true},
		{Name: "S", HiddenRows: []int{1, 4}, HiddenCols: []int{3}, Merges: []gridport.Rect{{R1: 1, C1: 1, R2: 3, C2: 2}},
			Rows: []gridport.Row{
				{N: 1, Cells: []gridport.Cell{text(1, "Total"), text(3, "Gone")}},
				{N: 2, Cells: []gridport.Cell{text(1, "stale")}},
				{N: 4, Cells: []gridport.Cell{text(1, "Hidden row")}},
				{N: 5, Cells: []gridport.Cell{text(2, "Last"), text(3, "Hidden column")}}}}}}
	var found []string
	for _, x := range SearchText(wb, 1000, 1<<20) {
		if x.Sheet != "S" {
			t.Errorf("a hidden sheet searched: %+v", x)
		}
		found = append(found, x.Text)
	}
	if got := strings.Join(found, ""); got != "Total\nLast\n" {
		t.Errorf("the search finds %q", got)
	}
}

// TestHTMLIsEscaped: text from a file never becomes markup; merges span, numbers are marked, the caption is escaped.
func TestHTMLIsEscaped(t *testing.T) {
	wb := &gridport.Workbook{Formats: []string{"General", `"<i>"0`}}
	s := gridport.Sheet{Name: "S", Merges: []gridport.Rect{{R1: 1, C1: 1, R2: 2, C2: 2}}, Rows: []gridport.Row{
		{N: 1, Cells: []gridport.Cell{text(1, `<script>alert(1)</script>`), {Col: 3, Kind: gridport.Number, Value: "7", Format: 1}}},
		{N: 2, Cells: []gridport.Cell{text(3, "a\nb")}}}}
	g := wb.Grid(&s, gridport.Rect{R1: 1, C1: 1, R2: 2, C2: 3}, gridport.English, 0, 0)
	out := HTML(g, true, `<b>"x"</b>`, "")
	for _, bad := range []string{"<script>", "<i>", "<b>"} {
		if strings.Contains(out, bad) {
			t.Errorf("markup from the file: %s", out)
		}
	}
	for _, want := range []string{`<th rowspan="2" colspan="2">&lt;script&gt;`, `<th data-type="number">&lt;i&gt;7</th>`, "<td>a<br>b</td>",
		`<caption>&lt;b&gt;&#34;x&#34;&lt;/b&gt;</caption>`} {
		if !strings.Contains(out, want) {
			t.Errorf("want %s in %s", want, out)
		}
	}
}
