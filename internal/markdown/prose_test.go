// SPDX-License-Identifier: MIT

package markdown

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// TestProse (T-217): what is left of a text is its running words: no code, no HTML, no address of a link, no formula.
// x marks a word that stays, y one that goes.
func TestProse(t *testing.T) {
	for name, source := range map[string]string{
		"a paragraph":        "x_one x_two@example.com @\"x_three\"",
		"headings and cells": "# x_head\n\n| x_cell |\n|---|\n| x_other |",
		"lists and quotes":   "- x_item\n\n> x_quote **x_bold**",
		"the text of a link": "[x_text](https://example.com/y_path?to=y_query \"y_title\") <https://example.com/y_auto> https://example.com/y_bare",
		"an image":           "![x_alt](y_picture.png)",
		"code":               "`y_span` ``y_two`` x_after\n\n    y_indented",
		"a fence":            "```y_language y_info\ny_code\n```\n\n~~~ y_info\ny_code\n~~~\n\nx_after",
		"a block of HTML":    "<pre>\ny_pre\n</pre>\n\n<code>\ny_code\n</code>\n\nx_after",
		"inline code tags":   "x_before <code>y_in</code> x_between <pre class=\"a\">y_pre</pre> x_after <kbd>x_kbd</kbd> <codex>x_other</codex>",
		"an open code tag":   "a <code>y_rest\n\nx_next paragraph",
		"an HTML comment":    "x_before <!-- y_note --> x_after\n\n<!--\ny_block\n-->",
		"an attribute":       "x_before <a title=\"y_title\">x_link</a>",
		"a formula":          "x_before $y_a + y_b$ x_after",
		"a formula block":    "$$\ny_sum\n$$\n\nx_after $$y_one$$ x_end",
		"prices":             "it is $5 for x_bob and $6 for x_carl",
		"a dollar alone":     "$ x_one $ x_two\\$ x_three$",
		"dollars in code":    "`$` x_between `$`",
		"two lines":          "costs $x_open\nx_next$ line",
		"a bare address":     "see www.example.com/y_www and HTTP://example.com/?to=@y_caps x_after",
	} {
		got := Prose(source)
		if len(got) != len(source) || strings.Count(got, "\n") != strings.Count(source, "\n") {
			t.Errorf("%s: %q keeps neither length nor lines of %q", name, got, source)
			continue
		}
		var kept, want []string
		for _, mark := range []string{"x_", "y_"} {
			for at := 0; ; {
				i := strings.Index(source[at:], mark)
				if i < 0 {
					break
				}
				at += i
				end := at + 2
				for end < len(source) && source[end] >= 'a' && source[end] <= 'z' {
					end++
				}
				if mark == "x_" {
					want = append(want, source[at:end])
				}
				if got[at:end] == source[at:end] {
					kept = append(kept, source[at:end])
				}
				at = end
			}
		}
		if !slices.Equal(kept, want) {
			t.Errorf("%s: kept %q, want %q", name, kept, want)
		}
	}
}

// TestProseOfManyDollars: a text of a megabyte of dollars that never close is read once.
func TestProseOfManyDollars(t *testing.T) {
	start := time.Now()
	for _, source := range []string{strings.Repeat("$1 ", 300_000), strings.Repeat("$$ a ", 200_000) + "$$", strings.Repeat("a$b ", 250_000)} {
		Prose(source)
	}
	if spent := time.Since(start); spent > 30*time.Second {
		t.Errorf("reading took %v", spent)
	}
}
