// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// kept counts the rows of an account's list as they stand in the table.
func kept(t *testing.T, db *DB, who account.User) int {
	t.Helper()
	var n int
	if err := db.pool.QueryRow(asPerson(who), "SELECT count(*) FROM recents").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAnInstanceWithoutRecentsKeepsNone (T-225): off, nothing is written, nobody switches it on, and what was kept
// before goes, in an archived tenant too.
func TestAnInstanceWithoutRecentsKeepsNone(t *testing.T) {
	urls, ctx := pgtest.URL(t), inMain()
	db, err := Open(ctx, urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for _, u := range []account.User{anna, bob, carl} {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	db.SetRecents(RecentsOn)
	// A list in a tenant that is archived by the time of the start.
	if _, err := db.CreateTenant(inMain(), "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	if err := db.SeeAccount(acme, anna); err != nil {
		t.Fatal(err)
	}
	user := anna
	user.AuthKind = account.AuthSession
	there := account.With(acme, user)
	theirs, err := db.createShared(acme, anna, "Acme things")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Viewed(there, anna.ID, theirs.ID); err != nil {
		t.Fatal(err)
	}
	super := superConn(t, urls)
	inAcme := func() (n int) {
		t.Helper()
		if err := super.QueryRow(context.Background(), "SELECT count(*) FROM recents WHERE tenant = 'acme'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if inAcme() != 1 {
		t.Fatalf("acme holds %d rows", inAcme())
	}
	if _, err := asOwner(t, db).Exec(context.Background(), "UPDATE tenants SET state = 'archived' WHERE id = 'acme'"); err != nil {
		t.Fatal(err)
	}
	_, page := teamPage(t, db, ctx)
	viewed(t, db, bob, page.ID)
	viewed(t, db, anna, page.ID)
	db.SetRecents(RecentsOff)
	viewed(t, db, bob, page.ID)
	if list, off, err := db.Recents(asPerson(bob), bob.ID); err != nil || !off || len(list) != 0 {
		t.Errorf("off shows %v, %v, %v", list, off, err)
	}
	if err := db.SwitchRecents(asPerson(bob), bob.ID, false); !errors.Is(err, ErrRecentsOff) {
		t.Errorf("switched on where the instance keeps none: %v", err)
	}
	if err := db.DropRecents(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, a := kept(t, db, bob), kept(t, db, anna); a != 0 || b != 0 {
		t.Errorf("after the start with off: bob %d, anna %d", b, a)
	}
	if n := inAcme(); n != 0 {
		t.Errorf("the archived tenant holds %d rows", n)
	}
	if err := db.ClearRecents(asPerson(bob), bob.ID); err != nil {
		t.Errorf("clearing stays possible: %v", err)
	}
	viewed(t, db, bob, page.ID)
	if n := kept(t, db, bob); n != 0 {
		t.Errorf("a viewing while off wrote %d rows", n)
	}
}

// TestRecentsWaitForTheSwitch (T-225): with optin, the default, nothing is kept until the person switches it on; the
// start drops the lists of those who never did.
func TestRecentsWaitForTheSwitch(t *testing.T) {
	db, ctx := setup(t)
	if db.RecentsMode() != RecentsOptIn {
		t.Fatalf("the default is %q", db.RecentsMode())
	}
	_, page := teamPage(t, db, ctx)
	viewed(t, db, bob, page.ID)
	if n := kept(t, db, bob); n != 0 {
		t.Fatalf("before the switch %d rows", n)
	}
	if _, off, err := db.Recents(asPerson(bob), bob.ID); err != nil || !off {
		t.Errorf("before the switch off = %v, %v", off, err)
	}
	if err := db.SwitchRecents(asPerson(bob), bob.ID, false); err != nil {
		t.Fatal(err)
	}
	viewed(t, db, bob, page.ID)
	if got := fmt.Sprint(recent(t, db, bob)); got != "[Plan]" {
		t.Errorf("after the switch: %v", got)
	}
	// Anna's list stems from a time with "on"; she never switched it on herself.
	db.SetRecents(RecentsOn)
	viewed(t, db, anna, page.ID)
	db.SetRecents(RecentsOptIn)
	if got := recent(t, db, anna); len(got) != 0 {
		t.Errorf("anna, not switched on, sees %v", got)
	}
	if err := db.DropRecents(context.Background()); err != nil {
		t.Fatal(err)
	}
	if a, b := kept(t, db, anna), kept(t, db, bob); a != 0 || b != 1 {
		t.Errorf("after the start with optin: anna %d, bob %d", a, b)
	}
	// Switched off by the person, "on" of the instance does not bring it back.
	if err := db.SwitchRecents(asPerson(bob), bob.ID, true); err != nil {
		t.Fatal(err)
	}
	db.SetRecents(RecentsOn)
	viewed(t, db, bob, page.ID)
	if n := kept(t, db, bob); n != 0 {
		t.Errorf("the stricter holds: %d rows", n)
	}
}
