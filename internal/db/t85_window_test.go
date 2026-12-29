// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// While an account is unsettled, read_since_of holds it back, and a change of rights settles it the same way (review of
// T-85): settleReads read the rows alone, and where it read through the entry that slipped past its sign-in, it has no
// row, which it took as the whole history and kept. Here a page of the space it reads that way moves into a place it reads from a moment
// of its own; the move writes the whole history on the page for it, and the later settle keeps it, as it read the page
// before and after.
//
// Sales gets the entry either in the change beside the sign-in, or before it, while a change elsewhere holds the lock:
// then the sign-in, which only marks, wrote no row for Sales either.
func TestAChangeOfRightsWhileUnsettledGivesNoHistory(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	sales, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	for i, salesBefore := range []bool{false, true} {
		name := map[bool]string{false: "the entry for Sales beside the sign-in", true: "Sales allowed the space before"}[salesBefore]
		t.Run(name, func(t *testing.T) { windowCase(t, db, ctx, owner, sales, fmt.Sprint(8593+10*i), salesBefore) })
	}
}

func windowCase(t *testing.T, db *DB, ctx context.Context, owner *pgx.Conn, sales, remote string, salesBefore bool) {
	u := account.User{RemoteID: remote, Login: "tara" + remote, Name: "Tara", Kind: account.KindPerson, AuthKind: account.AuthSession}
	a, err := db.BindGate(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, anna, "Space tara "+remote, "")
	if err != nil {
		t.Fatal(err)
	}
	place, err := db.CreateCollection(ctx, anna, "Place tara "+remote, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, place.ID, admin, ToPerson, a.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	page, err := db.CreatePage(ctx, anna, "Old page", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A page she read from a moment of her own before the mark keeps it through a move while she is marked: the row
	// was given to her before, and only where she has none is she told the moment of the change.
	kept, err := db.CreatePage(ctx, anna, "Kept page", place.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateCollection(ctx, anna, "Other place tara "+remote, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, other.ID, admin, ToPerson, a.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	_, keptSince := sinceOf(t, db, ctx, kept.ID, a.ID)
	if keptSince == nil {
		t.Fatal("the entry for tara wrote no moment")
	}
	change := func() error {
		return db.SetEntries(ctx, space.ID, admin, ToGroup, sales, entries(ActRead, Allow), true)
	}
	if salesBefore {
		if err := change(); err != nil {
			t.Fatal(err)
		}
		elsewhere, err := db.CreateCollection(ctx, anna, "Elsewhere "+remote, "")
		if err != nil {
			t.Fatal(err)
		}
		change = func() error { return db.SetGrant(ctx, elsewhere.ID, admin, ToTenant, "", RoleRead) }
	}
	release := pausedRights(t, db, ctx, owner, change)
	u.Groups = []string{"Sales"}
	if _, err := db.BindGate(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if !unsettled(t, db, ctx, a.ID) {
		t.Fatal("the sign-in left no mark")
	}
	if _, err := db.Move(ctx, page.ID, anna.ID, place.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(ctx, kept.ID, anna.ID, other.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BindGate(ctx, u); err != nil {
		t.Fatal(err)
	}
	if unsettled(t, db, ctx, a.ID) {
		t.Fatal("the sign-in with the lock free did not settle")
	}
	if !heldBack(t, db, ctx, page.ID, a.ID) {
		found, since := sinceOf(t, db, ctx, page.ID, a.ID)
		t.Errorf("settled, tara reads the whole history of the page that moved while she was unsettled (row %v, since %v)", found, since)
	}
	if _, since := sinceOf(t, db, ctx, kept.ID, a.ID); !sameSince(since, keptSince) {
		t.Errorf("the page she read from %v before her mark moved to %v", keptSince, since)
	}
}
