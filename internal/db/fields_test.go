// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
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
	got, err := db.SetPageFields(ctx, page.ID, anna.ID, Fields{Category: " tools ", By: "AB", Plus: People{" AB ", "cd", "ab", "", "CD", "Ä  Ö"}, Status: "open", NetPlan: "underdoc:x"})
	if err != nil || got.Category != "tools" || !slices.Equal(got.Plus, People{"AB", "cd", "Ä Ö"}) {
		t.Fatalf("set, each person once: %+v %v", got, err)
	}
	if f := must(db.PageFields(ctx, page.ID, bob.ID)); f.Category != "tools" || f.By != "AB" || len(f.Plus) != 3 || f.Status != "open" || f.NetPlan != "underdoc:x" {
		t.Errorf("bob reads the fields: %+v", f)
	}
	if f := must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{Status: "done"})); !reflect.DeepEqual(f, Fields{Status: "done"}) {
		t.Errorf("all fields at once: %+v", f)
	}
	most := make(People, MaxPlus+1)
	for i := range most {
		most[i] = strconv.Itoa(i)
	}
	for name, f := range map[string]Fields{
		"two lines": {Status: "a\nb"}, "too long": {Category: strings.Repeat("x", 81)}, "a person of two lines": {Plus: People{"a\nb"}},
		"a long name": {Plus: People{strings.Repeat("ä", 81)}}, "too many people": {Plus: most}, "a long file": {NetPlan: strings.Repeat("x", 301)},
		"lists a path": {Lists: "Wiki/ideen"}, "lists no ID": {Lists: "underdoc:x"}, "an order that does not read": {ListsSort: `status="open`},
		"an order of six": {ListsSort: "a, b, c, d, e, f"}, "a long owner": {Owner: strings.Repeat("x", 81)},
		"a long progress": {Progress: strings.Repeat("ä", MaxProgress+1)}, "a long next step": {NextStep: strings.Repeat("ä", MaxNextStep+1)},
		"a next step of two lines": {NextStep: "a\nb"},
	} {
		if _, err := db.SetPageFields(ctx, page.ID, anna.ID, f); !errors.Is(err, ErrFields) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if f := must(db.PageFields(ctx, page.ID, anna.ID)); f.Status != "done" {
		t.Errorf("a refused change changed: %+v", f)
	}
	if f := must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{Plus: most[:MaxPlus], Lists: "Here", ListsSort: "-plus"})); len(f.Plus) != MaxPlus || f.Lists != "here" {
		t.Errorf("the most people, lists here: %d %+v", len(f.Plus), f.Lists)
	}
	// Who does what (T-194): the next step longer than a short field, up to its own limit.
	long := strings.Repeat("ä", MaxNextStep)
	if f := must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{Owner: " AB ", Progress: "half", NextStep: long})); f.Owner != "AB" || f.Progress != "half" || f.NextStep != long {
		t.Errorf("owner, progress, next step: %+v", f)
	}
	if f := must(db.PageFields(ctx, page.ID, bob.ID)); f.NextStep != long || f.Owner != "AB" {
		t.Errorf("bob reads who does what: %+v", f)
	}
	// Progress has its own limit too (B-27): 200 characters go in, 201 not (above).
	progress := strings.Repeat("ä", MaxProgress)
	if f := must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{Progress: progress})); f.Progress != progress {
		t.Errorf("progress of %d characters: %q", MaxProgress, f.Progress)
	}
	// A count of plus kept before B-19 reads as no one, the other fields as they are.
	if _, err := db.pool.Exec(inMain(), `UPDATE objects SET fields = '{"plus": 4, "status": "old"}' WHERE id = $1`, page.ID); err != nil {
		t.Fatal(err)
	}
	if f, err := db.PageFields(ctx, page.ID, anna.ID); err != nil || f.Plus != nil || f.Status != "old" {
		t.Errorf("a count from before: %+v %v", f, err)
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

// TestFieldPages: an overview or a register lists, where its field lists turns it on, the pages below its folder or the
// folder it names, whatever fields they hold, by folder, in the order of lists_sort, and not itself nor another
// overview (B-19). Attack: bob never sees a page he may not read nor one in the trash, and a folder he may not read
// gives no title; a page of another kind lists nothing, nor an overview without lists.
func TestFieldPages(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	start, _ := db.CreatePage(ctx, anna, "Start", team.ID)
	if _, err := db.SetPageKind(ctx, start.ID, anna.ID, pagekind.Overview); err != nil {
		t.Fatal(err)
	}
	ideas, _ := db.CreateFolder(ctx, anna, "Ideen", team.ID)
	projects, _ := db.CreateFolder(ctx, anna, "Projekte", team.ID)
	plus := People{"AB", "CD", "EF"}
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
	set(ideas.ID, "Queue", Fields{Category: "tools", By: "AB", Plus: plus, Status: "open"})
	hidden := set(ideas.ID, "Hidden idea", Fields{Status: "secret"})
	gone := set(ideas.ID, "Gone idea", Fields{Status: "old"})
	set(projects.ID, "Tower", Fields{Category: "build", Status: "running"})
	set(team.ID, "Network", Fields{NetPlan: "underdoc:x"})
	// Without lists the start page lists nothing (B-19).
	if got := must(db.FieldPages(ctx, start.ID, anna.ID)); len(got) != 0 {
		t.Fatalf("an overview without lists: %d pages", len(got))
	}
	if _, err := db.SetPageFields(ctx, start.ID, anna.ID, Fields{Lists: ListsHere}); err != nil {
		t.Fatal(err)
	}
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
	// Every page below, whatever its fields: also the network plan in the space itself.
	if got := titles(must(db.FieldPages(ctx, start.ID, anna.ID))); !slices.Equal(got, []string{"Ideen/Hidden idea", "Ideen/Queue", "Projekte/Tower", "Team/Network"}) {
		t.Errorf("anna's tables: %v", got)
	}
	// Named by its address, the folder of the projects alone.
	if _, err := db.SetPageFields(ctx, start.ID, anna.ID, Fields{Lists: "underdoc:" + projects.ID}); err != nil {
		t.Fatal(err)
	}
	if got := titles(must(db.FieldPages(ctx, start.ID, anna.ID))); !slices.Equal(got, []string{"Projekte/Tower"}) {
		t.Errorf("the folder named: %v", got)
	}
	if _, err := db.SetPageFields(ctx, start.ID, anna.ID, Fields{Lists: ListsHere}); err != nil {
		t.Fatal(err)
	}
	got := must(db.FieldPages(ctx, start.ID, bob.ID))
	if slices.Contains(titles(got), "Ideen/Hidden idea") || len(got) != 3 {
		t.Errorf("bob's tables: %v", titles(got))
	}
	for _, p := range got {
		if p.Title == "Queue" && (!slices.Equal(p.Fields.Plus, plus) || p.Fields.By != "AB") {
			t.Errorf("the fields of an idea: %+v", p)
		}
	}
	if err := db.SetEntries(ctx, projects.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	if got := titles(must(db.FieldPages(ctx, start.ID, bob.ID))); !slices.Equal(got, []string{"Ideen/Queue", "Team/Network"}) {
		t.Errorf("bob's tables without the folder of the projects: %v", got)
	}
	// A page bob may read in a folder he may not: listed, its folder without a name.
	open := set(projects.ID, "Open project", Fields{Status: "open"})
	if err := db.SetEntries(ctx, open.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Allow), false); err != nil {
		t.Fatal(err)
	}
	if got := titles(must(db.FieldPages(ctx, start.ID, bob.ID))); !slices.Equal(got, []string{"Ideen/Queue", "/Open project", "Team/Network"}) {
		t.Errorf("bob's tables with a page in a folder he may not read: %v", got)
	}
	// The overview of a folder lists its own folder in its order, not itself nor another overview; a page of another
	// kind nothing.
	overview := set(ideas.ID, "Overview of ideas", Fields{Lists: ListsHere, ListsSort: "status=secret, -plus, title"})
	if _, err := db.SetPageKind(ctx, overview.ID, anna.ID, pagekind.Register); err != nil {
		t.Fatal(err)
	}
	set(ideas.ID, "Backed", Fields{Plus: People{"GH"}})
	other := set(ideas.ID, "Another overview", Fields{})
	if _, err := db.SetPageKind(ctx, other.ID, anna.ID, pagekind.Overview); err != nil {
		t.Fatal(err)
	}
	if got := titles(must(db.FieldPages(ctx, overview.ID, anna.ID))); !slices.Equal(got, []string{"Ideen/Hidden idea", "Ideen/Queue", "Ideen/Backed"}) {
		t.Errorf("the overview of the ideas: %v", got)
	}
	if got := titles(must(db.FieldPages(ctx, overview.ID, bob.ID))); !slices.Equal(got, []string{"Ideen/Queue", "Ideen/Backed"}) {
		t.Errorf("the overview of the ideas for bob: %v", got)
	}
	plain, _ := db.CreatePage(ctx, anna, "Plain", team.ID)
	if got := must(db.FieldPages(ctx, plain.ID, anna.ID)); len(got) != 0 {
		t.Errorf("a page without the kind lists: %v", titles(got))
	}
	if _, err := db.FieldPages(ctx, hidden.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob asks through a page he may not read: %v", err)
	}
}
