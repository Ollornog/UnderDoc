// SPDX-License-Identifier: MIT

package sheet

import (
	"strings"

	"github.com/Ollornog/gridport"
)

// TextSection is a run of rows of a visible sheet as text for the search (ADR-31): the sheet, the range it covers, and
// its cells in English, a row a line.
type TextSection struct {
	Sheet, Range, Text string
}

// SearchText returns the visible cells of the visible sheets as sections of at most maxWords words, at most maxBytes of
// text in all; hidden sheets, rows and columns give nothing. It goes through the cells there are, never through the
// empty cells of a rectangle, so a lone cell far out costs nothing.
func SearchText(w *gridport.Workbook, maxWords, maxBytes int) []TextSection {
	var out []TextSection
	total := 0
	for i := range w.Sheets {
		s := &w.Sheets[i]
		if s.Hidden || len(s.Rows) == 0 {
			continue
		}
		used := s.Used()
		var text strings.Builder
		words, first, last := 0, 0, 0
		flush := func() {
			if text.Len() > 0 {
				out = append(out, TextSection{Sheet: s.Name, Range: gridport.Rect{R1: first, C1: used.C1, R2: last, C2: used.C2}.String(), Text: text.String()})
			}
			text.Reset()
			words = 0
		}
		for _, row := range s.ShownRows() {
			if s.RowHidden(row.N) {
				continue
			}
			// The line of the row, given up as soon as it would pass the size of the whole text.
			var b strings.Builder
			for _, c := range row.Cells {
				if s.ColHidden(c.Col) {
					continue
				}
				t := w.Display(c, gridport.English)
				if t == "" {
					continue
				}
				if b.Len() > 0 {
					b.WriteString(" · ")
				}
				if total+b.Len()+len(t) > maxBytes {
					flush()
					return out
				}
				b.WriteString(t)
			}
			if b.Len() == 0 {
				continue
			}
			line := b.String()
			if words > 0 && words+len(strings.Fields(line)) > maxWords {
				flush()
			}
			if words == 0 {
				first = row.N
			}
			last = row.N
			text.WriteString(line + "\n")
			words += len(strings.Fields(line))
			total += len(line) + 1
		}
		flush()
	}
	return out
}
