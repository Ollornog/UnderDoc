// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"strings"
	"testing"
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
	if f := must(db.SetPageFields(ctx, page.ID, anna.ID, Fields{Status: "done"})); f != (Fields{Status: "done"}) {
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
