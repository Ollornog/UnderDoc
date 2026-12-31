// SPDX-License-Identifier: MIT

package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/module"
)

// Words that read the same in both languages and may stand in a template without the table.
var sameInBoth = map[string]bool{"UnderDoc": true}

// TestTheWordsOfThePages checks the pages the server renders (T-179): every text of the templates goes through {{t}}
// and every text the Go code hands them stands in the German table, so none is left English by oversight.
func TestTheWordsOfThePages(t *testing.T) {
	need := map[string]string{} // the English text and where it stands
	inTemplate := regexp.MustCompile(`\bt ("(?:[^"\\]|\\.)*"|` + "`[^`]*`" + `)`)
	action := regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	hidden := regexp.MustCompile(`(?s)<(script|style)\b.*?</(script|style)>|<[^>]*>`)
	attribute := regexp.MustCompile(`\b(aria-label|title|alt)="([^"{]*[A-Za-z][^"{]*)"`)
	names, err := fs.Glob(templateFiles, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if strings.HasSuffix(name, "app.html") {
			continue // the workspace is filled by its scripts, which have tables of their own
		}
		raw, err := fs.ReadFile(templateFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range inTemplate.FindAllStringSubmatch(string(raw), -1) {
			s, err := strconv.Unquote(m[1])
			if err != nil {
				t.Fatalf("%s: %s: %v", name, m[1], err)
			}
			need[s] = name
		}
		bare := action.ReplaceAllString(string(raw), " ")
		for _, m := range attribute.FindAllStringSubmatch(bare, -1) {
			t.Errorf(`%s: %s="%s" is not translated`, name, m[1], m[2])
		}
		for _, word := range regexp.MustCompile(`[A-Za-z]{2,}`).FindAllString(hidden.ReplaceAllString(bare, " "), -1) {
			if !sameInBoth[word] {
				t.Errorf("%s: the word %q stands outside {{t}}", name, word)
			}
		}
	}

	// The messages, the problems and notices and the titles the Go code hands to the pages.
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]bool{"Title": true, "Text": true, "Link": true, "Problem": true, "Notice": true}
	pages := map[string]bool{"message": true, "shareView": true}
	set := token.NewFileSet()
	add := func(e ast.Expr) {
		if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil && s != "" {
				need[s] = set.Position(lit.Pos()).String()
			}
		}
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(set, f.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if name, ok := n.Type.(*ast.Ident); ok && pages[name.Name] {
					for _, el := range n.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok && fields[kv.Key.(*ast.Ident).Name] {
							add(kv.Value)
						}
					}
				}
			case *ast.AssignStmt:
				for i, left := range n.Lhs {
					if sel, ok := left.(*ast.SelectorExpr); ok && len(n.Rhs) > i {
						if base, ok := sel.X.(*ast.Ident); ok && (base.Name == "v" || base.Name == "back") && fields[sel.Sel.Name] {
							add(n.Rhs[i])
						}
					}
				}
			case *ast.CallExpr:
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "said" && len(n.Args) > 1 {
					add(n.Args[1])
				}
				// translate(lang, …) and the short forms of it a renderer keeps as word(…).
				if name, ok := n.Fun.(*ast.Ident); ok && name.Name == "translate" && len(n.Args) > 1 {
					add(n.Args[1])
				}
				if name, ok := n.Fun.(*ast.Ident); ok && name.Name == "word" && len(n.Args) > 0 {
					add(n.Args[0])
				}
			}
			return true
		})
	}
	// The names of the modules and of what they add.
	for _, m := range module.All {
		need[m.Name], need[m.Description] = "module "+m.ID, "module "+m.ID
	}

	for text, where := range need {
		if _, ok := german[text]; !ok {
			t.Errorf("%s: no German for %q", where, text)
		}
	}
}

func TestTheLanguageOfAPage(t *testing.T) {
	for header, want := range map[string]string{
		"": "en", "de": "de", "de-AT,de;q=0.9,en;q=0.8": "de", "en-US,en;q=0.9,de;q=0.8": "en", "fr-FR,de;q=0.5": "de", "fr": "en",
	} {
		if got := asked(header); got != want {
			t.Errorf("asked(%q) = %q, want %q", header, got, want)
		}
	}
	s := newSite(t, Options{}, nil)
	german := s.send(http.MethodGet, "/nothing-here", "", map[string]string{"Accept-Language": "de-DE"}).Body.String()
	if !strings.Contains(german, `<html lang="de">`) || !strings.Contains(german, "Seite nicht gefunden") {
		t.Errorf("the page in German: %.400q", german)
	}
	english := s.send(http.MethodGet, "/nothing-here", "", nil).Body.String()
	if !strings.Contains(english, `<html lang="en">`) || !strings.Contains(english, "Page not found") {
		t.Errorf("the page in English: %.400q", english)
	}
}
