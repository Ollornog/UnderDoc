// SPDX-License-Identifier: MIT

// Package feeds reads RSS and Atom and fetches feeds for the server (M-26, ADR-40). What comes out is text only: titles,
// summaries without markup, dates and links that are plain http or https addresses, so nothing of a feed loads anything
// in the browser. Every feed is treated as an attack: reading stops at limits of size and count, and a feed that
// declares a document type is refused.
package feeds

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Ollornog/UnderDoc/internal/bookmarks"
)

// The limits of a feed.
const (
	MaxBytes   = 2 << 20 // the answer of the server
	MaxEntries = 200     // the entries kept of one feed, the newest first as the feed lists them
	MaxTitle   = 300     // runes of a title
	MaxSummary = 4000    // runes of a summary
	MaxID      = 500     // bytes of the ID of an entry; a longer one is hashed
)

// ErrNotAFeed is an answer that is no RSS or Atom feed.
var ErrNotAFeed = errors.New("this is not an RSS or Atom feed")

// ErrDocType is a feed that declares a document type, which a feed has no need of and an attack has (entities).
var ErrDocType = errors.New("the feed declares a document type")

// ErrCharset is a feed in a character set this package does not read.
var ErrCharset = errors.New("the feed is in a character set that is not read (UTF-8, UTF-16, ISO-8859-1, Windows-1252)")

// Feed is a feed as read.
type Feed struct {
	Title   string
	Link    string // the site of the feed, a checked http or https address or empty
	Entries []Entry
}

// Entry is one entry of a feed.
type Entry struct {
	ID        string // the guid or id of the feed, else its link, else a hash of title and date; never empty
	Title     string
	Link      string // a checked http or https address or empty
	Summary   string // plain text
	Published time.Time
}

// Parse reads RSS 2.0, RSS 1.0 (RDF) or Atom 1.0. b is the whole answer, at most MaxBytes.
func Parse(b []byte) (Feed, error) {
	if len(b) > MaxBytes {
		return Feed{}, fmt.Errorf("the feed is larger than %d MiB", MaxBytes>>20)
	}
	b, err := toUTF8(b)
	if err != nil {
		return Feed{}, err
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = true
	d.CharsetReader = func(label string, r io.Reader) (io.Reader, error) {
		switch strings.ToLower(label) {
		case "utf-8", "utf8", "us-ascii", "ascii", "iso-8859-1", "latin1", "windows-1252", "cp1252", "utf-16":
			return r, nil // already UTF-8 (toUTF8)
		}
		return nil, ErrCharset
	}
	var f Feed
	var cur *Entry
	var path []string
	var text strings.Builder
	inside := 0 // the depth of a field whose markup (Atom xhtml) is read as its text
	inEntry := func() bool { return cur != nil }
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, ErrCharset) {
				return Feed{}, ErrCharset
			}
			return Feed{}, ErrNotAFeed
		}
		switch t := tok.(type) {
		case xml.Directive:
			if bytes.HasPrefix(bytes.TrimSpace(bytes.ToUpper(t)), []byte("DOCTYPE")) {
				return Feed{}, ErrDocType
			}
		case xml.StartElement:
			name := t.Name.Local
			if len(path) == 0 && name != "rss" && name != "feed" && name != "RDF" {
				return Feed{}, ErrNotAFeed
			}
			if len(path) > 64 {
				return Feed{}, ErrNotAFeed
			}
			path = append(path, name)
			if inside > 0 {
				text.WriteByte(' ')
				continue
			}
			text.Reset()
			switch name {
			case "title", "summary", "content", "description", "encoded":
				inside = len(path)
			}
			switch {
			case name == "item" || name == "entry":
				if len(f.Entries) < MaxEntries {
					f.Entries = append(f.Entries, Entry{})
					cur = &f.Entries[len(f.Entries)-1]
				} else {
					cur = &Entry{} // read and dropped
				}
			case name == "link" && attr(t, "href") != "": // Atom
				rel := attr(t, "rel")
				if rel == "" || rel == "alternate" {
					if u, err := bookmarks.CheckURL(attr(t, "href")); err == nil {
						if inEntry() && cur.Link == "" {
							cur.Link = u
						} else if !inEntry() && f.Link == "" {
							f.Link = u
						}
					}
				}
			}
		case xml.CharData:
			if text.Len() < 512<<10 {
				text.Write(t)
			}
		case xml.EndElement:
			if len(path) == 0 {
				return Feed{}, ErrNotAFeed
			}
			name := path[len(path)-1]
			if inside > 0 && len(path) > inside {
				path = path[:len(path)-1]
				text.WriteByte(' ')
				continue
			}
			inside = 0
			path = path[:len(path)-1]
			value := text.String()
			text.Reset()
			if name == "item" || name == "entry" {
				finish(cur)
				cur = nil
				continue
			}
			if inEntry() {
				switch name {
				case "title":
					cur.Title = cut(plain(value), MaxTitle)
				case "link":
					if cur.Link == "" {
						if u, err := bookmarks.CheckURL(value); err == nil {
							cur.Link = u
						}
					}
				case "guid", "id":
					if cur.ID == "" {
						cur.ID = strings.TrimSpace(value)
					}
				case "description", "summary", "content", "encoded":
					if s := plain(value); cur.Summary == "" || (name != "description" && name != "summary" && len(s) > len(cur.Summary)) {
						cur.Summary = cut(s, MaxSummary)
					}
				case "pubDate", "published", "updated", "date":
					if when := parseDate(value); !when.IsZero() && (cur.Published.IsZero() || name != "updated") {
						cur.Published = when
					}
				}
				continue
			}
			switch name {
			case "title":
				if f.Title == "" && len(path) <= 2 {
					f.Title = cut(plain(value), MaxTitle)
				}
			case "link":
				if f.Link == "" && len(path) <= 2 {
					if u, err := bookmarks.CheckURL(value); err == nil {
						f.Link = u
					}
				}
			}
		}
	}
	if len(path) != 0 {
		return Feed{}, ErrNotAFeed
	}
	return f, nil
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// finish gives an entry an ID and a title.
func finish(e *Entry) {
	if e == nil {
		return
	}
	if e.ID == "" {
		e.ID = e.Link
	}
	if e.ID == "" || len(e.ID) > MaxID {
		h := sha256.Sum256([]byte(e.ID + "\x00" + e.Title + "\x00" + e.Published.Format(time.RFC3339)))
		e.ID = "sha256:" + hex.EncodeToString(h[:])
	}
	if e.Title == "" {
		e.Title = cut(e.Summary, 80)
	}
}

// plain is the text of a value that may hold HTML: tags out (with what scripts and styles hold), entities decoded,
// white space folded. A feed escapes its HTML, so after the XML decoder the markup stands as it was written.
func plain(s string) string {
	var b strings.Builder
	skip := ""
	for len(s) > 0 {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			if skip == "" {
				b.WriteString(s)
			}
			break
		}
		if skip == "" {
			b.WriteString(s[:i])
		}
		s = s[i:]
		j := strings.IndexByte(s, '>')
		if j < 0 {
			break
		}
		tag := strings.ToLower(strings.TrimSpace(s[1:j]))
		s = s[j+1:]
		name := strings.FieldsFunc(tag, func(r rune) bool { return r == ' ' || r == '/' || r == '\t' || r == '\n' })
		n := ""
		if len(name) > 0 {
			n = name[0]
		}
		switch {
		case skip != "" && strings.HasPrefix(tag, "/"+skip):
			skip = ""
		case skip == "" && (n == "script" || n == "style") && !strings.HasSuffix(tag, "/"):
			skip = n
		case skip == "" && (n == "br" || n == "p" || n == "div" || n == "li" || strings.HasPrefix(tag, "/p")):
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(html.UnescapeString(b.String())), " ")
}

func cut(s string, runes int) string {
	if utf8.RuneCountInString(s) <= runes {
		return s
	}
	return string([]rune(s)[:runes-1]) + "…"
}

var dateLayouts = []string{
	time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC3339Nano, "Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST", "2 Jan 2006 15:04:05 -0700", "Mon, 02 Jan 2006 15:04 -0700", "2006-01-02T15:04:05",
	"2006-01-02",
}

func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			if t.Year() < 1970 || t.Year() > 9999 {
				return time.Time{}
			}
			return t.UTC()
		}
	}
	return time.Time{}
}

// toUTF8 turns the bytes of a feed into UTF-8: UTF-16 by its byte order mark, and an XML declaration naming
// ISO-8859-1 or Windows-1252. A byte order mark of UTF-8 is dropped.
func toUTF8(b []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(b, []byte{0xef, 0xbb, 0xbf}):
		b = b[3:]
	case bytes.HasPrefix(b, []byte{0xfe, 0xff}), bytes.HasPrefix(b, []byte{0xff, 0xfe}):
		big := b[0] == 0xfe
		b = b[2:]
		u := make([]uint16, len(b)/2)
		for i := range u {
			if big {
				u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
			} else {
				u[i] = uint16(b[2*i+1])<<8 | uint16(b[2*i])
			}
		}
		return []byte(string(utf16.Decode(u))), nil
	}
	head := strings.ToLower(string(b[:min(len(b), 200)]))
	if i := strings.Index(head, "encoding="); i >= 0 && strings.Contains(head[:i], "<?xml") {
		label := strings.Trim(strings.FieldsFunc(head[i+len("encoding="):], func(r rune) bool { return r == ' ' || r == '?' })[0], `"'`)
		switch label {
		case "iso-8859-1", "latin1", "windows-1252", "cp1252":
			return []byte(decode1252(b)), nil
		case "utf-8", "utf8", "us-ascii", "ascii", "utf-16":
		default:
			return nil, ErrCharset
		}
	}
	if !utf8.Valid(b) {
		return nil, ErrCharset
	}
	return b, nil
}

// win1252 are the characters of Windows-1252 at 0x80 to 0x9f; ISO-8859-1 has control characters there, which no feed
// means, so both are read as Windows-1252.
var win1252 = [32]rune{'€', 0x81, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0x8d, 'Ž', 0x8f,
	0x90, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0x9d, 'ž', 'Ÿ'}

func decode1252(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		switch {
		case c >= 0x80 && c < 0xa0:
			r[i] = win1252[c-0x80]
		default:
			r[i] = rune(c)
		}
	}
	return string(r)
}
