// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// recent is the list of an account by titles, newest first.
func recent(t *testing.T, db *DB, who account.User) []string {
	t.Helper()
	list, _, err := db.Recents(asPerson(who), who.ID)
	if err != nil {
		t.Fatalf("%s reads the list: %v", who.Login, err)
	}
	titles := []string{}
	for _, f := range list {
		titles = append(titles, f.Title)
	}
	return titles
}

func viewed(t *testing.T, db *DB, who account.User, object string) {
	t.Helper()
	if err := db.Viewed(asPerson(who), who.ID, object); err != nil {
		t.Fatalf("%s views: %v", who.Login, err)
	}
}

// TestRecentsHoldTheNewestOfTheReadable (T-220): newest first, opening again moves up, only what may be read, and what
// one may not read answers as what is not there.
func TestRecentsHoldTheNewestOfTheReadable(t *testing.T) {
	db, ctx := setup(t)
	db.SetRecents(RecentsOn)
	space, page := teamPage(t, db, ctx)
	viewed(t, db, bob, space.ID)
	viewed(t, db, bob, page.ID)
	viewed(t, db, bob, space.ID)
	if got := fmt.Sprint(recent(t, db, bob)); got != "[Team Plan]" {
		t.Fatalf("bob's list: %v", got)
	}
	private, err := db.CreateCollection(ctx, anna, "Mine", "")
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"what bob may not read": private.ID, "what is not there": "0000000000"} {
		if err := db.Viewed(asPerson(bob), bob.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := db.Delete(ctx, page.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(recent(t, db, bob)); got != "[Team]" {
		t.Errorf("with the page in the trash: %v", got)
	}
}

// TestRecentsWithoutTheReading: an entry whose object the account may not read any more shows nothing.
func TestRecentsWithoutTheReading(t *testing.T) {
	db, ctx := setup(t)
	db.SetRecents(RecentsOn)
	_, page := teamPage(t, db, ctx)
	viewed(t, db, bob, page.ID)
	// A row put there past the door, for an object bob may not read: the view still shows nothing of it.
	private, err := db.CreateCollection(ctx, anna, "Mine", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(asPerson(bob), "INSERT INTO recents (account, object) VALUES ($1, $2)", bob.ID, private.ID); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(recent(t, db, bob)); got != "[Plan]" {
		t.Errorf("bob's list: %v", got)
	}
}

// TestRecentsBelongToThePersonAlone: no other account, no administrator, and no agent, not even of the same person.
func TestRecentsBelongToThePersonAlone(t *testing.T) {
	db, ctx := setup(t)
	db.SetRecents(RecentsOn)
	_, page := teamPage(t, db, ctx)
	viewed(t, db, bob, page.ID)
	if got := recent(t, db, anna); len(got) != 0 {
		t.Errorf("anna, the administrator, sees %v", got)
	}
	var n int
	if err := db.pool.QueryRow(asPerson(anna), "SELECT count(*) FROM recents").Scan(&n); err != nil || n != 0 {
		t.Errorf("a query with no condition sees %d rows of another account, %v", n, err)
	}
	key := bob
	key.AuthKind = account.AuthAPIKey
	agent := account.With(inMain(), key)
	for name, err := range map[string]error{
		"view":   db.Viewed(agent, bob.ID, page.ID),
		"clear":  db.ClearRecents(agent, bob.ID),
		"switch": db.SwitchRecents(agent, bob.ID, true),
		"list":   func() error { _, _, err := db.Recents(agent, bob.ID); return err }(),
	} {
		if !errors.Is(err, ErrAgent) && !errors.Is(err, ErrSession) {
			t.Errorf("a key may %s: %v", name, err)
		}
	}
	for name, err := range map[string]error{
		"view":   db.Viewed(asPerson(anna), bob.ID, page.ID),
		"clear":  db.ClearRecents(asPerson(anna), bob.ID),
		"switch": db.SwitchRecents(asPerson(anna), bob.ID, true),
	} {
		if !errors.Is(err, ErrSession) {
			t.Errorf("anna may %s bob's list: %v", name, err)
		}
	}
	if got := fmt.Sprint(recent(t, db, bob)); got != "[Plan]" {
		t.Errorf("bob's list after that: %v", got)
	}
}

// TestRecentsClearAndOff: clearing empties; switched off, the list is emptied and nothing more is kept.
func TestRecentsClearAndOff(t *testing.T) {
	db, ctx := setup(t)
	db.SetRecents(RecentsOn)
	space, page := teamPage(t, db, ctx)
	viewed(t, db, bob, page.ID)
	if err := db.ClearRecents(asPerson(bob), bob.ID); err != nil {
		t.Fatal(err)
	}
	if got := recent(t, db, bob); len(got) != 0 {
		t.Fatalf("cleared: %v", got)
	}
	viewed(t, db, bob, page.ID)
	if err := db.SwitchRecents(asPerson(bob), bob.ID, true); err != nil {
		t.Fatal(err)
	}
	viewed(t, db, bob, space.ID)
	var rows int
	if err := db.pool.QueryRow(asPerson(bob), "SELECT count(*) FROM recents").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("switched off, %d rows are kept, %v", rows, err)
	}
	if _, off, err := db.Recents(asPerson(bob), bob.ID); err != nil || !off {
		t.Errorf("off = %v, %v", off, err)
	}
	if err := db.SwitchRecents(asPerson(bob), bob.ID, false); err != nil {
		t.Fatal(err)
	}
	if got := recent(t, db, bob); len(got) != 0 {
		t.Errorf("switched on again: %v", got)
	}
	viewed(t, db, bob, page.ID)
	if got := fmt.Sprint(recent(t, db, bob)); got != "[Plan]" {
		t.Errorf("after switching on: %v", got)
	}
}

// TestRecentsAreBounded: one more than MaxRecents drops the oldest.
func TestRecentsAreBounded(t *testing.T) {
	db, ctx := setup(t)
	db.SetRecents(RecentsOn)
	space, page := teamPage(t, db, ctx)
	viewed(t, db, bob, page.ID)
	for i := range MaxRecents {
		made, err := db.CreatePage(ctx, anna, fmt.Sprintf("c%02d", i), space.ID)
		if err != nil {
			t.Fatal(err)
		}
		viewed(t, db, bob, made.ID)
	}
	got := recent(t, db, bob)
	if len(got) != MaxRecents || got[0] != fmt.Sprintf("c%02d", MaxRecents-1) || got[len(got)-1] != "c00" {
		t.Errorf("%d entries, from %s to %s", len(got), got[0], got[len(got)-1])
	}
}
