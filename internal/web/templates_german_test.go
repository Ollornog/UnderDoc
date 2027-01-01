// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestEveryTemplateBlockHasItsGerman: each block of UnderDoc's templates has German Markdown of the same shape (T-203).
func TestEveryTemplateBlockHasItsGerman(t *testing.T) {
	// The marks of Markdown: what starts a line, and the emphasis, code and table marks in it.
	marks := regexp.MustCompile(`(?m)^(#+ |- \[ \] |- |\d+\. )|\*\*|\||` + "`[^`]*`" + `|[ \n]+$`)
	blocks := 0
	for _, tpl := range db.BuiltInTemplates {
		for _, en := range tpl.Blocks {
			blocks++
			de := translate("de", en)
			if de == en {
				t.Errorf("%s: no German for %q", tpl.ID, en)
				continue
			}
			if want, got := marks.FindAllString(en, -1), marks.FindAllString(de, -1); !slices.Equal(want, got) {
				t.Errorf("%s: %q has %q, its German %q", tpl.ID, en, want, got)
			}
			if translate("en", en) != en {
				t.Errorf("%s: English is not the source: %q", tpl.ID, en)
			}
		}
	}
	if blocks != len(germanTemplates) {
		t.Errorf("%d blocks, %d pairs: a pair nothing says", blocks, len(germanTemplates))
	}
}

// TestAPageFromATemplateSpeaksTheLanguageOfTheAccount: the blocks of UnderDoc's templates are written in the language
// the account chose, else the one the browser asks for; the list of templates stays English (T-203).
func TestAPageFromATemplateSpeaksTheLanguageOfTheAccount(t *testing.T) {
	s := withDatabase(t)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	headings := map[string]map[string]string{
		"builtin:meeting":  {"en": "## Agenda", "de": "## Tagesordnung"},
		"builtin:howto":    {"en": "## Before you start", "de": "## Bevor du anfängst"},
		"builtin:runbook":  {"en": "## When to use this", "de": "## Wann das gilt"},
		"builtin:decision": {"en": "## Consequences", "de": "## Folgen"},
		"builtin:rules":    {"en": "## Who reads what", "de": "## Wer was liest"},
	}
	if len(headings) != len(db.BuiltInTemplates) {
		t.Fatalf("%d templates, %d checked", len(db.BuiltInTemplates), len(headings))
	}
	written := func(template string, headers map[string]string) string {
		t.Helper()
		res := s.send(http.MethodPost, "/api/pages", `{"title":"x","parent":"`+team.ID+`","template":"`+template+`"}`, headers)
		var all strings.Builder
		for _, b := range decode[apiDocument](t, s.get("/api/doc/"+decode[apiNode](t, res).ID)).Blocks {
			all.WriteString(b.Markdown + "\n")
		}
		return all.String()
	}
	check := func(lang string, headers map[string]string) {
		t.Helper()
		for id, want := range headings {
			other := map[string]string{"en": "de", "de": "en"}[lang]
			if got := written(id, headers); !strings.Contains(got, want[lang]+"\n") || strings.Contains(got, want[other]+"\n") {
				t.Errorf("%s in %s: %q", id, lang, got)
			}
		}
	}
	check("en", sameSite)
	check("de", merged2(sameSite, map[string]string{"Accept-Language": "de-DE"}))
	if got := s.send(http.MethodPut, "/api/language", `{"language":"de"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("language: %d %s", got.Code, got.Body.String())
	}
	check("de", sameSite)
	if got := s.get("/api/templates").Body.String(); !strings.Contains(got, "## Agenda") || strings.Contains(got, "## Tagesordnung") {
		t.Errorf("the list of templates of a German account: %s", got)
	}
	// The account's choice goes before what the browser asks for.
	if got := s.send(http.MethodPut, "/api/language", `{"language":"en"}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("language: %d %s", got.Code, got.Body.String())
	}
	check("en", merged2(sameSite, map[string]string{"Accept-Language": "de-DE"}))
}
