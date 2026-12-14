// SPDX-License-Identifier: MIT

package sheet

import (
	"slices"

	"github.com/Ollornog/gridport"
)

// MaxAnchorText is the most characters of a cell an anchor keeps.
const MaxAnchorText = 256

// Anchor returns the texts of one row of a rectangle in English, hidden columns included, at most MaxGridCols of them
// and at most MaxAnchorText characters of each: what a range is found again by when its file changes (ADR-31). It is
// never shown.
func Anchor(w *gridport.Workbook, s *gridport.Sheet, row, c1, c2 int) []string {
	c2 = min(c2, c1+gridport.MaxGridCols-1) // at most as wide as a grid shows
	var cells []gridport.Cell
	for _, r := range s.Rows {
		if r.N == row {
			cells = r.Cells
			break
		}
	}
	out := make([]string, c2-c1+1)
	for _, c := range cells {
		if c.Col >= c1 && c.Col <= c2 {
			out[c.Col-c1] = anchorText(w, c)
		}
	}
	return out
}

func anchorText(w *gridport.Workbook, c gridport.Cell) string {
	return clipRunes(w.Display(c, gridport.English), MaxAnchorText)
}

// clipRunes cuts a text to at most limit characters.
func clipRunes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	n := 0
	for i := range s {
		if n == limit {
			return s[:i]
		}
		n++
	}
	return s
}

// ClipAnchor cuts an anchor kept before anchors were short to what Anchor makes now: at most MaxGridCols texts of at
// most MaxAnchorText characters.
func ClipAnchor(anchor []string) []string {
	out := slices.Clone(anchor[:min(len(anchor), gridport.MaxGridCols)])
	for i := range out {
		out[i] = clipRunes(out[i], MaxAnchorText)
	}
	return out
}

// FindAnchor looks for the rows of a sheet that hold the anchor, as wide as it is, anywhere: the top left cell of each
// place, at most two (more than one is no answer). An anchor of empty texts is found nowhere. Each cell is shown once,
// and a place is given up at its first cell that differs, so a sheet where every cell looks like the start of the anchor
// costs a pass over its cells and the width of the anchor for each, no more.
func FindAnchor(w *gridport.Workbook, s *gridport.Sheet, anchor []string) [][2]int {
	first := -1
	for i, a := range anchor {
		if a != "" {
			first = i
			break
		}
	}
	if first < 0 {
		return nil
	}
	var found [][2]int
	var texts []string // the texts of a row by column, filled when the row holds the anchor's first text
	for _, r := range s.Rows {
		filled := false
		for _, c := range r.Cells {
			start := c.Col - first
			if start < 1 || start+len(anchor)-1 > gridport.MaxCols {
				continue
			}
			if !filled {
				if anchorText(w, c) != anchor[first] {
					continue
				}
				if texts == nil {
					texts = make([]string, gridport.MaxCols+1)
				}
				for _, other := range r.Cells {
					texts[other.Col] = anchorText(w, other)
				}
				filled = true
			}
			if texts[c.Col] != anchor[first] {
				continue
			}
			same := true
			for i, a := range anchor {
				if texts[start+i] != a {
					same = false
					break
				}
			}
			if same {
				found = append(found, [2]int{r.N, start})
			}
		}
		if filled {
			for _, other := range r.Cells {
				texts[other.Col] = ""
			}
		}
		if len(found) > 1 {
			return found
		}
	}
	return found
}
