// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// teamPage is a page of anna that bob and carl may comment on, dora not at all.
func teamPage(t *testing.T, db *DB, ctx context.Context) (space, page Object) {
	t.Helper()
	space, err := db.CreateCollection(ctx, anna, "Team", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{bob.ID, carl.ID} {
		if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, who, RoleComment); err != nil {
			t.Fatal(err)
		}
	}
	if page, err = db.CreatePage(ctx, anna, "Plan", space.ID); err != nil {
		t.Fatal(err)
	}
	return space, page
}

// say adds a comment as the person in the browser, or fails.
func say(t *testing.T, db *DB, page string, who account.User, parent int64, body string) int64 {
	t.Helper()
	c, err := db.AddComment(asPerson(who), page, who.ID, "", body, parent)
	if err != nil {
		t.Fatalf("%s comments: %v", who.Login, err)
	}
	return c.ID
}

// told are the notices of a person as their inbox shows them, as "kind by login".
func told(t *testing.T, db *DB, who account.User) []string {
	t.Helper()
	in, err := db.InboxOf(asPerson(who), who.ID)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, n := range in.Notices {
		out = append(out, n.Kind+" "+n.By)
	}
	if in.Counts.Notices != len(out) {
		t.Errorf("%s: %d notices counted, %d listed", who.Login, in.Counts.Notices, len(out))
	}
	return out
}

// times is what the first notice of a person's inbox stands for.
func times(t *testing.T, db *DB, who account.User) int {
	t.Helper()
	in, err := db.InboxOf(asPerson(who), who.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Notices) == 0 {
		return 0
	}
	return in.Notices[0].Times
}

// stored counts the notices kept for an account, shown or not.
func stored(t *testing.T, db *DB, who account.User) int {
	t.Helper()
	var n int
	if err := db.pool.QueryRow(inMain(), "SELECT count(*) FROM notices WHERE account = $1", who.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAReplyTellsTheThread (T-216): a reply tells the author of the comment and those who answered before, never the one
// who writes it, and not for a first comment.
func TestAReplyTellsTheThread(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	root := say(t, db, page.ID, bob, 0, "Is the date right?")
	if n := stored(t, db, anna) + stored(t, db, bob) + stored(t, db, carl); n != 0 {
		t.Fatalf("a first comment answers nobody: %d notices", n)
	}
	say(t, db, page.ID, anna, root, "Yes.")
	if got := told(t, db, bob); !same(got, "reply Anna Berg") {
		t.Errorf("bob is told of anna's reply: %v", got)
	}
	if n := stored(t, db, anna); n != 0 {
		t.Errorf("anna is not told of her own reply: %d", n)
	}
	say(t, db, page.ID, carl, root, "I doubt it.")
	if got := told(t, db, anna); !same(got, "reply Carl") {
		t.Errorf("who answered before is told: %v", got)
	}
	if got := told(t, db, bob); !same(got, "reply Carl") || times(t, db, bob) != 2 {
		t.Errorf("the second reply counts into the unread notice: %v", got)
	}
	if n := stored(t, db, carl); n != 0 {
		t.Errorf("carl is not told of his own reply: %d", n)
	}
	// A thread of one's own: an own reply tells nobody.
	own := say(t, db, page.ID, anna, 0, "Note to self.")
	before := stored(t, db, anna)
	say(t, db, page.ID, anna, own, "Done.")
	if n := stored(t, db, anna); n != before {
		t.Errorf("an own reply to an own comment: %d notices more", n-before)
	}
	in, err := db.InboxOf(asPerson(bob), bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	n := in.Notices[0]
	if n.Page != page.ID || n.PageTitle != "Plan" || n.Agent || n.String() != "Carl replied to your comment on Plan (2 times)" {
		t.Errorf("what the notice says: %+v %q", n, n.String())
	}
}

// TestAReplyTellsOnlyReaders (T-216): who may not read the page any more is not told, and a notice they already have
// shows nothing, not even in the counts.
func TestAReplyTellsOnlyReaders(t *testing.T) {
	db, ctx := setup(t)
	space, page := teamPage(t, db, ctx)
	root := say(t, db, page.ID, bob, 0, "Is the date right?")
	say(t, db, page.ID, carl, root, "I think so.")
	say(t, db, page.ID, anna, root, "Yes.")
	if got := told(t, db, carl); !same(got, "reply Anna Berg") {
		t.Fatalf("carl, while he reads: %v", got)
	}
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, carl.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	if got := told(t, db, carl); len(got) != 0 {
		t.Errorf("the notice of a page carl lost: %v", got)
	}
	if list, err := db.Notices(asAgent(carl), carl.ID, 10); err != nil || len(list) != 0 {
		t.Errorf("nor by the count an agent hears: %v %v", list, err)
	}
	sum := func() (n int) {
		if err := db.pool.QueryRow(inMain(), "SELECT coalesce(sum(times), 0) FROM notices WHERE account = $1", carl.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	kept := sum()
	say(t, db, page.ID, anna, root, "And again.")
	if n := sum(); n != kept {
		t.Errorf("a reply after the reading went tells carl nothing: %d more", n-kept)
	}
	if got := told(t, db, bob); len(got) != 1 || times(t, db, bob) != 3 {
		t.Errorf("bob still reads and is told: %v", got)
	}
}

// TestADeletedReplyTakesItsNotice (T-216).
func TestADeletedReplyTakesItsNotice(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	root := say(t, db, page.ID, bob, 0, "Is the date right?")
	reply := say(t, db, page.ID, anna, root, "Yes.")
	if err := db.DeleteComment(asPerson(anna), reply, anna.ID); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, db, bob); n != 0 {
		t.Errorf("the notice of a deleted reply: %d", n)
	}
}

// TestAnAgentsReplyTellsItsPersonToo (T-216): what an agent wrote for a person is not their own answer, and the one told
// is judged as a person, whatever their own agents may do.
func TestAnAgentsReplyTellsItsPersonToo(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	root := say(t, db, page.ID, bob, 0, "Is the date right?")
	say(t, db, page.ID, anna, root, "Yes.")
	// Bob lets his agents read nothing: that says nothing of what bob himself reads.
	if err := db.SetAgentLimit(asPerson(bob), bob.ID, []string{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddComment(asAgent(anna), page.ID, anna.ID, "", "Checked the calendar.", root); err != nil {
		t.Fatal(err)
	}
	if got := told(t, db, bob); len(got) != 1 || times(t, db, bob) != 2 {
		t.Errorf("bob is told of the agent's reply: %v", got)
	}
	in, err := db.InboxOf(asPerson(anna), anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Notices) != 1 || !in.Notices[0].Agent || in.Notices[0].String() != "an agent for Anna Berg replied to your comment on Plan" {
		t.Errorf("anna is told what her agent answered in her thread: %+v", in.Notices)
	}
}

// same tells whether a list holds exactly these, in order.
func same(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
