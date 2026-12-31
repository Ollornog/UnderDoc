// SPDX-License-Identifier: MIT

package sheet

import (
	"html"
	"strconv"
	"strings"

	"github.com/Ollornog/gridport"
)

// HTML writes a grid as a table of C22: every text escaped, numbers marked data-type="number" (C22 aligns them to the
// end), with the first row as the head when head is set. caption, if any, is escaped too. C22's container scrolls a wide
// table sideways. uncomputed is what a cell says whose formula was never calculated, in the reader's language.
func HTML(g gridport.Grid, head bool, caption, uncomputed string) string {
	var b strings.Builder
	b.WriteString(`<div class="table-container"><table class="table">`)
	if caption != "" {
		b.WriteString(`<caption>` + html.EscapeString(caption) + `</caption>`)
	}
	rows := g.Rows
	if head && len(rows) > 0 {
		b.WriteString("<thead>")
		writeRow(&b, rows[0], "th", uncomputed)
		b.WriteString("</thead>")
		rows = rows[1:]
	}
	b.WriteString("<tbody>")
	for _, r := range rows {
		writeRow(&b, r, "td", uncomputed)
	}
	b.WriteString("</tbody></table></div>")
	return b.String()
}

func writeRow(b *strings.Builder, r gridport.GridRow, tag, uncomputed string) {
	b.WriteString("<tr>")
	for _, c := range r.Cells {
		b.WriteString("<" + tag)
		if c.RowSpan > 1 {
			b.WriteString(` rowspan="` + strconv.Itoa(c.RowSpan) + `"`)
		}
		if c.ColSpan > 1 {
			b.WriteString(` colspan="` + strconv.Itoa(c.ColSpan) + `"`)
		}
		switch c.Kind {
		case gridport.Number, gridport.ShownNumber:
			b.WriteString(` data-type="number"`)
		case gridport.Uncomputed:
			b.WriteString(` title="` + html.EscapeString(uncomputed) + `"`)
		}
		b.WriteString(">")
		b.WriteString(strings.ReplaceAll(html.EscapeString(c.Text), "\n", "<br>"))
		b.WriteString("</" + tag + ">")
	}
	b.WriteString("</tr>")
}
