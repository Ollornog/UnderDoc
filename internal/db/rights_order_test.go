// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// Changes of rights on deep levels go one after the other (T-15). Breaking the inheritance deep down copies what holds
// from above: a deny given above while the break is under way must be copied, not lost to a copy read before it. A
// change of entries deep down decides whether its actor still manages the object after a change above finished.
func TestRightsChangesOnDeepLevelsGoOneAfterTheOther(t *testing.T) {
	db, ctx := setup(t)
	if err := db.SeeAccount(ctx, bob); err != nil {
		t.Fatal(err)
	}
	space, _ := db.createShared(ctx, anna, "Space")
	x, _ := db.CreateFolder(ctx, anna, "X", space.ID)
	y, _ := db.CreateFolder(ctx, anna, "Y", x.ID)
	deep, _ := db.CreatePage(ctx, anna, "Deep", y.ID)
	if ok, _ := db.May(ctx, deep.ID, bob.ID, ActRead); !ok {
		t.Fatal("bob reads Deep through the tenant")
	}
	// A change above under way: a deny of read for bob on X, written and not committed yet.
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := setEntries(ctx, tx, x.ID, ToPerson, bob.ID, []string{ActRead}, map[string]string{ActRead: Deny}, true, anna.ID); err != nil {
		t.Fatal(err)
	}
	// Breaking the inheritance of Deep meanwhile waits for it.
	done := make(chan error, 1)
	go func() { done <- db.SetInherit(asPerson(anna), deep.ID, Actor{ID: anna.ID}, false) }()
	select {
	case err := <-done:
		t.Fatalf("breaking went on while a change above was under way: %v", err)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if ok, _ := db.May(ctx, deep.ID, bob.ID, ActRead); ok {
		t.Error("the deny given above while Deep broke its inheritance was lost: bob reads Deep")
	}
	d, _ := db.Decide(ctx, deep.ID, bob.ID, ActRead, false)
	if d.Object != deep.ID {
		t.Errorf("the deny is not copied onto Deep: decided on %s", d.Object)
	}

	// Carl manages X; while a change above takes that away, his change on Y waits for it and is then refused.
	if err := db.SetGrant(ctx, x.ID, Actor{ID: anna.ID}, ToPerson, carl.ID, RoleManage); err != nil {
		t.Fatal(err)
	}
	tx, err = db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := setEntries(ctx, tx, x.ID, ToPerson, carl.ID, nil, nil, true, anna.ID); err != nil {
		t.Fatal(err)
	}
	go func() {
		done <- db.SetEntries(asPerson(carl), y.ID, Actor{ID: carl.ID}, ToPerson, bob.ID, map[string]string{ActRead: Allow}, true)
	}()
	select {
	case err := <-done:
		t.Fatalf("a change deep down went on while a change above was under way: %v", err)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrNotAllowed) && !errors.Is(err, ErrNotFound) {
		t.Errorf("carl changed Y after he stopped managing it: %v", err)
	}
	if ok, _ := db.May(ctx, y.ID, bob.ID, ActRead); ok {
		t.Error("bob reads Y through carl's entry")
	}
}

// Two transfers of one object at once (B-10): both are asked by its owner while another change of rights is under way,
// so both find Anna the owner before they wait. Under the lock the second finds the object given away by the first and
// is refused; Anna keeps what she held, and the one who did not get it holds what they held before.
func TestTwoTransfersOfOwnershipAtOnce(t *testing.T) {
	db, ctx := setup(t)
	for _, u := range []account.User{bob, carl} {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	team, _ := db.createShared(ctx, anna, "Team")
	before := role(t, db, team.ID, bob.ID) // what the tenant gives everyone of it
	// Anna manages Team by an entry of her own besides owning it, which she keeps after giving it away: still managing,
	// only the owner (or an administrator) gives it on.
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToPerson, anna.ID, RoleManage); err != nil {
		t.Fatal(err)
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	for _, to := range []string{bob.ID, carl.ID} {
		go func() { done <- db.TransferOwner(asPerson(anna), team.ID, Actor{ID: anna.ID}, to) }()
	}
	select {
	case err := <-done:
		t.Fatalf("a transfer went on while a change of rights was under way: %v", err)
	case <-time.After(400 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var refused int
	for range 2 {
		switch err := <-done; {
		case errors.Is(err, ErrNotAllowed):
			refused++
		case err != nil:
			t.Fatal(err)
		}
	}
	if refused != 1 {
		t.Errorf("%d of two transfers by the former owner were refused, want 1", refused)
	}
	owner, other := role(t, db, team.ID, bob.ID), role(t, db, team.ID, carl.ID)
	if owner != RoleOwner {
		owner, other = other, owner
	}
	if owner != RoleOwner || other != before {
		t.Errorf("after two transfers at once: bob %q, carl %q; want one owner and the other %q as before", role(t, db, team.ID, bob.ID), role(t, db, team.ID, carl.ID), before)
	}
	if got := role(t, db, team.ID, anna.ID); got != RoleManage {
		t.Errorf("anna, the former owner, keeps her entry: %q", got)
	}

	// An administrator transfers while the owner does: Anna gives Board to Bob first, then Carl as an administrator
	// takes it. The former owner who keeps edit is Bob, who owned it when Carl's transfer was made, not Anna.
	board, _ := db.createShared(ctx, anna, "Board")
	tx, err = db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	go func() { done <- db.TransferOwner(asPerson(anna), board.ID, Actor{ID: anna.ID}, bob.ID) }()
	time.Sleep(300 * time.Millisecond) // Anna's transfer waits first, so it goes first
	go func() { done <- db.TransferOwner(asPerson(carl), board.ID, Actor{ID: carl.ID, Admin: true}, carl.ID) }()
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	entries := func(who string) int {
		var n int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM grants WHERE object = $1 AND kind = 'person' AND who = $2", board.ID, who).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := role(t, db, board.ID, carl.ID); got != RoleOwner {
		t.Errorf("carl owns Board: %q", got)
	}
	if entries(bob.ID) == 0 {
		t.Error("bob, the owner Carl took Board from, keeps no edit of his own")
	}
}

// A change of rights waits for the one before it only so long (B-10): in the process when its context ends or after
// rightsWait, and for the lock of the database after rightsWait; it then fails with ErrBusy and changes nothing.
func TestAChangeOfRightsWaitsOnlySoLong(t *testing.T) {
	db, ctx := setup(t)
	if err := db.SeeAccount(ctx, bob); err != nil {
		t.Fatal(err)
	}
	space, _ := db.createShared(ctx, anna, "Space")
	grant := func(c context.Context) error {
		return db.SetEntries(c, space.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, map[string]string{ActWrite: Allow}, true)
	}
	within := func(what string, f func() error) error {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- f() }()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the change still waits after 5 s", what)
			return nil
		}
	}
	defer func(old time.Duration) { rightsWait = old }(rightsWait)
	rightsWait = 300 * time.Millisecond

	// Another change of this process holds the mutex: the context ends first, then the wait ends.
	if err := db.rights.lock(ctx); err != nil {
		t.Fatal(err)
	}
	rightsWait = time.Hour
	short, cancel := context.WithTimeout(asPerson(anna), 200*time.Millisecond)
	defer cancel()
	if err := within("the context ended", func() error { return grant(short) }); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("with its context ended: %v", err)
	}
	rightsWait = 300 * time.Millisecond
	if err := within("rightsWait passed", func() error { return grant(asPerson(anna)) }); !errors.Is(err, ErrBusy) {
		t.Errorf("after rightsWait in the process: %v", err)
	}
	db.rights.unlock()

	// Another instance holds the lock of the database.
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockRights(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := within("the lock of the database", func() error { return grant(asPerson(anna)) }); !errors.Is(err, ErrBusy) {
		t.Errorf("after rightsWait in the database: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	held := func() int {
		var n int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM grants WHERE object = $1 AND kind = 'person' AND who = $2", space.ID, bob.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := held(); n != 0 {
		t.Errorf("a change that gave up was made: bob holds %d entries", n)
	}
	// Once nothing holds it, the change goes through, and the lock of the database waits as before for the rest.
	if err := grant(asPerson(anna)); err != nil {
		t.Fatal(err)
	}
	if n := held(); n != 1 {
		t.Errorf("the change once nothing holds the lock: bob holds %d entries", n)
	}
	var timeout string
	if err := db.pool.QueryRow(ctx, "SHOW lock_timeout").Scan(&timeout); err != nil || timeout != "0" {
		t.Errorf("lock_timeout of the pool after a change: %q %v", timeout, err)
	}
}
