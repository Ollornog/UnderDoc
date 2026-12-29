// SPDX-License-Identifier: MIT

package bookmarks

import (
	"bufio"
	"errors"
	"fmt"
	"html"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The limits of reading a bookmark file. A file beyond them is refused as a whole, never read in part.
const (
	MaxFileBytes   = 20 << 20 // the file itself
	MaxEntries     = 5000     // folders and bookmarks together (db.MaxExport)
	MaxDepth       = 16       // folders within folders (transfer.DefaultZipLimits.Depth)
	MaxTitle       = 200      // runes of a title; longer ones are cut
	MaxDescription = 4000     // runes of a description; longer ones are cut
	MaxTags        = 32       // tags of one bookmark; more are dropped
	MaxTag         = 64       // runes of one tag; longer ones are dropped
)

// ErrNotBookmarks is a file that is not the bookmark file of a browser.
var ErrNotBookmarks = errors.New("this is not a bookmark file of a browser (the Netscape format, NETSCAPE-Bookmark-file-1)")

// LimitError is a file beyond a limit of reading, as a sentence for a person.
type LimitError struct{ What string }

func (e *LimitError) Error() string { return "the bookmark file holds " + e.What }

// Node is a folder (URL empty) or a bookmark.
type Node struct {
	Title       string
	URL         string
	Description string
	Tags        []string
	Added       time.Time
	Children    []Node
}

// IsFolder tells a folder from a bookmark.
func (n Node) IsFolder() bool { return n.URL == "" }

// Skipped is an entry of a file that did not become a bookmark, with the reason.
type Skipped struct {
	Title  string
	Reason string
}

// Read reads a bookmark file. Folders keep their order and nesting; a bookmark whose address is not a plain http or
// https link (javascript:, place:, data:, file:, one with a password) is left out and named in skipped. Node has no
// place for icons or any attribute but the address, the date added and the tags, so they never come in. Nothing named in the file is loaded.
func Read(r io.Reader) (nodes []Node, skipped []Skipped, err error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxFileBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(b) > MaxFileBytes {
		return nil, nil, &LimitError{"more than 20 MiB"}
	}
	if !utf8.Valid(b) {
		b = []byte(latin1(b))
	}
	text := string(b)
	if !strings.Contains(strings.ToUpper(text[:min(len(text), 4096)]), "NETSCAPE-BOOKMARK-FILE-1") {
		return nil, nil, ErrNotBookmarks
	}
	p := parser{s: bufio.NewReader(strings.NewReader(text))}
	stack := []*frame{{at: -1}}
	pending := -1 // the folder (its place in the open list) whose <DL> comes next
	last := -1    // the last bookmark (its place in the open list), for a <DD> after it
	count := 0
	closeList := func() {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		parent := stack[len(stack)-1]
		if f.at >= 0 {
			parent.nodes[f.at].Children = f.nodes
		} else {
			parent.nodes = append(parent.nodes, f.nodes...) // a list without a heading: into the list around it
		}
	}
	for {
		t, err := p.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		top := stack[len(stack)-1]
		switch t.name {
		case "h3", "a":
			if count++; count > MaxEntries {
				return nil, nil, &LimitError{fmt.Sprintf("more than %d entries", MaxEntries)}
			}
			title, err := p.text(t.name)
			if err != nil {
				return nil, nil, err
			}
			title = cut(title, MaxTitle)
			pending, last = -1, -1
			if t.name == "h3" {
				if title == "" {
					title = UntitledFolder
				}
				top.nodes = append(top.nodes, Node{Title: title, Added: date(t.attrs["add_date"])})
				pending = len(top.nodes) - 1
				continue
			}
			u, err := CheckURL(t.attrs["href"])
			if err != nil {
				skipped = append(skipped, Skipped{Title: title, Reason: err.Error()})
				continue
			}
			if title == "" {
				title = cut(u, MaxTitle)
			}
			top.nodes = append(top.nodes, Node{Title: title, URL: u, Tags: tags(t.attrs["tags"]), Added: date(t.attrs["add_date"])})
			last = len(top.nodes) - 1
		case "dl":
			if len(stack) > MaxDepth {
				return nil, nil, &LimitError{fmt.Sprintf("folders more than %d deep", MaxDepth)}
			}
			if len(stack) == 1 && pending < 0 && !top.opened {
				top.opened = true // the list of the whole file
				continue
			}
			stack = append(stack, &frame{at: pending})
			pending, last = -1, -1
		case "/dl":
			if len(stack) > 1 {
				closeList()
			}
			pending, last = -1, -1
		case "dd":
			d, err := p.textUntilTag()
			if err != nil {
				return nil, nil, err
			}
			if last >= 0 {
				top.nodes[last].Description = cut(d, MaxDescription)
			}
			last = -1
		}
	}
	for len(stack) > 1 { // lists left open at the end are closed as if they were
		closeList()
	}
	return stack[0].nodes, skipped, nil
}

// frame is an open list (<DL>) while reading.
type frame struct {
	at     int  // the place of its folder in the list around it; -1 for a list without a heading
	opened bool // the top: its own <DL> was read
	nodes  []Node
}

type tag struct {
	name  string // lower case; "/dl" for an end tag
	attrs map[string]string
}

// parser is a tokenizer of just what the bookmark file holds: tags with attributes, the text of H3, A and DD.
type parser struct{ s *bufio.Reader }

// next returns the next tag of interest, skipping text, comments and other tags.
func (p *parser) next() (tag, error) {
	for {
		r, _, err := p.s.ReadRune()
		if err != nil {
			return tag{}, err
		}
		if r != '<' {
			continue
		}
		t, err := p.tag()
		if err != nil {
			return tag{}, err
		}
		switch t.name {
		case "h3", "a", "dl", "/dl", "dd":
			return t, nil
		}
	}
}

// tag reads a tag after its '<'.
func (p *parser) tag() (tag, error) {
	var b strings.Builder
	quote := rune(0)
	for {
		r, _, err := p.s.ReadRune()
		if err != nil {
			return tag{}, err
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
		} else if r == '"' || r == '\'' {
			quote = r
		} else if r == '>' {
			break
		}
		if b.Len() > 64<<10 {
			return tag{}, &LimitError{"a tag longer than 64 KiB"}
		}
		b.WriteRune(r)
	}
	return parseTag(b.String()), nil
}

func parseTag(s string) tag {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "!") || strings.HasPrefix(s, "?") {
		return tag{}
	}
	slash := ""
	if strings.HasPrefix(s, "/") {
		slash, s = "/", s[1:]
	}
	end := strings.IndexAny(s, " \t\n\r/")
	name, rest := s, ""
	if end >= 0 {
		name, rest = s[:end], strings.TrimPrefix(s[end:], "/")
	}
	name = slash + name
	t := tag{name: strings.ToLower(name), attrs: map[string]string{}}
	for rest = strings.TrimSpace(rest); rest != ""; rest = strings.TrimSpace(rest) {
		i := strings.IndexAny(rest, "= \t\n\r")
		if i < 0 {
			t.attrs[strings.ToLower(rest)] = ""
			break
		}
		key := strings.ToLower(rest[:i])
		rest = strings.TrimLeft(rest[i:], " \t\n\r")
		if !strings.HasPrefix(rest, "=") {
			t.attrs[key] = ""
			continue
		}
		rest = strings.TrimLeft(rest[1:], " \t\n\r")
		var value string
		if rest != "" && (rest[0] == '"' || rest[0] == '\'') {
			q := rest[0]
			j := strings.IndexByte(rest[1:], q)
			if j < 0 {
				value, rest = rest[1:], ""
			} else {
				value, rest = rest[1:1+j], rest[2+j:]
			}
		} else {
			j := strings.IndexAny(rest, " \t\n\r")
			if j < 0 {
				value, rest = rest, ""
			} else {
				value, rest = rest[:j], rest[j:]
			}
		}
		t.attrs[key] = html.UnescapeString(value)
	}
	return t
}

// text reads the text up to the end tag of name, without the tags within it.
func (p *parser) text(name string) (string, error) {
	var b strings.Builder
	for {
		r, _, err := p.s.ReadRune()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if r == '<' {
			t, err := p.tag()
			if err != nil {
				return "", err
			}
			if t.name == "/"+name {
				break
			}
			continue
		}
		if b.Len() > 64<<10 {
			return "", &LimitError{"a title longer than 64 KiB"}
		}
		b.WriteRune(r)
	}
	return clean(b.String()), nil
}

// textUntilTag reads the text of a <DD> up to the next tag, which stays to be read.
func (p *parser) textUntilTag() (string, error) {
	var b strings.Builder
	for {
		next, err := p.s.Peek(1)
		if err == io.EOF || (err == nil && next[0] == '<') {
			break
		}
		if err != nil {
			return "", err
		}
		r, _, err := p.s.ReadRune()
		if err != nil {
			return "", err
		}
		if b.Len() > 256<<10 {
			return "", &LimitError{"a description longer than 256 KiB"}
		}
		b.WriteRune(r)
	}
	return clean(b.String()), nil
}

// clean turns the text of the file into plain text: entities decoded, control characters dropped, runs of white space
// one space.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, html.UnescapeString(s))
	return strings.Join(strings.Fields(s), " ")
}

// UntitledFolder is the title of a folder the file gives none.
const UntitledFolder = "Untitled folder"

func cut(s string, runes int) string {
	if utf8.RuneCountInString(s) <= runes {
		return s
	}
	return string([]rune(s)[:runes])
}

func tags(s string) []string {
	var out []string
	for _, t := range strings.Split(s, ",") {
		t = strings.TrimSpace(t)
		if t == "" || utf8.RuneCountInString(t) > MaxTag || len(out) == MaxTags {
			continue
		}
		out = append(out, t)
	}
	return out
}

// date reads ADD_DATE, seconds since 1970 (some browsers write microseconds).
func date(s string) time.Time {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	if n > 1e12 { // microseconds (Firefox writes them in places)
		n /= 1e6
	}
	if n > 253402300799 { // after the year 9999
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}
