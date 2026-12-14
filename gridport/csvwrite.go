// SPDX-License-Identifier: MIT

package gridport

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// WriteCSV writes a grid as CSV. A text that a spreadsheet program would read as a formula (it starts with =, +, -, @,
// a tab or a carriage return) gets an apostrophe in front; a number is written as the plain number it holds, which never
// starts a formula. Every field is quoted: a program that splits at another separator than the comma, as German Excel
// and LibreOffice split at the semicolon, would otherwise start a field, and maybe a formula, inside a text such as
// "x;=1+1". Merged cells are written once, in their first cell, or in their first visible cell when the first is hidden,
// as the grid shows them.
func WriteCSV(w io.Writer, wb *Workbook, s *Sheet, rect Rect) error {
	out := bufio.NewWriter(w)
	// The rectangle is written whole, empty cells too: one far out to the right and down would be billions of them.
	rows, cols := rect.R2-rect.R1+1, rect.C2-rect.C1+1
	for _, n := range s.HiddenRows {
		if n >= rect.R1 && n <= rect.R2 {
			rows--
		}
	}
	for _, c := range s.HiddenCols {
		if c >= rect.C1 && c <= rect.C2 {
			cols--
		}
	}
	if rows*cols > MaxArea {
		return &LimitError{What: "cells in the range written out", Limit: MaxArea}
	}
	cells := map[int][]Cell{}
	for _, r := range s.ShownRows() {
		if r.N >= rect.R1 && r.N <= rect.R2 {
			cells[r.N] = r.Cells
		}
	}
	// Each row is laid out once by column, so a cell is looked up once and not along its row.
	var visibleCols []int
	for c := rect.C1; c <= rect.C2; c++ {
		if !hidden(s.HiddenCols, c) {
			visibleCols = append(visibleCols, c)
		}
	}
	line := make([]*Cell, rect.C2-rect.C1+1)
	record := make([]string, len(visibleCols))
	for r := rect.R1; r <= rect.R2; r++ {
		if hidden(s.HiddenRows, r) {
			continue
		}
		row := cells[r]
		for i := range row {
			if c := row[i].Col; c >= rect.C1 && c <= rect.C2 && line[c-rect.C1] == nil {
				line[c-rect.C1] = &row[i]
			}
		}
		for i, c := range visibleCols {
			record[i] = ""
			if cell := line[c-rect.C1]; cell != nil {
				record[i] = csvField(wb, *cell)
			}
		}
		for i := range row {
			if c := row[i].Col; c >= rect.C1 && c <= rect.C2 {
				line[c-rect.C1] = nil
			}
		}
		for i, field := range record {
			if i > 0 {
				_ = out.WriteByte(',')
			}
			_ = out.WriteByte('"')
			_, _ = out.WriteString(strings.ReplaceAll(field, `"`, `""`))
			_ = out.WriteByte('"')
		}
		if err := out.WriteByte('\n'); err != nil {
			return err
		}
	}
	return out.Flush()
}

func csvField(wb *Workbook, c Cell) string {
	switch c.Kind {
	case Number:
		if f, err := strconv.ParseFloat(c.Value, 64); err == nil {
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
	case Bool:
		return wb.Display(c, English)
	case Uncomputed:
		return ""
	}
	return Defuse(c.Value)
}

// formulaStart are the characters a spreadsheet program may take as the start of a formula: = + - @ and their full-width
// forms, which an East Asian input method writes and a program may read as the narrow ones.
const formulaStart = "=+-@＝＋－＠"

// Defuse puts an apostrophe before a text that a spreadsheet program would read as a formula: one that starts with a
// tab or a carriage return, or whose first character after any white space is one of formulaStart (a program may drop
// the space before it). A plain number, such as -89.90, starts no formula and stays as it is.
func Defuse(text string) string {
	if text == "" {
		return text
	}
	rest := strings.TrimLeftFunc(text, unicode.IsSpace)
	first, _ := utf8.DecodeRuneInString(rest)
	if text[0] != '\t' && text[0] != '\r' && (rest == "" || !strings.ContainsRune(formulaStart, first)) {
		return text
	}
	if _, err := strconv.ParseFloat(text, 64); err == nil {
		return text
	}
	return "'" + text
}
