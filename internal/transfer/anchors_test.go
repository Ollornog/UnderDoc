// SPDX-License-Identifier: MIT

package transfer

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestGitHubSlugs holds the slugs GitHub gives headings, as github-slugger makes them: punctuation left out, each space a
// hyphen, umlauts, digits, underscores and hyphens kept, a slug given again numbered from 1, the heading of the title
// counted.
func TestGitHubSlugs(t *testing.T) {
	blocks := []db.Block{
		{ID: "b1", Body: "## Switches & cables\n\nText."},
		{ID: "b2", Body: "## abc - def (12.07.2022)\n\n### Übersicht der Geräte"},
		{ID: "b3", Body: "## The `lp` command_line, *now*!\n\n## Plan\n\n## Plan"},
		{ID: "b4", Body: "## Plan\n\n```\n## not a heading\n```"},
		{ID: "b5", Body: "## Before\n\n::embed{ref=\"wiki-2\"}\n\n## Before"},
	}
	h := anchorsOf("Plan", blocks)
	for slug, want := range map[string]string{
		"switches--cables":               "h-switches-cables",
		"abc---def-12072022":             "h-abc-def-12-07-2022",
		"übersicht-der-geräte":           "h-übersicht-der-geräte",
		"%C3%BCbersicht-der-ger%C3%A4te": "h-übersicht-der-geräte",
		"the-lp-command_line-now":        "h-the-lp-command-line-now",
		// The title is plan, the headings after it plan-1, plan-2 and plan-3; in UnderDoc the second of a block is -2.
		"plan-1": "h-plan",
		"plan-2": "h-plan-2",
		"plan-3": "h-plan",
		// Text between whole embeddings renders on its own, so both headings are h-before there; GitHub numbers them.
		"before":   "h-before",
		"before-1": "h-before",
		// An anchor of UnderDoc stays, so does one in other case.
		"h-plan-2":         "h-plan-2",
		"Switches--Cables": "h-switches-cables",
	} {
		if got, ok := h.resolve(slug); !ok || got != want {
			t.Errorf("resolve(%q) = %q, %v; want %q", slug, got, ok, want)
		}
	}
	// The title is no heading in UnderDoc: its slug, in any case, is the page itself (T-22a).
	for _, title := range []string{"plan", "Plan"} {
		if got, ok := h.resolve(title); !ok || got != "" {
			t.Errorf("resolve(%q) = %q, %v; want the page", title, got, ok)
		}
	}
	if got := h.headingOf("Plan"); got != "" {
		t.Errorf("headingOf(the title) = %q, want the page", got)
	}
	// Without a title, an empty anchor names nothing either.
	if got, ok := anchorsOf("", blocks).resolve(""); ok {
		t.Errorf("without a title, resolve(\"\") = %q, it names no heading", got)
	}
	// Without a title, plan is the first heading Plan.
	if got, ok := anchorsOf("", blocks).resolve("plan"); !ok || got != "h-plan" {
		t.Errorf("without a title, resolve(plan) = %q, %v", got, ok)
	}
	for _, none := range []string{"plan-4", "not-a-heading", "b1", ""} {
		if got, ok := h.resolve(none); ok {
			t.Errorf("resolve(%q) = %q, it names no heading", none, got)
		}
	}
	// The way out: an anchor of UnderDoc that several headings share goes out as the slug of the first, which a browser
	// finds first in UnderDoc too.
	for own, want := range map[string]string{"h-plan": "plan-1", "h-plan-2": "plan-2", "h-switches-cables": "switches--cables", "h-before": "before"} {
		if got := h.back[own]; got != want {
			t.Errorf("back[%q] = %q, want %q", own, got, want)
		}
	}
	// [[page#heading]] names a heading by its text or by its slug.
	for anchor, want := range map[string]string{"Switches & cables": "h-switches-cables", "abc---def-12072022": "h-abc-def-12-07-2022",
		"Gone heading": "h-gone-heading"} {
		if got := h.headingOf(anchor); got != want {
			t.Errorf("headingOf(%q) = %q, want %q", anchor, got, want)
		}
	}
}

// TestImportResolvesGitHubAnchors holds that the links of a Git wiki to headings, by GitHub's slugs, point at the
// headings in UnderDoc after the import (T-57): to another page, to the page itself and by [[…]], in a wiki and in a
// folder of Markdown files; an anchor that names no heading stays as written and the wiki import names it.
func TestImportResolvesGitHubAnchors(t *testing.T) {
	files := map[string]string{
		"plan.md": "# Plan\n\n## Switches & cables\n\nText.\n\n## Rack (v1.2)\n\nMore.\n\n## Plan\n\nAgain.\n",
		"start.md": "# Start\n\nSee [cables](plan.md#switches--cables), [the rack](plan.md#rack-v12), [[plan#rack-v12|rack]], " +
			"[nothing](plan.md#gone), [again](plan.md#plan-1), [top](plan.md#plan), [[plan#Plan|title]], [here](#start) and " +
			"[below](#last-words).\n\n## Last words\n\nEnd.\n",
	}
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	wants := []string{"(/o/{plan}#h-switches-cables)", "[the rack](/o/{plan}#h-rack-v1-2)", "[rack](/o/{plan}#h-rack-v1-2)",
		"[nothing](/o/{plan}#gone)", "[again](/o/{plan}#h-plan)", "[below](#h-last-words)",
		// A link to the title, no heading here, links the page; one within the page stays as written (T-22a).
		"[top](/o/{plan})", "[title](/o/{plan})", "[here](#start)"}
	check := func(name string, root *db.Node) {
		t.Helper()
		var start, plan *db.Node
		for _, k := range root.Kids {
			switch k.Title {
			case "Start":
				start = k
			case "Plan":
				plan = k
			}
		}
		if start == nil || plan == nil {
			t.Fatalf("%s: pages missing", name)
		}
		var text strings.Builder
		for _, b := range start.Blocks {
			text.WriteString(b.Body + "\n")
		}
		for _, want := range wants {
			if want = strings.ReplaceAll(want, "{plan}", plan.Key); !strings.Contains(text.String(), want) {
				t.Errorf("%s: the start page lacks %q:\n%s", name, want, text.String())
			}
		}
	}
	wiki, err := ReadWiki(fsys, WikiOptions{Title: "Team", Ref: "team"})
	if err != nil {
		t.Fatal(err)
	}
	check("wiki", wiki.Set.Tops[0].Node)
	named := false
	for _, w := range wiki.Warnings {
		if strings.Contains(w, "the anchor #gone finds no heading of plan.md") {
			named = true
		}
		if strings.Contains(w, "#switches--cables") || strings.Contains(w, "#last-words") || strings.Contains(w, "#plan ") || strings.Contains(w, "#start") {
			t.Errorf("a resolved anchor is named: %s", w)
		}
	}
	if !named {
		t.Errorf("the anchor that names no heading is not named: %v", wiki.Warnings)
	}
	root, _, err := Read(fsys)
	if err != nil {
		t.Fatal(err)
	}
	check("folder", root)
	// A page of UnderDoc's own export keeps its text: a link within it is left as it is.
	own, _, err := Read(fstest.MapFS{"own.md": {Data: []byte("---\nid: 8p3n5v2w6h\ntitle: Own\n---\n\n<!-- block b1 -->\n" +
		"## Last words\n\n[x](#last-words)\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if body := own.Kids[0].Blocks[0].Body; !strings.Contains(body, "[x](#last-words)") {
		t.Errorf("a page of an export changed its link: %q", body)
	}
}
