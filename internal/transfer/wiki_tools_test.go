// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// toolsIn reads the web tools of the database as an export does, by their name.
func toolsIn(t *testing.T, database *db.DB) map[string]db.ToolRecord {
	t.Helper()
	all, err := database.AllTools(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]db.ToolRecord{}
	for _, tools := range all {
		for _, tool := range tools {
			out[tool.Name] = tool
		}
	}
	return out
}

// TestWikiToolsBecomeWebTools: a tool of the store of a space comes in as a web tool of the collection of that space
// (T-60), its earlier versions oldest first with the time of their folder, its title from its record; it is no file of
// the store. A tool that cannot be one (no index.html) stays files of the store and is named. The export writes both
// back as they came; after a new version in UnderDoc the one before goes to tools/.archiv under its time with a record
// written as the wiki writes it, and the record of the tool is written anew with the new count.
func TestWikiToolsBecomeWebTools(t *testing.T) {
	database := open(t)
	corpus := wikiCorpus()
	corpus["store:company/tools/notes/readme.txt"] = "no index.html here"
	// A field of the record UnderDoc does not know: kept as long as nothing changes.
	corpus["store:company/tools/.meta/rechner.json"] = "{\n  \"name\": \"rechner\",\n  \"titel\": \"Calc\",\n  \"von\": \"AB\",\n  \"version\": 2\n}"
	corpus["store:company/tools/.archiv/rechner/20261101-100000/.meta.json"] = "{\n  \"name\": \"rechner\",\n  \"von\": \"AB\",\n  \"version\": 1\n}"
	done, read := importWikiWith(t, database, corpus, nil)
	named := false
	for _, w := range read.Warnings {
		if strings.Contains(w, "tools/notes: comes in as files of the store, not as a web tool") {
			named = true
		} else if !expectedWarning(w) {
			t.Errorf("unexpected warning: %s", w)
		}
	}
	if !named {
		t.Errorf("the tool without index.html is not named: %q", read.Warnings)
	}
	if done.Tools != 1 {
		t.Errorf("web tools made: %d, want 1", done.Tools)
	}
	tools := toolsIn(t, database)
	calc, ok := tools["rechner"]
	if !ok || len(tools) != 1 {
		t.Fatalf("the web tools: %v", tools)
	}
	if calc.Title != "Calc" || len(calc.Versions) != 2 || calc.Versions[0].At.In(berlin()).Format(stampTime) != "20261101-100000" {
		t.Errorf("the tool: %q with %d versions, the first at %v", calc.Title, len(calc.Versions), calc.Versions[0].At)
	}
	content := func(f db.ToolFile) string { return string(testBlobs[f.Blob]) }
	if got := content(calc.Versions[0].Files[0]); got != "<!doctype html><title>Calc 1</title>" {
		t.Errorf("the first version holds %q", got)
	}
	if got := content(calc.Versions[1].Files[0]); got != "<!doctype html><title>Calc</title>" || calc.Versions[1].Files[0].Type != "text/html; charset=utf-8" {
		t.Errorf("the version now holds %q as %s", got, calc.Versions[1].Files[0].Type)
	}
	// The place is the collection of the space; nothing of the tool is a file of the store, the one that is no tool is.
	var place string
	for _, top := range done.Tops {
		if top.ID == calc.Place {
			place = top.Title
		}
	}
	if place == "" {
		t.Errorf("the tool belongs to %s, no collection of a space", calc.Place)
	}
	roots, _, err := database.AllFiles(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	var walk func(n *db.FileNode)
	walk = func(n *db.FileNode) {
		var src fileSource
		if json.Unmarshal(n.Source, &src) == nil && src.Path != "" && n.Kind == db.KindFile {
			paths = append(paths, src.Path)
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	joined := strings.Join(paths, " ")
	if strings.Contains(joined, "tools/rechner") || strings.Contains(joined, "tools/.meta") || strings.Contains(joined, "tools/.archiv") {
		t.Errorf("the tool came in as files of the store too: %s", joined)
	}
	if !strings.Contains(joined, "tools/notes/readme.txt") {
		t.Errorf("the tool that is none is no file of the store: %s", joined)
	}
	got, written := exportWiki(t, database)
	if len(written.Warnings) > 0 {
		t.Errorf("warnings of the export: %v", written.Warnings)
	}
	want := wikiExpected()
	want["store:company/tools/notes/readme.txt"] = corpus["store:company/tools/notes/readme.txt"]
	want["store:company/tools/.meta/rechner.json"] = corpus["store:company/tools/.meta/rechner.json"]
	want["store:company/tools/.archiv/rechner/20261101-100000/.meta.json"] = corpus["store:company/tools/.archiv/rechner/20261101-100000/.meta.json"]
	compareFiles(t, got, want)

	// A new version made in UnderDoc.
	ctx := tenant.With(context.Background(), tenant.Main)
	if _, err := database.PutTool(ctx, anna.ID, db.ToolIn{Place: calc.Place, Name: "rechner", Start: "index.html",
		Files: []db.ToolFile{{Path: "index.html", Blob: shaOf("<!doctype html><title>Calc 3</title>"), Size: 36, Type: "text/html; charset=utf-8"}}}); err != nil {
		t.Fatal(err)
	}
	testBlobs[shaOf("<!doctype html><title>Calc 3</title>")] = []byte("<!doctype html><title>Calc 3</title>")
	now := toolsIn(t, database)["rechner"]
	stamp := now.Versions[1].At.In(berlin()).Format(stampTime)
	got, written = exportWiki(t, database)
	if len(written.Warnings) != 1 || !strings.Contains(written.Warnings[0], "tools/rechner: its record is written anew, fields UnderDoc does not know are left out") {
		t.Errorf("warnings of the export after the change: %v", written.Warnings)
	}
	want["store:company/tools/rechner/index.html"] = "<!doctype html><title>Calc 3</title>"
	want["store:company/tools/.meta/rechner.json"] = "{\n  \"name\": \"rechner\",\n  \"titel\": \"Calc\",\n  \"version\": 3\n}"
	want["store:company/tools/.archiv/rechner/"+stamp+"/index.html"] = "<!doctype html><title>Calc</title>"
	want["store:company/tools/.archiv/rechner/"+stamp+"/.meta.json"] = "{\n  \"name\": \"rechner\",\n  \"version\": 2\n}"
	compareFiles(t, got, want)
}
