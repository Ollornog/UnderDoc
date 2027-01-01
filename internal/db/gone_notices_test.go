// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// hintsOf are the notices of kind removed and moved in the inbox of a person.
func hintsOf(t *testing.T, db *DB, who account.User) []Notice {
	t.Helper()
	in, err := db.InboxOf(asPerson(who), who.ID)
	if err != nil {
		t.Fatal(err)
	}
	out := []Notice{}
	for _, n := range in.Notices {
		if n.Kind == "removed" || n.Kind == "moved" {
			out = append(out, n)
		}
	}
	return out
}

// embedding is a page of owner, in a collection of their own, that embeds each of the addresses in a block of its own.
func embedding(t *testing.T, db *DB, ctx context.Context, owner account.User, refs ...string) Object {
	t.Helper()
	space, err := db.CreateCollection(ctx, owner, "Of "+owner.Login, "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := db.CreatePage(ctx, owner, "Notes of "+owner.Login, space.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range refs {
		if _, err := db.AddBlock(ctx, page.ID, owner.ID, "", `::embed{ref="`+ref+`"}`); err != nil {
			t.Fatal(err)
		}
	}
	return page
}

// source is a page of anna with a part and a second block, which bob reads and carl does not.
func source(t *testing.T, db *DB, ctx context.Context) (space, page Object, first, second Block) {
	t.Helper()
	space, err := db.CreateCollection(ctx, anna, "Team", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if page, err = db.CreatePage(ctx, anna, "Errors", space.ID); err != nil {
		t.Fatal(err)
	}
	if first, err = db.AddBlock(ctx, page.ID, anna.ID, "", "Error: <!-- part t1 -->disk full<!-- /part t1 -->."); err != nil {
		t.Fatal(err)
	}
	if second, err = db.AddBlock(ctx, page.ID, anna.ID, first.ID, "The network is down."); err != nil {
		t.Fatal(err)
	}
	return space, page, first, second
}

// wantHint checks the one notice of a person: its kind, its page, its address (empty for what they may not read) and
// that who did it is said with the address only.
func wantHint(t *testing.T, db *DB, who account.User, kind, page, ref string) {
	t.Helper()
	got := hintsOf(t, db, who)
	by := "Anna Berg"
	if ref == "" {
		by = ""
	}
	if len(got) != 1 || got[0].Kind != kind || got[0].Page != page || got[0].Ref != ref || got[0].By != by {
		t.Errorf("%s: want %s on %s of %q by %q, got %+v", who.Login, kind, page, ref, by, got)
	}
}

// wantSource checks the title and the words of the one notice of a person.
func wantSource(t *testing.T, db *DB, who account.User, title, words string) {
	t.Helper()
	got := hintsOf(t, db, who)
	if len(got) != 1 || got[0].SourceTitle != title || got[0].String() != words {
		t.Errorf("%s: want %q of source %q, got %+v", who.Login, words, title, got)
	}
}

// TestWhatIsDeletedEverywhereIsTold (T-223): the owners of the pages that embed a block or part deleted everywhere are
// told, once per page; one who could not read it learns no address and no name; the one deleting and another tenant
// get nothing.
func TestWhatIsDeletedEverywhereIsTold(t *testing.T) {
	db, ctx := setup(t)
	space, src, first, second := source(t, db, ctx)
	ref := src.ID + "#" + second.ID
	bobs := embedding(t, db, ctx, bob, ref, ref, src.ID+"#"+first.ID+".t1")
	carls := embedding(t, db, ctx, carl, ref)
	embedding(t, db, ctx, anna, ref)

	// Another tenant has a page that embeds the very same address.
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	erik := account.User{ID: "u-erik", Login: "erik", Name: "Erik"}
	if err := db.SeeAccount(acme, erik); err != nil {
		t.Fatal(err)
	}
	embedding(t, db, acme, erik, ref)

	if err := db.DeleteBlockWays(ctx, src.ID, second.ID, anna.ID, map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
		t.Fatal(err)
	}
	wantHint(t, db, bob, "removed", bobs.ID, ref)
	wantHint(t, db, carl, "removed", carls.ID, "")
	wantSource(t, db, bob, "Errors", "Anna Berg deleted Errors · #"+second.ID+", which Notes of bob embeds")
	wantSource(t, db, carl, "", "something Notes of carl embeds was deleted")
	if got := hintsOf(t, db, anna); len(got) != 0 {
		t.Errorf("who deletes is not told: %+v", got)
	}
	var elsewhere int
	if err := db.pool.QueryRow(acme, "SELECT count(*) FROM notices").Scan(&elsewhere); err != nil || elsewhere != 0 {
		t.Errorf("nothing of it is in the other tenant: %d %v", elsewhere, err)
	}
	if got := times(t, db, bob); got != 1 {
		t.Errorf("one page with two embeddings is told once: %d", got)
	}

	// A part that goes with an edit counts into the unread notice.
	if _, err := db.EditBlockWays(ctx, src.ID, first.ID, anna.ID, "Error.", map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
		t.Fatal(err)
	}
	wantHint(t, db, bob, "removed", bobs.ID, src.ID+"#"+first.ID+".t1")
	if got := times(t, db, bob); got != 2 {
		t.Errorf("a further one counts into it: %d", got)
	}

	// Who may no longer read the page is told no title: the notice falls back to the address it kept.
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	address := src.ID + "#" + first.ID + ".t1"
	wantSource(t, db, bob, "", "Anna Berg deleted "+address+", which Notes of bob embeds (2 times)")
}

// TestAPageThatGoesToTheTrashIsTold (T-223): deleting a page with something of it embedded elsewhere tells the owners,
// with a way chosen or without.
func TestAPageThatGoesToTheTrashIsTold(t *testing.T) {
	for name, remove := range map[string]func(*DB, context.Context, string) error{
		"everywhere": func(db *DB, ctx context.Context, id string) error {
			return db.DeleteWays(ctx, id, anna.ID, map[string]Way{"*": {Way: WayEverywhere}})
		},
		"without a way": func(db *DB, ctx context.Context, id string) error { return db.Delete(ctx, id, anna.ID) },
	} {
		t.Run(name, func(t *testing.T) {
			db, ctx := setup(t)
			space, src, _, second := source(t, db, ctx)
			whole := src.ID
			bobs := embedding(t, db, ctx, bob, src.ID+"#"+second.ID)
			carls := embedding(t, db, ctx, carl, whole)
			// A page that goes along is not told of.
			inside, err := db.CreatePage(ctx, anna, "Inside", space.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.AddBlock(ctx, inside.ID, anna.ID, "", `::embed{ref="`+whole+`"}`); err != nil {
				t.Fatal(err)
			}
			if err := remove(db, ctx, space.ID); err != nil {
				t.Fatal(err)
			}
			wantHint(t, db, bob, "removed", bobs.ID, src.ID+"#"+second.ID)
			wantHint(t, db, carl, "removed", carls.ID, "")
			// The title of a page in the trash is still told to who may read it.
			wantSource(t, db, bob, "Errors", "Anna Berg deleted Errors · #"+second.ID+", which Notes of bob embeds")
			wantSource(t, db, carl, "", "something Notes of carl embeds was deleted")
			if got := hintsOf(t, db, anna); len(got) != 0 {
				t.Errorf("who deletes is not told: %+v", got)
			}
		})
	}
}

// TestACopyIsToldOnce (T-223): the copies way keeps its own notice and adds none.
func TestACopyIsToldOnce(t *testing.T) {
	db, ctx := setup(t)
	_, src, _, second := source(t, db, ctx)
	embedding(t, db, ctx, bob, src.ID+"#"+second.ID)
	if err := db.DeleteWays(ctx, src.ID, anna.ID, map[string]Way{"*": {Way: WayCopies}}); err != nil {
		t.Fatal(err)
	}
	if got := told(t, db, bob); !same(got, "copy Anna Berg") {
		t.Errorf("bob's notices: %v", got)
	}
}

// TestWhatMovesIsTold (T-223): a move rewrites the references also in pages the mover may not change, and their owners
// are told, with the new address only where they may read it.
func TestWhatMovesIsTold(t *testing.T) {
	db, ctx := setup(t)
	space, src, _, second := source(t, db, ctx)
	ref := src.ID + "#" + second.ID
	bobs := embedding(t, db, ctx, bob, ref)
	carls := embedding(t, db, ctx, carl, ref)
	own := embedding(t, db, ctx, anna, ref)
	to, err := db.CreatePage(ctx, anna, "Network", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	moved, err := db.MoveBlockTo(ctx, src.ID, second.ID, anna.ID, to.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	wantHint(t, db, bob, "moved", bobs.ID, to.ID+"#"+moved)
	wantHint(t, db, carl, "moved", carls.ID, "")
	if got := hintsOf(t, db, anna); len(got) != 0 {
		t.Errorf("the mover may change %s and is not told: %+v", own.ID, got)
	}
}

// wantMoved checks what bob, who read the source, and carl, who did not, are told of a move. title is the name of the
// place it went, which bob sees only if he reads that too; named is how his notice says the place.
func wantMoved(t *testing.T, db *DB, bobs, carls Object, to, title, named string) {
	t.Helper()
	wantHint(t, db, bob, "moved", bobs.ID, to)
	wantSource(t, db, bob, title, "Anna Berg moved something Notes of bob embeds to "+named)
	wantHint(t, db, carl, "moved", carls.ID, "")
	wantSource(t, db, carl, "", "something Notes of carl embeds was moved")
}

// TestWhoReadsOnlyTheDestinationLearnsNothing (B-77): what is told of a move depends on the page it leaves. carl reads
// where it lands and not where it was; bob the other way round.
func TestWhoReadsOnlyTheDestinationLearnsNothing(t *testing.T) {
	db, ctx := setup(t)
	_, src, _, second := source(t, db, ctx)
	ref := src.ID + "#" + second.ID
	bobs := embedding(t, db, ctx, bob, ref)
	carls := embedding(t, db, ctx, carl, ref)
	open, err := db.CreateCollection(ctx, anna, "Open", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, open.ID, Actor{ID: anna.ID}, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	to, err := db.CreatePage(ctx, anna, "Network", open.ID)
	if err != nil {
		t.Fatal(err)
	}
	moved, err := db.MoveBlockTo(ctx, src.ID, second.ID, anna.ID, to.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	wantMoved(t, db, bobs, carls, to.ID+"#"+moved, "", to.ID+"#"+moved)
}

// TestAMoveByANewMasterIsTold (B-77): a master chosen at deletion moves the content; the other uses are rewritten, and
// their owners are told by the same rule.
func TestAMoveByANewMasterIsTold(t *testing.T) {
	db, ctx := setup(t)
	space, src, _, second := source(t, db, ctx)
	ref := src.ID + "#" + second.ID
	bobs := embedding(t, db, ctx, bob, ref)
	carls := embedding(t, db, ctx, carl, ref)
	master, err := db.CreatePage(ctx, anna, "Network", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	block, err := db.AddBlock(ctx, master.ID, anna.ID, "", `::embed{ref="`+ref+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	to := master.ID + "#" + block.ID
	if err := db.DeleteBlockWays(ctx, src.ID, second.ID, anna.ID, map[string]Way{"*": {Way: WayMaster, Master: to}}); err != nil {
		t.Fatal(err)
	}
	wantMoved(t, db, bobs, carls, to, "Network", "Network · #"+block.ID)
}

// TestThePersonIsToldWhatTheirAgentDeletes (B-77): as with replies and mentions, what an agent does is not what its
// person did, so the person is told, also of a page of their own.
func TestThePersonIsToldWhatTheirAgentDeletes(t *testing.T) {
	db, ctx := setup(t)
	_, src, _, second := source(t, db, ctx)
	ref := src.ID + "#" + second.ID
	own := embedding(t, db, ctx, anna, ref)
	if err := db.DeleteBlockWays(asAgent(anna), src.ID, second.ID, anna.ID, map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
		t.Fatal(err)
	}
	got := hintsOf(t, db, anna)
	if len(got) != 1 || got[0].Page != own.ID || got[0].Ref != ref || !got[0].Agent {
		t.Errorf("anna: want the deletion of her agent on %s, got %+v", own.ID, got)
	}
}
