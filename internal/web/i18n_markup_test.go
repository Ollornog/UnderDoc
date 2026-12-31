// SPDX-License-Identifier: MIT

package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	markupTag   = regexp.MustCompile(`</?(?:a|abbr|article|aside|b|blockquote|br|button|caption|code|dd|details|div|dl|dt|em|figcaption|figure|footer|form|h[1-6]|header|hr|i|img|input|label|li|mark|nav|ol|option|p|pre|section|select|small|span|strong|sub|summary|sup|table|tbody|td|textarea|tfoot|th|thead|title|tr|ul)(?:[\s>/]|$)|\b(?:aria-label|title|alt|placeholder)="`)
	markupLabel = regexp.MustCompile(`\b(?:aria-label|title|alt|placeholder)="([^"]*)`)
	markupWord  = regexp.MustCompile(`[A-Za-z]{2,}`)

	markupAttribute = regexp.MustCompile(`\b[a-z][a-z-]*="[^"<>]*"?`)
	markupQuiet     = regexp.MustCompile(`(?s)<(script|style)\b.*?</(script|style)>|&[a-z]+;|%[-+# 0-9.*]*[a-z]`)
)

// Markup with words that stays as it is, by a piece of it, with the reason.
var markupKept = map[string]string{
	"<title>Diagrams</title>": "the title of the sandboxed frame of Mermaid, which nobody sees",
	`data-secret="`:           "the sentinel of internal/markdown, which passwords() replaces with translated marks",
}

func keptMarkup(text string) bool {
	for piece := range markupKept {
		if strings.Contains(text, piece) && (piece != `data-secret="` || strings.HasSuffix(text, "Password not available here</span>")) {
			return true
		}
	}
	return false
}

// wordsIn are the words a piece of HTML shows: its text and its labels. The piece may start or end inside a tag.
func wordsIn(markup string) []string {
	markup = markupQuiet.ReplaceAllString(markup, " ")
	var shown strings.Builder
	// Attributes are not text, also where a piece holds nothing else; the labels among them are read below.
	rest := markupAttribute.ReplaceAllString(markup, " ")
	open, closed := strings.Index(rest, "<"), strings.Index(rest, ">")
	inTag := closed >= 0 && (open < 0 || closed < open)
	for _, c := range rest {
		switch {
		case c == '<':
			inTag = true
		case c == '>':
			inTag = false
			shown.WriteByte(' ')
		case !inTag:
			shown.WriteRune(c)
		}
	}
	for _, m := range markupLabel.FindAllStringSubmatch(markup, -1) {
		shown.WriteString(" " + m[1])
	}
	return markupWord.FindAllString(shown.String(), -1)
}

// joined is a chain of + as one text, what is not written down in it as a space.
func joined(e ast.Expr, parts *[]ast.Expr) string {
	switch e := e.(type) {
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return joined(e.X, parts) + joined(e.Y, parts)
		}
	case *ast.ParenExpr:
		return joined(e.X, parts)
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			s, _ := strconv.Unquote(e.Value)
			return s
		}
	}
	*parts = append(*parts, e)
	return " "
}

// TestNoWordsInTheMarkup: what the server writes into HTML as text or label goes through translate or said, never into
// the markup itself (B-35: the marks of passwords stayed English in the German interface).
func TestNoWordsInTheMarkup(t *testing.T) {
	set := token.NewFileSet()
	seen := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "browsertest" || d.Name() == "searchtest" || d.Name() == "testdata" || d.Name() == "assets" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}
		var visit func(ast.Node) bool
		visit = func(n ast.Node) bool {
			switch n.(type) {
			case *ast.BinaryExpr, *ast.BasicLit:
			default:
				return true
			}
			var parts []ast.Expr
			text := joined(n.(ast.Expr), &parts)
			if markupTag.MatchString(text) {
				seen++
				if words := wordsIn(text); len(words) > 0 && !keptMarkup(text) {
					t.Errorf("%s: words in the markup, not translated: %q", set.Position(n.Pos()), words)
				}
			}
			for _, p := range parts {
				if p != n {
					ast.Inspect(p, visit)
				}
			}
			return false
		}
		ast.Inspect(parsed, visit)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen < 20 {
		t.Fatalf("only %d pieces of markup found: the check does not see them", seen)
	}
	for markup, want := range map[string]int{
		`<button data-x="Show">Reveal</button>`: 1,
		`" title="You may not">`:                2,
		`<p>Followed from   in version  .</p>`:  4,
		`<span aria-label="Page %d">`:           1,
		`<span class="badge">`:                  0,
	} {
		if got := wordsIn(markup); len(got) < want || (want == 0 && len(got) > 0) {
			t.Errorf("wordsIn(%q) = %q, want at least %d", markup, got, want)
		}
	}
}
