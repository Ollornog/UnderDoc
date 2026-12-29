// SPDX-License-Identifier: MIT

// Package document holds what a document is, independent of where it appears in the folder tree (ADR-13).
package document

import (
	"regexp"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// ID identifies a document. A stable ID comes from the document itself and survives a move. A path ID only exists until
// the document gets a stable one, so it changes when the file moves.
type ID string

// stableID is what a stable ID holds: ASCII letters and digits, lowercase letters of any language as UTF-8 (ä, ß, é; a
// team wiki uses them, T-22a), dot, dash and underscore, starting with a letter or digit, at most 128 characters. Never a
// slash, a hash or a space, which would split a path or an anchor, and no uppercase letter outside ASCII, so an ID is
// written one way. An ID is read by NFKC (NormalID), so a letter with a combining mark is one character.
var stableID = regexp.MustCompile(`^[A-Za-z0-9\p{Ll}][A-Za-z0-9\p{Ll}._-]{0,127}$`)

// ValidStableID reports whether s can be used as a stable ID as it is written.
func ValidStableID(s string) bool {
	return s == NormalID(s) && stableID.MatchString(s) && MixedScript(s) == ""
}

// NormalID is s as a stable ID is written: composed by NFKC, so that a letter written in full width, as a mathematical
// letter or as a ligature (ａ, 𝐚, ﬁ) is the letter it looks like, and two IDs that look the same are one (review of
// T-22a).
func NormalID(s string) string { return norm.NFKC.String(s) }

// MixedScript names the scripts an ID mixes that hold letters which look alike, "" where it mixes none: Latin with
// Cyrillic or Greek (a Cyrillic а in a Latin word). Such an ID is refused, since it would look like another one.
func MixedScript(s string) string {
	var latin, cyrillic, greek bool
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Latin, r):
			latin = true
		case unicode.Is(unicode.Cyrillic, r):
			cyrillic = true
		case unicode.Is(unicode.Greek, r):
			greek = true
		}
	}
	switch {
	case latin && cyrillic && greek:
		return "Latin, Cyrillic and Greek"
	case latin && cyrillic:
		return "Latin and Cyrillic"
	case latin && greek:
		return "Latin and Greek"
	case cyrillic && greek:
		return "Cyrillic and Greek"
	}
	return ""
}

// PathID returns the ID of a document without a stable ID. The prefix cannot occur in a stable ID.
func PathID(source string) ID { return ID("~" + source) }

// Heading is one entry of a table of contents.
type Heading struct {
	Level  int
	Anchor string
	Text   string
}

// Document is one readable document, already rendered.
type Document struct {
	ID ID
	// Title is the display name.
	Title string
	// Description is one sentence about the document, from its front matter.
	Description string
	// Tags are lower case, without a leading #, unique and in their first order.
	Tags []string
	// Source says where the content came from. In the folder source it is the path inside the folder.
	Source string
	// Stable is true if the ID comes from the document itself.
	Stable   bool
	Modified time.Time
	// HTML is the rendered and sanitized body.
	HTML string
	// Text is the plain text of the body, on one line.
	Text string
	// StartsWithTitle is true if the body opens with a top-level heading that is the title.
	StartsWithTitle bool
	// Contents lists the main headings of the body.
	Contents []Heading
	// Links are the other documents this one points to, and Backlinks the ones pointing here. Both are unique and sorted.
	Links     []ID
	Backlinks []ID
}
