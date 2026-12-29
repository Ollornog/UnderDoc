// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestPageFields: a page keeps its fields; an empty one goes; each is one line within its limit. Attack: bob may not set
// the fields of a page he only reads, nor read or set those of anna's private page; anna's agent may not where Agents
// are denied; a folder has none; an archived space is read only.
func TestPageFields(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Idea", team.ID)
	plus := 3
	got, err := db.SetPageFields(ctx, page.ID, anna.ID, Fields{Category: " tools ", By: "AB", Plus: &plus, Status: "open", NetPlan: "underdoc:x"})
	if err != nil || got.Category != "tools" || *got.Plus != 3 {
		t.Fatalf("set: %+v %v", got, err)
	}
	if f := must(db.PageFields(ctx, page.ID, bob.ID)); f.Category != "tools" || f.By != "AB" || f.Plus == nil || *f.Plus != 3 || f.Status != "open" || f.NetPlan != "underdoc:x" {
		t.Errorf("bob reads the fields: %+v", f)
	}
	if f := must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{Status: "done"})); !reflect.DeepEqual(f, Fields{Status: "done"}) {
		t.Errorf("all fields at once: %+v", f)
	}
	for name, f := range map[string]Fields{
		"two lines": {Status: "a\nb"}, "too long": {Category: strings.Repeat("x", 81)}, "plus below 0": {Plus: new(-1)},
		"plus too high": {Plus: new(MaxPlus + 1)}, "a long file": {NetPlan: strings.Repeat("x", 301)},
	} {
		if _, err := db.SetPageFields(ctx, page.ID, anna.ID, f); !errors.Is(err, ErrFields) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if f := must(db.PageFields(ctx, page.ID, anna.ID)); f.Status != "done" {
		t.Errorf("a refused change changed: %+v", f)
	}

	// Bob reads Team only.
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetPageFields(ctx, page.ID, bob.ID, Fields{Status: "bob"}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob sets the fields of a page he reads: %v", err)
	}
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	private, _ := db.CreatePage(ctx, anna, "Private", mine.ID)
	if _, err := db.SetPageFields(ctx, private.ID, anna.ID, Fields{Status: "secret"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.PageFields(ctx, private.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob reads the fields of anna's private page: %v", err)
	}
	if _, err := db.SetPageFields(ctx, private.ID, bob.ID, Fields{Status: "bob"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob sets the fields of anna's private page: %v", err)
	}
	// An agent where Agents may not write.
	if err := db.SetEntries(ctx, team.ID, Actor{ID: anna.ID}, ToAgents, "", entries(ActWrite, Deny), true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetPageFields(asAgent(anna), page.ID, anna.ID, Fields{Status: "agent"}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("anna's agent sets fields where Agents may not write: %v", err)
	}
	if _, err := db.SetPageFields(asPerson(anna), page.ID, anna.ID, Fields{Status: "anna"}); err != nil {
		t.Errorf("anna herself: %v", err)
	}
	folder, _ := db.CreateFolder(ctx, anna, "Folder", team.ID)
	if _, err := db.SetPageFields(ctx, folder.ID, anna.ID, Fields{Status: "x"}); !errors.Is(err, ErrPlace) {
		t.Errorf("a folder has fields: %v", err)
	}
	if err := db.SetArchived(asPerson(anna), team.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetPageFields(ctx, page.ID, anna.ID, Fields{Status: "late"}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a change in an archived space: %v", err)
	}
}

// TestFieldPages: an overview or a register lists the pages with fields of the tables below its folder, by folder, and
// not itself; a page with only a network plan is no idea. Attack: bob never sees a page he may not read nor one in the
// trash, and a folder he may not read gives no title; a page of another kind lists nothing.
func TestFieldPages(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	start, _ := db.CreatePage(ctx, anna, "Start", team.ID)
	if _, err := db.SetPageKind(ctx, start.ID, anna.ID, pagekind.Overview); err != nil {
		t.Fatal(err)
	}
	ideas, _ := db.CreateFolder(ctx, anna, "Ideen", team.ID)
	projects, _ := db.CreateFolder(ctx, anna, "Projekte", team.ID)
	plus := 3
	set := func(parent, title string, f Fields) Object {
		t.Helper()
		p, err := db.CreatePage(ctx, anna, title, parent)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.SetPageFields(ctx, p.ID, anna.ID, f); err != nil {
			t.Fatal(err)
		}
		return p
	}
	set(ideas.ID, "Queue", Fields{Category: "tools", By: "AB", Plus: &plus, Status: "open"})
	hidden := set(ideas.ID, "Hidden idea", Fields{Status: "secret"})
	gone := set(ideas.ID, "Gone idea", Fields{Status: "old"})
	set(projects.ID, "Tower", Fields{Category: "build", Status: "running"})
	set(team.ID, "Network", Fields{NetPlan: "underdoc:x"})
	if _, err := db.SetDescription(ctx, start.ID, anna.ID, "Where it starts"); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteWays(ctx, gone.ID, anna.ID, nil); err != nil {
		t.Fatal(err)
	}
	// Bob may not read the hidden idea, nor later the folder of the projects.
	if err := db.SetEntries(ctx, hidden.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	titles := func(list []FieldPage) []string {
		var out []string
		for _, p := range list {
			out = append(out, p.FolderTitle+"/"+p.Title)
		}
		return out
	}
	if got := titles(must(db.FieldPages(ctx, start.ID, anna.ID))); !slices.Equal(got, []string{"Ideen/Hidden idea", "Ideen/Queue", "Projekte/Tower"}) {
		t.Errorf("anna's tables: %v", got)
	}
	got := must(db.FieldPages(ctx, start.ID, bob.ID))
	if slices.Contains(titles(got), "Ideen/Hidden idea") || len(got) != 2 {
		t.Errorf("bob's tables: %v", titles(got))
	}
	for _, p := range got {
		if p.Title == "Queue" && (p.Fields.Plus == nil || *p.Fields.Plus != 3 || p.Fields.By != "AB") {
			t.Errorf("the fields of an idea: %+v", p)
		}
	}
	if err := db.SetEntries(ctx, projects.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	if got := titles(must(db.FieldPages(ctx, start.ID, bob.ID))); !slices.Equal(got, []string{"Ideen/Queue"}) {
		t.Errorf("bob's tables without the folder of the projects: %v", got)
	}
	// A page bob may read in a folder he may not: listed, its folder without a name.
	open := set(projects.ID, "Open project", Fields{Status: "open"})
	if err := db.SetEntries(ctx, open.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Allow), false); err != nil {
		t.Fatal(err)
	}
	if got := titles(must(db.FieldPages(ctx, start.ID, bob.ID))); !slices.Equal(got, []string{"Ideen/Queue", "/Open project"}) {
		t.Errorf("bob's tables with a page in a folder he may not read: %v", got)
	}
	// The overview of a folder lists its own folder; a page of another kind nothing.
	overview := set(ideas.ID, "Overview of ideas", Fields{})
	if _, err := db.SetPageKind(ctx, overview.ID, anna.ID, pagekind.Register); err != nil {
		t.Fatal(err)
	}
	if got := titles(must(db.FieldPages(ctx, overview.ID, anna.ID))); !slices.Equal(got, []string{"Ideen/Hidden idea", "Ideen/Queue"}) {
		t.Errorf("the overview of the ideas: %v", got)
	}
	plain, _ := db.CreatePage(ctx, anna, "Plain", team.ID)
	if got := must(db.FieldPages(ctx, plain.ID, anna.ID)); len(got) != 0 {
		t.Errorf("a page without the kind lists: %v", titles(got))
	}
	if _, err := db.FieldPages(ctx, hidden.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob asks through a page he may not read: %v", err)
	}
}
