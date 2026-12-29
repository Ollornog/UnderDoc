// SPDX-License-Identifier: MIT

package transfer

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// headingAnchors are the anchors of the headings of a page (T-57): UnderDoc's own (`h-…`, markdown.Slug) and those a
// Git wiki links them by, the slugs GitHub gives the headings of a Markdown file.
type headingAnchors struct {
	own    map[string]bool
	github map[string]string
	// back is the first slug of GitHub for each anchor of UnderDoc, for the way out.
	back map[string]string
	// title is GitHub's slug of the heading the import took as the title: a link to it links the page (T-22a).
	title string
}

// embedOnLine is a line of a whole embedding. The page renders the text between such lines on its own (web, render),
// so the numbers of headings with the same text start again after one; the wiki's keys or IDs may still stand in it.
var embedOnLine = regexp.MustCompile(`(?m)^[ \t]*::embed\{ref="[^"\n]*"\}[ \t]*$`)

// anchorsOf reads the headings of the blocks of a page. title is the heading of level 1 the import took as the title
// and left out of the blocks, or "": GitHub still counts it among the headings of the file.
func anchorsOf(title string, blocks []db.Block) headingAnchors {
	h := headingAnchors{own: map[string]bool{}, github: map[string]string{}, back: map[string]string{}}
	seen := map[string]int{}
	if title != "" {
		h.title = h.githubSlug(seen, title)
	}
	for _, b := range blocks {
		for _, piece := range embedOnLine.Split(b.Body, -1) {
			// As the library renders it: a newline in front, so that a block that starts with --- is no front matter.
			for _, p := range markdown.Parse([]byte("\n" + piece)).Outline() {
				if p.Level == 0 || p.Anchor == "" {
					continue
				}
				h.own[p.Anchor] = true
				if slug := h.githubSlug(seen, p.Text); slug != "" {
					if _, taken := h.github[slug]; !taken {
						h.github[slug] = p.Anchor
					}
					if _, taken := h.back[p.Anchor]; !taken {
						h.back[p.Anchor] = slug
					}
				}
			}
		}
	}
	return h
}

// githubSlug is the anchor GitHub gives a heading with this text, as github-slugger makes it: lower case, every letter,
// mark, number, connector such as _ and hyphen kept, each space a hyphen, everything else left out; a slug already given
// gets -1, -2 and so on.
func (h headingAnchors) githubSlug(seen map[string]int, text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r) || unicode.Is(unicode.Pc, r):
			b.WriteRune(r)
		}
	}
	slug := b.String()
	result := slug
	for {
		if _, used := seen[result]; !used {
			break
		}
		seen[slug]++
		result = slug + "-" + strconv.Itoa(seen[slug])
	}
	seen[result] = 0
	return result
}

// resolve is the anchor of UnderDoc for an anchor of a link (without its #): an anchor of UnderDoc as it is, a slug of
// GitHub as the anchor of its heading, also escaped in the address or in other case. The slug of the title, no heading
// in UnderDoc, is "": the page itself. ok is false where no heading has it.
func (h headingAnchors) resolve(anchor string) (string, bool) {
	candidates := []string{anchor}
	if unescaped, err := url.PathUnescape(anchor); err == nil && unescaped != anchor {
		candidates = append(candidates, unescaped)
	}
	for _, a := range candidates {
		if h.own[a] {
			return a, true
		}
		if own, ok := h.github[a]; ok {
			return own, true
		}
		if own, ok := h.github[strings.ToLower(a)]; ok {
			return own, true
		}
		if h.title != "" && strings.ToLower(a) == h.title {
			return "", true
		}
	}
	return "", false
}

// headingOf is the anchor of UnderDoc for the part after # of a link [[page#heading]]: a slug of GitHub or an anchor
// of UnderDoc of a heading of the page, "" for its title, else the anchor a heading with that text gets.
func (h headingAnchors) headingOf(anchor string) string {
	if own, ok := h.resolve(strings.TrimSpace(anchor)); ok {
		return own
	}
	return markdown.Slug(anchor)
}
