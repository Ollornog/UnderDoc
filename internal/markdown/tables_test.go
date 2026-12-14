// SPDX-License-Identifier: MIT

package markdown

import (
	"fmt"
	"testing"
)

// TestTablesGiveTheirText: a table of a block leaves as rows of plain text (ADR-37): marks and links give their text, an
// escaped bar stays in its cell, a password gives PasswordCell and never its reference, an inline embedding what the
// reader may read of it, raw HTML nothing. Text outside tables is not a table.
func TestTablesGiveTheirText(t *testing.T) {
	src := "Intro | not a table\n\n" +
		"| Name | Note |\n|---|---|\n" +
		"| **Router** | [the plan](https://example.org/plan) and `code` |\n" +
		"| a \\| b &amp; `c \\| d` | ::secret{id=\"7k2m9q4x1c\"} |\n" +
		"| <b>raw</b> x | :embed{ref=\"8p3n5v2w6h#b2.t1\"} |\n\n" +
		"| One |\n|---|\n| 1 |\n"
	var asked []string
	got := Tables(src, func(ref string) string { asked = append(asked, ref); return "part " + ref })
	want := "[[[Name Note] [Router the plan and code] [a | b & c | d (password)] [raw x part 8p3n5v2w6h#b2.t1]] [[One] [1]]]"
	if fmt.Sprint(got) != want {
		t.Errorf("tables:\n%v\nwant\n%s", got, want)
	}
	if fmt.Sprint(asked) != "[8p3n5v2w6h#b2.t1]" {
		t.Errorf("parts asked for: %v", asked)
	}
	for _, row := range got[0] {
		for _, cell := range row {
			if SecretRef.MatchString(cell) {
				t.Errorf("a password's reference left: %q", cell)
			}
		}
	}
	if got := Tables("no table here\n\n- a list\n", nil); len(got) != 0 {
		t.Errorf("tables in a text without one: %v", got)
	}
}
