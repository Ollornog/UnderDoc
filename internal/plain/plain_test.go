// SPDX-License-Identifier: MIT

package plain

import (
	"slices"
	"strings"
	"testing"
)

// The cases of the editor's own tests (web/editor/test/plain.test.mjs), one for one: the API and MCP ask where the editor
// asks, and leave alone what it leaves alone.

func TestALabelAColonOrAnEqualsSignAndOneWord(t *testing.T) {
	for md, want := range map[string]string{
		"Router password: hunter2":     "hunter2",
		"**Password:** hunter2!":       "hunter2!",
		"- WLAN-Passwort = Sommer2026": "Sommer2026",
		"> Kennwort: Tür#42a":          "Tür#42a",
		"PIN: 4711":                    "4711",
		"API key: sk_live_abcdef":      "sk_live_abcdef",
		"Adminpasswort: x9!kLm":        "x9!kLm",
		"Password: `Q8z!r2`":           "Q8z!r2",
		"Token = **abcd1234**":         "abcd1234",
		"Password: _ab12_":             "ab12",
		"**Password: hunter2**":        "hunter2",
		"**Password:** **hunter2**":    "hunter2",
	} {
		if got := Values(md); !slices.Equal(got, []string{want}) {
			t.Errorf("%q: %q, want %q", md, got, want)
		}
	}
}

func TestAMarkAtTheEdgeOfAValueIsPartOfIt(t *testing.T) {
	for md, want := range map[string]string{
		"Router password: pw-Xy7_": "pw-Xy7_",
		"Password: hunt2__":        "hunt2__",
		"Password: hunt2*":         "hunt2*",
		"Password: _abc12":         "_abc12",
		"**Password:** hunter2_":   "hunter2_",
		"| Password | hunter2_ |":  "hunter2_",
	} {
		if got := Values(md); !slices.Equal(got, []string{want}) {
			t.Errorf("%q: %q, want %q", md, got, want)
		}
	}
}

func TestThePositionsNameTheValue(t *testing.T) {
	md := "Intro\n\nRouter password: hunter2\nend"
	found := Find(md)
	if len(found) != 1 || string([]rune(md)[found[0].From:found[0].To]) != "hunter2" {
		t.Errorf("found %+v", found)
	}
	md = "Ä\nKennwort: Tür#42a"
	if found := Find(md); len(found) != 1 || string([]rune(md)[found[0].From:found[0].To]) != "Tür#42a" {
		t.Errorf("found after an umlaut %+v", found)
	}
}

func TestARowOfATable(t *testing.T) {
	md := "| Device | Password |\n|---|---|\n| Router | x |\n\n| Password | hunter2 |\n| User | anna |"
	if got := Values(md); !slices.Equal(got, []string{"hunter2"}) {
		t.Errorf("%q", got)
	}
}

// T-84: a column headed by a label, as an import reads a table, and a label and its value within a cell. The row of
// heads names columns: a head after a head with a label is no value.
func TestAColumnOfATable(t *testing.T) {
	for md, want := range map[string][]string{
		"| Device | Password |\n|---|---|\n| Router | hunter2 |\n| Switch | `Q8z!r2` |":        {"hunter2", "Q8z!r2"},
		"| Password | Notes | Owner |\n| :--- | ---: | --- |\n| hunter2 | the router | anna |": {"hunter2"},
		"| Device | Password |\n| Router | hunter2 |":                                          nil,
		"| Device | Password |\n|---|---|\n| Router | x |\n\n| Switch | hunter2 |":             nil,
		"| Device | Password |\n|---|---|\n| Router | *** |\n| Switch | n/a |":                 nil,
		"| Device | Password |\n|---|---|\ntext\n| Switch | hunter2 |":                         nil,
		"| Router | pw: hunter2 |":                                            {"hunter2"},
		"| Device | Note |\n|---|---|\n| Router | Kennwort = Tür#42a |":       {"Tür#42a"},
		"| Device | Password |\n|---|---|\n| Router | see the vault |":        nil,
		"| Device | Password |\n|---|---|\n| Router | pw: hunter2 |":          {"hunter2"},
		"| Key | Value |\n|---|---|\n| Password | hunter2 |\n| User | anna |": {"hunter2"},
	} {
		if got := Values(md); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", md, got, want)
		}
	}
}

// The heads of a table of two columns may be a key and its value where the first names a password (review of T-84):
// the second head counts as a value, and the first heads its column all the same. Both readings at once: no password is
// missed, in the heads or in the column, for a hint too many ("Notes", "User"). With more columns the heads name columns.
func TestTheHeadsOfTwoColumnsAreAlsoAPair(t *testing.T) {
	for md, want := range map[string][]string{
		"| Password | hunter2SECRET |\n|---|---|":                                {"hunter2SECRET"},
		"| Password | hunter2SECRET |\n|---|---|\n| x7Kq9z | a |":                {"hunter2SECRET", "x7Kq9z"},
		"| Password | Notes |\n|---|---|\n| hunter2 | the router |":              {"Notes", "hunter2"},
		"| Password | hunter2SECRET |\n|---|---|\n| User | admin |":              {"hunter2SECRET", "User"},
		"| Password | |\n|---|---|\n| hunter2 | |":                               {"hunter2"},
		"| Password | hunter2SECRET | Note |\n|---|---|---|\n| x7Kq9z | a | b |": {"x7Kq9z"},
		"| Device | Password |\n|---|---|\n| Router | hunter2 |":                 {"hunter2"},
		"| Device | hunter2SECRET |\n|---|---|":                                  nil,
	} {
		if got := Values(md); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", md, got, want)
		}
	}
	if !PairHead([]string{"Password", "hunter2"}) || PairHead([]string{"Password", " "}) || PairHead([]string{"Device", "Password"}) ||
		PairHead([]string{"Password", "a", "b"}) {
		t.Error("PairHead")
	}
}

// Cell is the rule of Find for a cell of a table, for an import that reads cells: what Find finds in a table written
// from cells, Cell finds in those cells, cell by cell (T-84).
func TestACellAsFindReadsIt(t *testing.T) {
	texts := []string{"Password", "PIN", "Notes", "Device", "hunter2", "pw: Sommer2026", "***", "the router", "x", "", "Token = abcd1234", "`Q8z!r2`"}
	rng := 0
	next := func() string { rng = (rng*1103515245 + 12345) & 0x7fffffff; return texts[rng%len(texts)] }
	for round := 0; round < 400; round++ {
		rows, cols := 2+round%3, 1+round%4
		grid := make([][]string, rows)
		var md strings.Builder
		var want []string
		for r := range grid {
			grid[r] = make([]string, cols)
			for c := range grid[r] {
				grid[r][c] = next()
			}
			md.WriteString("| " + strings.Join(grid[r], " | ") + " |\n")
			if r == 0 {
				md.WriteString(strings.Repeat("|---", cols) + "|\n")
			}
			pair := PairHead(grid[0])
			for c, text := range grid[r] {
				left, head := "", ""
				if r > 0 {
					head = grid[0][c]
				}
				if (r > 0 || pair) && c > 0 {
					left = grid[r][c-1]
				}
				for _, v := range Cell(text, left, head) {
					if !v.Partial {
						want = append(want, v.Value)
					}
				}
			}
		}
		if got := Values(md.String()); !slices.Equal(got, want) {
			t.Fatalf("%q: Find %q, Cell %q", md.String(), got, want)
		}
	}
}

func TestNothingInCodeOrComments(t *testing.T) {
	for _, md := range []string{
		"```ini\npassword = hunter2\n```",
		"~~~\nPassword: hunter2\n~~~",
		"    password: hunter2",
		"\tpassword: hunter2",
		"Run `mysql --password=hunter2` once.",
		"`password: hunter2`",
		"<!-- password: hunter2 -->",
		"<!--\npassword: hunter2\n-->",
		"```\n```not closed\npassword: hunter2\n```",
	} {
		if got := Values(md); len(got) != 0 {
			t.Errorf("%q: %q", md, got)
		}
	}
}

func TestCommentsOverSeveralLines(t *testing.T) {
	for _, md := range []string{
		"<!--\nline one\npassword: hunter2\nline three\n-->",
		"text <!-- open\npassword: hunter2\n-->",
		"<!-- a --> <!-- b\npassword: hunter2\n--> <!-- c -->",
		"<!--\n\tpassword: hunter2\n-->",
		// An unclosed comment hides everything after it, as in a renderer.
		"<!--\npassword: hunter2",
	} {
		if got := Values(md); len(got) != 0 {
			t.Errorf("%q: %q", md, got)
		}
	}
	for _, md := range []string{"<!--\nnote\n--> password: hunter2", "<!-- a\nb -->\npassword: hunter2", "<!-- a --> password: hunter2 <!-- b -->"} {
		if got := Values(md); !slices.Equal(got, []string{"hunter2"}) {
			t.Errorf("%q: %q", md, got)
		}
	}
}

func TestPlaceholdersSentencesReferencesAndLinksAreNoValues(t *testing.T) {
	for _, md := range []string{
		"Password: ***", "Password: …", "Password: xxxx", "Password: <password>", "Password: {{password}}", "Password: n/a",
		"Password: none", "Password: ask Bob", "Password: siehe unten", `Password: ::secret{id="7k2m9q4x1c"}`,
		"Password: https://vault.example.org/item", "Password: [the vault](https://example.org)", "Password: abc",
		"Boarding pass: A1234", "Time: 12:30", "The password: of the router is long", "Passwords are kept in the vault: never here",
	} {
		if got := Values(md); len(got) != 0 {
			t.Errorf("%q: %q", md, got)
		}
	}
}

func TestAValueOfOneToThreeCharactersMayStillBeTyped(t *testing.T) {
	if got := Find("Router password: hu"); len(got) != 1 || got[0].Value != "hu" || !got[0].Partial {
		t.Errorf("%+v", got)
	}
	if got := Find("Router password: ***"); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := Find("Router password: hunter2"); len(got) != 1 || got[0].Partial {
		t.Errorf("%+v", got)
	}
}

func TestLabels(t *testing.T) {
	for key, want := range map[string]bool{"Router password": true, "**Secret**": true, "1. pwd": true, "Topping": false,
		"The long name of the password of the router": false} {
		if IsLabel(key) != want {
			t.Errorf("IsLabel(%q) = %v", key, !want)
		}
	}
}

// What the stored block already holds is not asked about again; what is new is.
func TestOnlyNewValues(t *testing.T) {
	stored := "Router password: hunter2"
	if got := New(stored, stored+"\n\nMore text."); len(got) != 0 {
		t.Errorf("a value already there: %q", got)
	}
	if got := New(stored, stored+"\nPIN: 4711"); !slices.Equal(got, []string{"4711"}) {
		t.Errorf("a new value: %q", got)
	}
	if got := New("", "Router password: hu"); len(got) != 0 {
		t.Errorf("a partial value: %q", got)
	}
}

// Cases beyond the editor's tests, with what plain.js answers for them (node, 2026-12-14): a separator inside inline
// code before the label, an umlaut before the value, an escaped bar in a cell.
func TestTheSameAsTheEditor(t *testing.T) {
	for md, want := range map[string]Value{
		"`a:b` token: abcd1234":     {From: 13, To: 21, Value: "abcd1234"},
		"Kennwort: Tür#42a":         {From: 10, To: 17, Value: "Tür#42a"},
		`| a | Password | x\|y12 |`: {From: 17, To: 23, Value: `x\|y12`},
	} {
		if got := Find(md); len(got) != 1 || got[0] != want {
			t.Errorf("%q: %+v, plain.js %+v", md, got, want)
		}
	}
}
