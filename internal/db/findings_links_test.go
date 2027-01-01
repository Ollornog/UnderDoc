// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestFindingsOfManyLinks: the check of a page with many links asks about their targets together, not one by one, so the
// statements do not grow with the links (B-51). Attack: a link to a page the viewer may not read, to one in the trash and
// to none each stay "link to nowhere", a link to a page the viewer reads is none.
func TestFindingsOfManyLinks(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	made := func(title string) Object {
		t.Helper()
		p, err := db.CreatePage(ctx, anna, title, team.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	hidden, gone := made("Hidden"), made("Gone")
	if err := db.SetEntries(ctx, hidden.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteWays(ctx, gone.ID, anna.ID, nil); err != nil {
		t.Fatal(err)
	}
	check := func(readable int) (int, []string) {
		t.Helper()
		page := made(fmt.Sprintf("List of %d", readable))
		var body strings.Builder
		fmt.Fprintf(&body, "[hidden](/o/%s) [gone](/o/%s) [none](/o/zzzzzzzzzz)", hidden.ID, gone.ID)
		for i := range readable {
			fmt.Fprintf(&body, " [%d](/o/%s)", i, made(fmt.Sprintf("Target %d of %d", i, readable)).ID)
		}
		if _, err := db.AddBlock(ctx, page.ID, anna.ID, "", body.String()); err != nil {
			t.Fatal(err)
		}
		statements := 0
		found, err := db.Findings(WithQueryHook(ctx, func(context.Context, string) { statements++ }), page.ID, bob.ID)
		if err != nil {
			t.Fatal(err)
		}
		var nowhere []string
		for _, f := range found {
			if f.Code == pagekind.CodeLink {
				nowhere = append(nowhere, f.Source)
			}
		}
		return statements, nowhere
	}
	few, nowhere := check(2)
	if want := []string{hidden.ID, gone.ID, "zzzzzzzzzz"}; strings.Join(nowhere, " ") != strings.Join(want, " ") {
		t.Errorf("links to nowhere: %v, want %v", nowhere, want)
	}
	many, nowhere := check(40)
	if len(nowhere) != 3 {
		t.Errorf("links to nowhere among many: %v", nowhere)
	}
	if many != few {
		t.Errorf("the check of 40 links took %d statements, of 2 links %d", many, few)
	}
}
