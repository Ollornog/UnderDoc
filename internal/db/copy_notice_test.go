// SPDX-License-Identifier: MIT

package db

import "testing"

// TestACopyNotWrittenIsToldByWhatIsRead (B-79): where no copy could be written, the owner is told; who could not read
// what went learns no address and no name.
func TestACopyNotWrittenIsToldByWhatIsRead(t *testing.T) {
	db, ctx := setup(t)
	_, src, _, second := source(t, db, ctx)
	ref := src.ID + "#" + second.ID
	bobs := embedding(t, db, ctx, bob, ref)
	carls := embedding(t, db, ctx, carl, ref)
	if err := db.DeleteBlockWays(ctx, src.ID, second.ID, anna.ID, map[string]Way{"*": {Way: WayCopies}}); err != nil {
		t.Fatal(err)
	}
	check := func(login, account, page, ref, by, words string) {
		t.Helper()
		who := bob
		if account == carl.ID {
			who = carl
		}
		in, err := db.InboxOf(asPerson(who), account)
		if err != nil {
			t.Fatal(err)
		}
		if len(in.Notices) != 1 {
			t.Fatalf("%s: %+v", login, in.Notices)
		}
		if n := in.Notices[0]; n.Kind != "copy" || n.Page != page || n.Ref != ref || n.By != by || n.String() != words {
			t.Errorf("%s: want %q, got %q %+v", login, words, n.String(), n)
		}
	}
	check("bob", bob.ID, bobs.ID, ref, "Anna Berg", "Anna Berg deleted "+ref+", which Notes of bob embeds; keep a copy there or remove the embedding")
	check("carl", carl.ID, carls.ID, "", "", "something Notes of carl embeds was deleted")
}
