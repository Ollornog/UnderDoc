// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// importedTool is a tool of an import with versions oldest first, each its own content.
func importedTool(name string, numbers ...int) ImportedTool {
	t := ImportedTool{Name: name, Title: name, Source: json.RawMessage(`{"meta":"e30="}`)}
	for i, n := range numbers {
		t.Versions = append(t.Versions, ImportedToolVersion{Number: n, Start: "index.html", Author: "bob",
			At: time.Date(2026, 11, 1+i, 10, 0, 0, 0, time.UTC), Source: json.RawMessage(`{"dir":"tools/.archiv/x"}`),
			Files: []ToolFile{{Path: "index.html", Blob: "b-" + name, Size: 5, Type: "text/html; charset=utf-8"}}})
	}
	return t
}

// TestImportTools: a restore makes the tools of a backup in their places with every version, its numbers, authors, times
// and records; the limit of five versions holds only for uploads. Attack: a person's or an agent's request restores
// nothing; a place that is a page, in the trash or not there keeps none, nor does one with a tool of that name already;
// a content not in the store fails the whole restore; numbers that do not rise are refused.
func TestImportTools(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "A page", team.ID)
	gone, _ := db.CreateCollection(ctx, anna, "Gone", "")
	if err := db.Delete(ctx, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "taken", 1)); err != nil {
		t.Fatal(err)
	}
	have := func(sha string) bool { return strings.HasPrefix(sha, "b-") || sha == "b1" }
	in := map[string][]ImportedTool{
		team.ID:      {importedTool("rechner", 2, 3, 4, 5, 6, 9), importedTool("taken", 0)},
		page.ID:      {importedTool("onpage", 0)},
		gone.ID:      {importedTool("ingone", 0)},
		"zzzzzzzzzz": {importedTool("nowhere", 0)},
	}
	for name, c := range map[string]context.Context{"a person": asPerson(anna), "an agent": asAgent(anna)} {
		if _, err := db.ImportTools(c, "anna", in, have); !errors.Is(err, ErrSession) {
			t.Errorf("%s restored tools", name)
		}
	}
	done, err := db.ImportTools(ctx, "anna", in, have)
	if err != nil {
		t.Fatal(err)
	}
	if done.Tools != 1 || len(done.Skipped) != 4 {
		t.Errorf("restored %d, left out %q", done.Tools, done.Skipped)
	}
	all, err := db.AllTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var calc ToolRecord
	for _, tool := range all[team.ID] {
		if tool.Name == "rechner" {
			calc = tool
		}
	}
	if len(calc.Versions) != 6 || calc.Version != 9 || calc.Versions[0].Number != 2 || calc.Versions[0].AuthorLogin != "bob" ||
		!calc.Versions[0].At.Equal(time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)) || string(calc.Versions[0].Source) != `{"dir": "tools/.archiv/x"}` ||
		string(calc.Source) != `{"meta": "e30="}` || !calc.Created.Equal(calc.Versions[0].At) {
		t.Errorf("the restored tool: %+v", calc)
	}
	for _, place := range []string{page.ID, gone.ID, "zzzzzzzzzz"} {
		if len(all[place]) > 0 {
			t.Errorf("a tool came into %s", place)
		}
	}
	// A content not in the store fails it all; so do numbers that do not rise.
	for name, bad := range map[string]ImportedTool{
		"a content not in the store": {Name: "lost", Versions: []ImportedToolVersion{{Start: "index.html", Files: []ToolFile{{Path: "index.html", Blob: "missing", Size: 1}}}}},
		"numbers that fall":          importedTool("falling", 3, 2),
	} {
		if _, err := db.ImportTools(ctx, "anna", map[string][]ImportedTool{team.ID: {bad, importedTool("fine", 0)}}, have); err == nil {
			t.Errorf("%s was restored", name)
		}
	}
	if len(must(db.AllTools(ctx))[team.ID]) != 2 {
		t.Error("a failed restore left a tool behind")
	}
	if err := CheckImportedTool(ImportedTool{Name: "none"}); !errors.Is(err, ErrTool) {
		t.Errorf("a tool without a version: %v", err)
	}
}
