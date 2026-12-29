// SPDX-License-Identifier: MIT

// Package bookmarks reads and writes the bookmark file every browser exports (the Netscape format) and checks the address
// of a bookmark (M-25). It knows nothing of the database: a file becomes a tree of Nodes, and a tree becomes a file.
// Every file is treated as an attack: reading stops at limits of size, count and depth, and an address that is not a
// plain http or https link never comes out of it.
package bookmarks

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
)

// MaxURL is the longest address a bookmark keeps, in bytes.
const MaxURL = 4096

// The reasons an address is refused, as sentences for a person.
var (
	ErrEmptyURL  = errors.New("the address is empty")
	ErrLongURL   = errors.New("the address is longer than 4096 characters")
	ErrScheme    = errors.New("only http and https addresses can be bookmarks")
	ErrNoHost    = errors.New("the address names no host")
	ErrUserInURL = errors.New("the address holds a user name or password; leave them out")
	ErrBadURL    = errors.New("the address is not a valid link")
)

// CheckURL returns the address of a bookmark as it is kept, or why it cannot be one: only http and https, with a host,
// without a user name or password, without spaces or control characters. Scheme and host come out in lower case; the
// rest stays as written. It runs wherever an address comes in (create, change, import, restore) and again before a
// link is drawn, so a `javascript:`, `data:`, `file:` or `place:` address never reaches the page.
func CheckURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "", ErrEmptyURL
	case len(s) > MaxURL:
		return "", ErrLongURL
	case strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }):
		return "", ErrBadURL
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", ErrBadURL
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrScheme
	}
	if u.Opaque != "" {
		return "", ErrBadURL
	}
	if u.User != nil {
		return "", ErrUserInURL
	}
	if u.Hostname() == "" {
		return "", ErrNoHost
	}
	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	return u.String(), nil
}

// SameURL tells whether two checked addresses name the same link for skipping on import: equal but for a slash at the
// end of the path and the fragment.
func SameURL(a, b string) bool { return Key(a) == Key(b) }

// Key is what SameURL compares: a checked address without its fragment and a slash at the end.
func Key(s string) string {
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, "/")
}
