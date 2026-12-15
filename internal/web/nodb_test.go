// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/id"
)

// routePattern finds the literal patterns of the routes where they are registered.
var routePattern = regexp.MustCompile(`"((?:GET|POST|PUT|PATCH|DELETE) /[^"]*)"`)

// routeWildcard is a wildcard of a pattern: {name}, {name...} or {$}.
var routeWildcard = regexp.MustCompile(`\{([a-zA-Z]*|\$)(\.\.\.)?\}`)

// TestEveryRouteWithoutTheDatabase: UnderDoc also runs on the folder source alone, without a database. Every route
// registered then answers, as a signed-in administrator from this application asks it, without a panic and without
// an error of the server: what needs the database says so (501) or is not there (404). The web tools of the sprint
// 2026-12-14 called the database in their gallery without asking whether it was there, and the server dropped the
// connection of the folder page.
func TestEveryRouteWithoutTheDatabase(t *testing.T) {
	s := newSite(t, Options{DevUI: true}, map[string]string{"ops/plain.md": "# plain\n\nText.\n"})
	seen := 0
	for _, file := range []string{"web.go", "sources.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		// An ID of the database's form, and the ID of a folder of the folder source as the workspace names it.
		for _, m := range routePattern.FindAllStringSubmatch(string(source), -1) {
			for _, some := range []string{id.New(), "f:ops"} {
				askWithoutDatabase(t, s, m[1], some)
			}
			seen++
		}
	}
	if seen < 100 {
		t.Fatalf("only %d routes found in the sources, the pattern no longer finds them", seen)
	}
}

// askWithoutDatabase asks one route without the database, with some in place of its IDs.
func askWithoutDatabase(t *testing.T, s *site, pattern, some string) {
	method, target, _ := strings.Cut(pattern, " ")
	target = routeWildcard.ReplaceAllStringFunc(target, func(w string) string {
		switch w {
		case "{$}":
			return ""
		case "{path...}":
			return "ops"
		case "{n}", "{version}":
			return "1"
		}
		return some
	})
	t.Run(pattern+" "+some, func(t *testing.T) {
		defer func() {
			if p := recover(); p != nil {
				t.Errorf("%s %s without a database panics: %v", method, target, p)
			}
		}()
		got := s.send(method, target, "{}", sameSite)
		if got.Code >= http.StatusInternalServerError && got.Code != http.StatusNotImplemented {
			t.Errorf("%s %s without a database: %d %s", method, target, got.Code, lineOf(got.Body.String()))
		}
	})
}

func lineOf(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return fmt.Sprintf("%.200s", line)
}
