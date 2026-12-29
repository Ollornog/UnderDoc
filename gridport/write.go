// SPDX-License-Identifier: MIT

package gridport

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"fmt"
	"hash/crc32"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Writing new files: a workbook of values out as SpreadsheetML (.xlsx) or OpenDocument (.ods), for data that leaves a
// program, not for editing files that came in. What is written is values and number formats only: no formula, no
// style beyond the number format, no hidden sheet, row or column, no merge, name or table. A text is always written
// as text, so a text that starts with = never becomes a formula in either format (only CSV needs Defuse).

// FromRows makes a workbook of one sheet from rows of text, such as a table of a page: a text that is a plain number as
// Go writes one (strconv.FormatFloat with -1, so 12.5 or -3, never 1,5, 007 or 1e3) becomes a number, everything else
// stays text. It refuses more than MaxCells cells with content or MaxText bytes of text.
func FromRows(name string, rows [][]string) (*Workbook, error) {
	sh := Sheet{Name: clipRunes(name, MaxNameRunes)}
	cells, text := 0, 0
	for i, row := range rows {
		if i >= MaxRows {
			return nil, &LimitError{What: "rows", Limit: MaxRows}
		}
		var out Row
		for j, value := range row {
			if value == "" {
				continue
			}
			if j >= MaxCols {
				return nil, &LimitError{What: "columns", Limit: MaxCols}
			}
			if cells++; cells > MaxCells {
				return nil, &LimitError{What: "cells", Limit: MaxCells}
			}
			if text += len(value); text > MaxText {
				return nil, &LimitError{What: textLimit, Limit: MaxText}
			}
			kind := byte(Text)
			if plainNumber(value) {
				kind = Number
			}
			out.Cells = append(out.Cells, Cell{Col: j + 1, Kind: kind, Value: clipRunes(value, MaxCellText)})
		}
		if len(out.Cells) > 0 {
			out.N = i + 1
			sh.Rows = append(sh.Rows, out)
		}
	}
	return &Workbook{Sheets: []Sheet{sh}, Formats: []string{"General"}}, nil
}

// plainNumber tells whether a text is a number as Go writes it, which a spreadsheet program reads back the same.
func plainNumber(s string) bool {
	f, err := strconv.ParseFloat(s, 64)
	return err == nil && strconv.FormatFloat(f, 'f', -1, 64) == s && len(s) <= 15
}

// Extract returns the visible cells of a rectangle of a sheet as a workbook of one sheet of the same name, as WriteCSV
// writes them: hidden rows and columns are left out and the rest move together from A1, the text of a merged area whose
// first cell is hidden stands in its first visible cell, and merges, names and tables are not taken along. Values and
// formats stay. A rectangle of more than MaxArea visible cells is refused.
func (w *Workbook) Extract(s *Sheet, rect Rect) (*Workbook, error) {
	// Counted before anything is built: one cell far out to the right and down would be billions of them.
	if visibleBetween(s.HiddenRows, rect.R1, rect.R2+1)*visibleBetween(s.HiddenCols, rect.C1, rect.C2+1) > MaxArea {
		return nil, &LimitError{What: "cells in the range written out", Limit: MaxArea}
	}
	var rows, cols []int
	for r := rect.R1; r <= rect.R2; r++ {
		if !s.RowHidden(r) {
			rows = append(rows, r)
		}
	}
	for c := rect.C1; c <= rect.C2; c++ {
		if !s.ColHidden(c) {
			cols = append(cols, c)
		}
	}
	rowAt := make(map[int]int, len(rows))
	for i, r := range rows {
		rowAt[r] = i + 1
	}
	colAt := make(map[int]int, len(cols))
	for i, c := range cols {
		colAt[c] = i + 1
	}
	out := Sheet{Name: s.Name}
	for _, r := range s.ShownRows() {
		n, ok := rowAt[r.N]
		if !ok {
			continue
		}
		row := Row{N: n}
		for _, c := range r.Cells {
			if col, ok := colAt[c.Col]; ok {
				c.Col = col
				row.Cells = append(row.Cells, c)
			}
		}
		if len(row.Cells) > 0 {
			out.Rows = append(out.Rows, row)
		}
	}
	return &Workbook{Sheets: []Sheet{out}, Formats: w.Formats, Date1904: w.Date1904}, nil
}

// --- SpreadsheetML

// WriteXLSX writes the visible sheets of a workbook as SpreadsheetML: texts as inline strings, numbers with their number
// format, booleans; an error or what OpenDocument displayed is written as its text, a formula without its result as
// nothing. A workbook without a visible sheet gets one empty sheet.
func WriteXLSX(out io.Writer, wb *Workbook) error {
	sheets := visibleSheets(wb)
	z := zip.NewWriter(out)
	names := sheetNames(sheets)
	styles, xf := xlsxStyles(wb)
	var ct, rels strings.Builder
	ct.WriteString(xmlHead + `<Types xmlns="` + nsContentTypes + `"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	var book strings.Builder
	book.WriteString(xmlHead + `<workbook xmlns="` + nsMain + `" xmlns:r="` + nsRelDoc + `">`)
	if wb.Date1904 {
		book.WriteString(`<workbookPr date1904="1"/>`)
	}
	book.WriteString(`<sheets>`)
	rels.WriteString(xmlHead + `<Relationships xmlns="` + nsRels + `">`)
	for i := range sheets {
		n := strconv.Itoa(i + 1)
		ct.WriteString(`<Override PartName="/xl/worksheets/sheet` + n + `.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`)
		book.WriteString(`<sheet name="` + attrEscape(names[i]) + `" sheetId="` + n + `" r:id="rId` + n + `"/>`)
		rels.WriteString(`<Relationship Id="rId` + n + `" Type="` + nsRelDoc + `/worksheet" Target="worksheets/sheet` + n + `.xml"/>`)
	}
	styleID := "rId" + strconv.Itoa(len(sheets)+1)
	rels.WriteString(`<Relationship Id="` + styleID + `" Type="` + nsRelDoc + `/styles" Target="styles.xml"/></Relationships>`)
	book.WriteString(`</sheets></workbook>`)
	ct.WriteString(`</Types>`)
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", ct.String()},
		{"_rels/.rels", xmlHead + `<Relationships xmlns="` + nsRels + `"><Relationship Id="rId1" Type="` + nsRelDoc + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", book.String()},
		{"xl/_rels/workbook.xml.rels", rels.String()},
		{"xl/styles.xml", styles},
	}
	for _, p := range parts {
		if err := writePart(z, p.name, func(w *bufio.Writer) error { _, err := w.WriteString(p.body); return err }); err != nil {
			return err
		}
	}
	for i, s := range sheets {
		err := writePart(z, "xl/worksheets/sheet"+strconv.Itoa(i+1)+".xml", func(w *bufio.Writer) error { return xlsxSheetXML(w, wb, s, xf) })
		if err != nil {
			return err
		}
	}
	return z.Close()
}

const (
	xmlHead        = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	nsContentTypes = "http://schemas.openxmlformats.org/package/2006/content-types"
	nsRels         = "http://schemas.openxmlformats.org/package/2006/relationships"
	nsMain         = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsRelDoc       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
)

func writePart(z *zip.Writer, name string, fill func(*bufio.Writer) error) error {
	f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	if err := fill(w); err != nil {
		return err
	}
	return w.Flush()
}

// xlsxStyles writes the styles: General first, then one cell format per number format the workbook holds, and the
// index of the cell format of each index of wb.Formats.
func xlsxStyles(wb *Workbook) (string, []int) {
	var fmts, xfs strings.Builder
	xf := make([]int, len(wb.Formats))
	custom := 0
	xfs.WriteString(`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>`)
	count := 1
	for i, code := range wb.Formats {
		if i == 0 || code == "" || code == "General" {
			continue
		}
		var id int
		if rest, ok := strings.CutPrefix(code, builtInMark); ok {
			id, _ = strconv.Atoi(rest)
		} else if b := builtInID(code); b > 0 {
			id = b
		} else {
			id = 164 + custom
			custom++
			fmts.WriteString(`<numFmt numFmtId="` + strconv.Itoa(id) + `" formatCode="` + attrEscape(code) + `"/>`)
		}
		xfs.WriteString(`<xf numFmtId="` + strconv.Itoa(id) + `" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>`)
		xf[i] = count
		count++
	}
	var b strings.Builder
	b.WriteString(xmlHead + `<styleSheet xmlns="` + nsMain + `">`)
	if custom > 0 {
		b.WriteString(`<numFmts count="` + strconv.Itoa(custom) + `">` + fmts.String() + `</numFmts>`)
	}
	b.WriteString(`<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="` + strconv.Itoa(count) + `">` + xfs.String() + `</cellXfs>` +
		`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`)
	return b.String(), xf
}

// builtInID is the ID of a built-in format that does not depend on the language, 0 for none.
func builtInID(code string) int {
	for id, c := range builtIn {
		if c == code && id != 0 {
			return id
		}
	}
	return 0
}

func xlsxSheetXML(w *bufio.Writer, wb *Workbook, s *Sheet, xf []int) error {
	_, _ = w.WriteString(xmlHead + `<worksheet xmlns="` + nsMain + `"><sheetData>`)
	for _, r := range s.Rows {
		n := strconv.Itoa(r.N)
		_, _ = w.WriteString(`<row r="` + n + `">`)
		for _, c := range r.Cells {
			ref := ColName(c.Col) + n
			style := ""
			if c.Format > 0 && c.Format < len(xf) && xf[c.Format] > 0 {
				style = ` s="` + strconv.Itoa(xf[c.Format]) + `"`
			}
			switch c.Kind {
			case Number:
				if _, err := strconv.ParseFloat(c.Value, 64); err == nil {
					_, _ = w.WriteString(`<c r="` + ref + `"` + style + `><v>` + c.Value + `</v></c>`)
					continue
				}
				writeInline(w, ref, c.Value)
			case Bool:
				v := "0"
				if c.Value == "1" || strings.EqualFold(c.Value, "true") {
					v = "1"
				}
				_, _ = w.WriteString(`<c r="` + ref + `" t="b"><v>` + v + `</v></c>`)
			case Uncomputed:
			default:
				writeInline(w, ref, c.Value)
			}
		}
		_, _ = w.WriteString(`</row>`)
	}
	_, err := w.WriteString(`</sheetData></worksheet>`)
	return err
}

func writeInline(w *bufio.Writer, ref, text string) {
	_, _ = w.WriteString(`<c r="` + ref + `" t="inlineStr"><is><t xml:space="preserve">`)
	_ = xml.EscapeText(w, []byte(text))
	_, _ = w.WriteString(`</t></is></c>`)
}

// --- OpenDocument

// WriteODS writes the visible sheets of a workbook as an OpenDocument spreadsheet: texts as strings, booleans, and
// numbers as numbers, a number with a format with the number style of its format code in the language (odsDataStyle),
// the text it shows beside it. A number whose format OpenDocument cannot hold as gridport shows it (a condition, ? among
// the digits, literals between them, a/p, the first letter of a month, a date before 1 March 1900), an error and what
// OpenDocument displayed are written as the text they show. A formula without its result is written as nothing.
func WriteODS(out io.Writer, wb *Workbook, l Lang) error {
	z := zip.NewWriter(out)
	// The mimetype comes first and stored, so a program knows the file by its first bytes: written raw, with its sizes
	// in the local header, no data descriptor and no extra field (ODF 1.3, part 2, 3.3). LibreOffice refuses a package
	// whose mimetype has a data descriptor, as zip.Writer.CreateHeader writes it.
	f, err := z.CreateRaw(&zip.FileHeader{Name: "mimetype", Method: zip.Store, CRC32: crc32.ChecksumIEEE([]byte(TypeODS)),
		CompressedSize64: uint64(len(TypeODS)), UncompressedSize64: uint64(len(TypeODS))})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(f, TypeODS); err != nil {
		return err
	}
	manifest := xmlHead + `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">` +
		`<manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="` + TypeODS + `"/>` +
		`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/></manifest:manifest>`
	if err := writePart(z, "META-INF/manifest.xml", func(w *bufio.Writer) error { _, err := w.WriteString(manifest); return err }); err != nil {
		return err
	}
	sheets := visibleSheets(wb)
	names := sheetNames(sheets)
	styles := odsStyles(wb, sheets, l)
	booleans := odsHasBooleans(sheets)
	err = writePart(z, "content.xml", func(w *bufio.Writer) error {
		_, _ = w.WriteString(xmlHead + `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"` +
			` xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"` +
			` xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"` +
			` xmlns:loext="urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0" office:version="1.3">`)
		if len(styles) > 0 || booleans {
			// The data styles first, then the cell styles that name them, as LibreOffice writes them.
			_, _ = w.WriteString(`<office:automatic-styles>`)
			order := slices.Sorted(maps.Keys(styles))
			for _, i := range order {
				_, _ = w.WriteString(styles[i].xml)
			}
			if booleans {
				// Without a boolean style LibreOffice shows a boolean as 1 or 0.
				_, _ = w.WriteString(`<number:boolean-style style:name="NB"` + odsLanguage(l) + `><number:boolean/></number:boolean-style>`)
			}
			for _, i := range order {
				n := strconv.Itoa(i)
				_, _ = w.WriteString(`<style:style style:name="ce` + n + `" style:family="table-cell" style:data-style-name="N` + n + `"/>`)
			}
			if booleans {
				_, _ = w.WriteString(`<style:style style:name="ceB" style:family="table-cell" style:data-style-name="NB"/>`)
			}
			_, _ = w.WriteString(`</office:automatic-styles>`)
		}
		_, _ = w.WriteString(`<office:body><office:spreadsheet>`)
		for i, s := range sheets {
			odsTable(w, wb, s, names[i], l, styles)
		}
		_, err := w.WriteString(`</office:spreadsheet></office:body></office:document-content>`)
		return err
	})
	if err != nil {
		return err
	}
	return z.Close()
}

func odsHasBooleans(sheets []*Sheet) bool {
	for _, s := range sheets {
		for _, r := range s.Rows {
			for _, c := range r.Cells {
				if c.Kind == Bool {
					return true
				}
			}
		}
	}
	return false
}

// odsStyles are the data styles of the formats the numbers of the sheets use, by the index of the format; a format
// OpenDocument cannot hold is not among them.
func odsStyles(wb *Workbook, sheets []*Sheet, l Lang) map[int]odsStyle {
	out := map[int]odsStyle{}
	tried := map[int]bool{}
	for _, s := range sheets {
		for _, r := range s.Rows {
			for _, c := range r.Cells {
				if c.Kind != Number || c.Format <= 0 || tried[c.Format] {
					continue
				}
				tried[c.Format] = true
				if code := wb.Format(c.Format, l); code != "General" {
					if st, ok := odsDataStyle(code, "N"+strconv.Itoa(c.Format), l); ok {
						out[c.Format] = st
					}
				}
			}
		}
	}
	return out
}

func odsTable(w *bufio.Writer, wb *Workbook, s *Sheet, name string, l Lang, styles map[int]odsStyle) {
	_, _ = w.WriteString(`<table:table table:name="` + attrEscape(name) + `">`)
	next := 1
	for _, r := range s.Rows {
		if r.N > next {
			_, _ = w.WriteString(`<table:table-row table:number-rows-repeated="` + strconv.Itoa(r.N-next) + `"><table:table-cell/></table:table-row>`)
		}
		next = r.N + 1
		_, _ = w.WriteString(`<table:table-row>`)
		col := 1
		for _, c := range r.Cells {
			if c.Col > col {
				_, _ = w.WriteString(`<table:table-cell table:number-columns-repeated="` + strconv.Itoa(c.Col-col) + `"/>`)
			}
			col = c.Col + 1
			odsCellXML(w, wb, c, l, styles)
		}
		_, _ = w.WriteString(`</table:table-row>`)
	}
	if len(s.Rows) == 0 {
		_, _ = w.WriteString(`<table:table-row><table:table-cell/></table:table-row>`)
	}
	_, _ = w.WriteString(`</table:table>`)
}

func odsCellXML(w *bufio.Writer, wb *Workbook, c Cell, l Lang, styles map[int]odsStyle) {
	switch {
	case c.Kind == Uncomputed:
		_, _ = w.WriteString(`<table:table-cell/>`)
		return
	case c.Kind == Number:
		if value, ok := odsValue(wb, c, l, styles); ok {
			_, _ = w.WriteString(`<table:table-cell` + value + `>`)
			odsText(w, wb.Display(c, l))
			_, _ = w.WriteString(`</table:table-cell>`)
			return
		}
	case c.Kind == Bool:
		v := "false"
		if c.Value == "1" || strings.EqualFold(c.Value, "true") {
			v = "true"
		}
		_, _ = w.WriteString(`<table:table-cell table:style-name="ceB" office:value-type="boolean" office:boolean-value="` + v + `">`)
		odsText(w, wb.Display(c, l))
		_, _ = w.WriteString(`</table:table-cell>`)
		return
	}
	text := c.Value
	if c.Kind == Number || c.Kind == Text {
		text = wb.Display(c, l)
	}
	_, _ = w.WriteString(`<table:table-cell office:value-type="string">`)
	odsText(w, text)
	_, _ = w.WriteString(`</table:table-cell>`)
}

// odsValue is the style and the value of a number as attributes of its cell, by the family of its style; ok is false
// for a number that is written as its text.
func odsValue(wb *Workbook, c Cell, l Lang, styles map[int]odsStyle) (string, bool) {
	v, err := strconv.ParseFloat(c.Value, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return "", false
	}
	value := strconv.FormatFloat(v, 'g', -1, 64)
	st, styled := styles[c.Format]
	if !styled {
		if wb.Format(c.Format, l) != "General" {
			return "", false
		}
		return ` office:value-type="float" office:value="` + value + `"`, true
	}
	style := ` table:style-name="ce` + strconv.Itoa(c.Format) + `"`
	switch st.family {
	case "percentage":
		return style + ` office:value-type="percentage" office:value="` + value + `"`, true
	case "date":
		if d, ok := odsDateValue(v, wb.Date1904); ok {
			return style + ` office:value-type="date" office:date-value="` + d + `"`, true
		}
		return "", false
	case "time":
		if d, ok := odsTimeValue(v); ok {
			return style + ` office:value-type="time" office:time-value="` + d + `"`, true
		}
		return "", false
	}
	return style + ` office:value-type="float" office:value="` + value + `"`, true
}

// odsText writes a text as paragraphs, a line each, with its spaces and tabs kept: OpenDocument collapses white space in
// a paragraph unless it is written as text:s and text:tab.
func odsText(w *bufio.Writer, text string) {
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		_, _ = w.WriteString(`<text:p>`)
		spaces := 0
		flush := func(atStart bool) {
			switch {
			case spaces == 0:
			case spaces == 1 && !atStart:
				_, _ = w.WriteString(" ")
			case atStart:
				_, _ = w.WriteString(`<text:s text:c="` + strconv.Itoa(spaces) + `"/>`)
			default:
				_, _ = w.WriteString(` <text:s text:c="` + strconv.Itoa(spaces-1) + `"/>`)
			}
			spaces = 0
		}
		start := true
		for _, r := range line {
			switch r {
			case ' ':
				spaces++
				continue
			case '\t':
				flush(start)
				_, _ = w.WriteString(`<text:tab/>`)
			default:
				flush(start)
				var b [utf8.UTFMax]byte
				_ = xml.EscapeText(w, b[:utf8.EncodeRune(b[:], r)])
			}
			start = false
		}
		if spaces > 0 {
			_, _ = w.WriteString(`<text:s text:c="` + strconv.Itoa(spaces) + `"/>`)
		}
		_, _ = w.WriteString(`</text:p>`)
	}
}

// --- Both

func visibleSheets(wb *Workbook) []*Sheet {
	var out []*Sheet
	for i := range wb.Sheets {
		if !wb.Sheets[i].Hidden {
			out = append(out, &wb.Sheets[i])
		}
	}
	if len(out) == 0 {
		out = append(out, &Sheet{Name: "Sheet1"})
	}
	return out
}

// sheetNames are names Excel takes: at most 31 characters, none of []:*?/\, no apostrophe at either end, and each once
// without regard to case.
func sheetNames(sheets []*Sheet) []string {
	out := make([]string, len(sheets))
	seen := map[string]bool{}
	for i, s := range sheets {
		name := strings.Map(func(r rune) rune {
			if strings.ContainsRune(`[]:*?/\`, r) || r < 0x20 {
				return '_'
			}
			return r
		}, s.Name)
		name = strings.Trim(name, "'")
		if strings.TrimSpace(name) == "" {
			name = "Sheet" + strconv.Itoa(i+1)
		}
		name = clipRunes(name, 31)
		base := name
		for n := 2; seen[strings.ToLower(name)]; n++ {
			suffix := fmt.Sprintf(" (%d)", n)
			name = clipRunes(base, 31-len(suffix)) + suffix
		}
		seen[strings.ToLower(name)] = true
		out[i] = name
	}
	return out
}

func attrEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
