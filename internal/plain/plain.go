// SPDX-License-Identifier: MIT

// Package plain finds passwords typed as text (ADR-7, 2026-11-20): `Router password: hunter2` in a page instead of a
// password of the page. It is the rule of the editor (web/editor/src/plain.js), line for line, for the ways that write
// without it: the API, MCP and an import (T-49). Its tests are those of the editor.
package plain

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	// label: the last words of a label that names a password: password, passwort and kennwort also at the end of a word
	// (adminpasswort), the others as words of their own.
	label = regexp.MustCompile(`(?:password|passwort|kennwort|(?:^|[\s_-])(?:passphrase|pwd?|pin|secret|geheimnis|token|api[\s_-]?key))$`)
	// placeholder: what stands in for a value instead of being one.
	placeholder = regexp.MustCompile(`(?i)^(?:\*+|•+|\.{2,}|…+|x{3,}|-+|_+|\?+|n/?a|none|keine?s?|tbd|todo|redacted|hidden|changeme|<[^>]*>|\{\{.*\}\}|\[.*\]|\(.*\))$`)
	fence       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	listMarks   = regexp.MustCompile(`^\s*(?:(?:[-*+]|\d+[.)])\s+|>\s*)*`)
	inlineCode  = regexp.MustCompile("`[^`\n]*`")
	indented    = regexp.MustCompile(`^(?: {4}|\t)`)
	tableRow    = regexp.MustCompile(`^\s*\|`)
	// delimiter: the row under the head of a table, `|---|:---:|`.
	delimiter = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$`)
)

// Value is a value that looks like a password typed as text. From and To are its place in the text, in characters
// (runes); Partial marks a value of 1 to 3 characters, too short to ask about, which may still be being typed.
type Value struct {
	From, To int
	Value    string
	Partial  bool
}

// blank keeps the length of a text, in runes, and puts spaces in place of what is not to be looked at.
func blank(s []rune) []rune {
	out := make([]rune, len(s))
	for i, r := range s {
		if r == '\n' {
			out[i] = r
		} else {
			out[i] = ' '
		}
	}
	return out
}

// IsLabel tells whether a key, as it stands before `:` or `=` or in a cell of a table, names a password: at most four
// words and 40 characters, without the marks of Markdown around it.
func IsLabel(key string) bool {
	k := strings.ToLower(strings.TrimSpace(strings.NewReplacer("*", "", "_", "", "~", "").Replace(listMarks.ReplaceAllString(key, ""))))
	if k == "" || len([]rune(k)) > 40 || len(strings.Fields(k)) > 4 {
		return false
	}
	return label.MatchString(k)
}

func emphasis(r rune) bool { return r == '*' || r == '_' }

// valueAt finds the value that follows a label in text from start on: one word of 4 to 200 characters, maybe in bold or
// in inline code. ok is false where there is none.
//
// The marks of emphasis (* and _) around the value are dropped only when they are Markdown: the end of a bold label
// before a space (`**Password:** x`), a pair around the value (`**x**`), or the close of a bold that opened before the
// label (`**Password: x**`). Any other * or _ belongs to the value: `hunter2_` keeps its last character.
func valueAt(text []rune, start, end int) (from, to int, partial, ok bool) {
	from = start
	for {
		for from < end && unicode.IsSpace(text[from]) {
			from++
		}
		run := 0
		for from+run < end && emphasis(text[from+run]) {
			run++
		}
		if run == 0 || from+run >= end || !unicode.IsSpace(text[from+run]) {
			break
		}
		from += run
	}
	to = end
	for to > from && unicode.IsSpace(text[to-1]) {
		to--
	}
	for to-from > 1 && emphasis(text[from]) && text[to-1] == text[from] {
		from++
		to--
	}
	if from < to && !emphasis(text[from]) {
		run := 0
		for to-run > from && emphasis(text[to-1-run]) {
			run++
		}
		if run > 0 && strings.Count(string(text[:start]), string(text[to-run:to]))%2 == 1 {
			to -= run
		}
	}
	if from < len(text) && text[from] == '`' {
		close := -1
		for k := from + 1; k < len(text); k++ {
			if text[k] == '`' {
				close = k
				break
			}
		}
		if close < 0 || close+1 != to {
			return 0, 0, false, false
		}
		from++
		to--
	}
	if from >= to {
		return 0, 0, false, false
	}
	value := string(text[from:to])
	if to-from > 200 || strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || r == '`' }) {
		return 0, 0, false, false
	}
	if placeholder.MatchString(value) || strings.HasPrefix(value, "::secret{") || strings.Contains(value, "://") || strings.HasPrefix(value, "[") {
		return 0, 0, false, false
	}
	return from, to, to-from < 4, true
}

// inCell finds the value in a cell of a table, from start to end of text (T-84): the whole cell where the cell to its
// left (left) or the head of its column (head) names a password, else a label and its value within the cell. code is
// text with inline code and comments blanked, where labels are looked for.
func inCell(text, code []rune, start, end int, left, head bool) (from, to int, partial, ok bool) {
	if left || head {
		if from, to, partial, ok = valueAt(text, start, end); ok {
			return from, to, partial, ok
		}
	}
	for k := start; k < end; k++ {
		if code[k] == ':' || code[k] == '=' {
			if k == start || !IsLabel(string(code[start:k])) {
				return 0, 0, false, false
			}
			return valueAt(text, k+1, end)
		}
	}
	return 0, 0, false, false
}

// PairHead tells whether the row of heads of a table may itself be a key and its value (review of T-84): a table of
// exactly two columns whose first head names a password and whose second is not empty, as `| Password | hunter2 |`
// over a delimiter. Its second head then counts as a value after a cell with a label, and the first still heads its
// column: both readings at once, so no password is missed for the price of a hint too many (`| Password | Notes |`).
func PairHead(heads []string) bool {
	return len(heads) == 2 && IsLabel(heads[0]) && strings.TrimSpace(heads[1]) != ""
}

// Cell finds the values that look like passwords typed as text in a cell of a table, by the rule Find has for a cell
// of a table in Markdown (T-84): the whole cell where the cell to its left or the head of its column names a password
// (as `| Password | hunter2 |`, or `hunter2` under a head Password), else `label: value` within the cell. An import
// calls it for each cell it reads, with left and head empty where there is none (head empty for the row of heads, and
// left the first head for the second where the heads are a PairHead).
func Cell(text, left, head string) []Value {
	runes := []rune(text)
	from, to, partial, ok := inCell(runes, runes, 0, len(runes), left != "" && IsLabel(left), head != "" && IsLabel(head))
	if !ok {
		return nil
	}
	return []Value{{From: from, To: to, Value: string(runes[from:to]), Partial: partial}}
}

// Find lists the values in md that look like passwords typed as text. Fenced and indented code and HTML comments are
// never looked at, nor a label in inline code; a value in inline code after a label outside it counts.
func Find(md string) []Value {
	var out []Value
	var open []rune // the fence of the code block the line is in
	comment := false
	pos := 0
	lines := strings.Split(md, "\n")
	// heads tells, in the rows of a table under its head, which columns are headed by a label; table whether the line
	// before was a row of a table.
	var heads []bool
	table := false
	for n, text := range lines {
		line := []rune(text)
		at := pos
		pos += len(line) + 1
		before := table
		table = false
		if !before {
			heads = nil
		}
		f := fence.FindStringSubmatch(text)
		if open != nil {
			if f != nil {
				mark := []rune(f[1])
				if mark[0] == open[0] && len(mark) >= len(open) && strings.TrimSpace(text[len(f[0]):]) == "" {
					open = nil
				}
			}
			continue
		}
		if f != nil {
			open = []rune(f[1])
			continue
		}
		// The rest of a line after the end of a comment is read like any other text.
		rest := line
		if comment {
			end := strings.Index(text, "-->")
			if end < 0 {
				continue
			}
			comment = false
			end = len([]rune(text[:end])) + 3
			rest = append(blank(line[:end]), line[end:]...)
		} else if indented.MatchString(text) {
			continue
		}
		// Comments and inline code keep their length but are not read: no label hides in them.
		seen := append([]rune(nil), rest...)
		for {
			open := index(seen, "<!--", 0)
			if open < 0 {
				break
			}
			end := index(seen, "-->", open+4)
			if end < 0 {
				// Still open at the end of the line: the next lines belong to the comment.
				comment = true
				copy(seen[open:], blank(seen[open:]))
				break
			}
			copy(seen[open:end+3], blank(seen[open:end+3]))
		}
		code := []rune(inlineCode.ReplaceAllStringFunc(string(seen), func(s string) string { return string(blank([]rune(s))) }))
		found := func(from, to int, partial, ok bool) {
			if ok {
				out = append(out, Value{From: at + from, To: at + to, Value: string(line[from:to]), Partial: partial})
			}
		}
		if tableRow.MatchString(string(code)) {
			// A row of a table (T-84, as Cell): a cell after a cell with a label, a cell under a head with a label, or a
			// label and its value within a cell. The row of heads (the first, with the delimiter under it) is read only
			// for labels within its cells, as heads name columns, not values; but the second of two heads after one
			// with a label is a value as well (PairHead), and the first heads its column all the same.
			table = true
			if delimiter.MatchString(string(code)) {
				continue
			}
			var cells [][2]int
			start := index(code, "|", 0) + 1
			for k := start; k <= len(code); k++ {
				if k == len(code) || code[k] == '|' && code[k-1] != '\\' {
					cells = append(cells, [2]int{start, k})
					start = k + 1
				}
			}
			head := !before && n+1 < len(lines) && delimiter.MatchString(lines[n+1])
			texts := make([]string, 0, len(cells))
			for c, cell := range cells {
				// The empty cell after a closing bar is none.
				if c < len(cells)-1 || strings.TrimSpace(string(code[cell[0]:cell[1]])) != "" {
					texts = append(texts, string(code[cell[0]:cell[1]]))
				}
			}
			pair := head && PairHead(texts)
			for c, cell := range cells {
				label := func(c int) bool { return IsLabel(string(code[cells[c][0]:cells[c][1]])) }
				left := (!head || pair) && c > 0 && label(c-1)
				under := !head && c < len(heads) && heads[c]
				found(inCell(seen, code, cell[0], cell[1], left, under))
			}
			if head {
				heads = make([]bool, len(cells))
				for c := range cells {
					heads[c] = IsLabel(string(code[cells[c][0]:cells[c][1]]))
				}
			}
			continue
		}
		sep := -1
		for k, r := range code {
			if r == ':' || r == '=' {
				sep = k
				break
			}
		}
		if sep <= 0 || !IsLabel(string(code[:sep])) {
			continue
		}
		found(valueAt(seen, sep+1, len(seen)))
	}
	return out
}

// index is strings.Index on runes, from a place on.
func index(s []rune, sub string, from int) int {
	if from > len(s) {
		return -1
	}
	i := strings.Index(string(s[from:]), sub)
	if i < 0 {
		return -1
	}
	return from + len([]rune(string(s[from:])[:i]))
}

// Values lists the values of md that look like passwords typed as text and are whole (not Partial).
func Values(md string) []string {
	var out []string
	for _, v := range Find(md) {
		if !v.Partial {
			out = append(out, v.Value)
		}
	}
	return out
}

// New lists the whole values of md that look like passwords typed as text and are not in stored, the text the block held
// before: the editor asks about those only, so a value already there is not asked about again.
func New(stored, md string) []string {
	known := map[string]bool{}
	for _, v := range Find(stored) {
		known[v.Value] = true
	}
	var out []string
	for _, v := range Values(md) {
		if !known[v] {
			out = append(out, v)
		}
	}
	return out
}
