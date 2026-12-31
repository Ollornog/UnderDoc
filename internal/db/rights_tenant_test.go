// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// linkIn makes, in a tenant, a space of anna with a page and a link to edit it, and dora to take it and bob to be given
// an entry.
func linkIn(t *testing.T, db *DB, ctx context.Context) (Object, Link) {
	t.Helper()
	for _, u := range []account.User{anna, bob, dora} {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	team, err := db.createShared(ctx, anna, "Team")
	if err != nil {
		t.Fatal(err)
	}
	page := must(db.CreatePage(ctx, anna, "Plan", team.ID))
	link, _, err := db.CreateLink(ctx, page.ID, Actor{ID: anna.ID}, NewLink{Mode: LinkEdit})
	if err != nil {
		t.Fatal(err)
	}
	return team, link
}

// TestTheRightsLockIsHeldPerTenant: a change of rights under way in one tenant, in this process and in the database,
// does not hold back taking a link or unlocking an account in another (T-126); in the same tenant they still wait for
// it, and give up after rightsWait (B-10).
func TestTheRightsLockIsHeldPerTenant(t *testing.T) {
	db := open(t)
	main := inMain()
	if _, err := db.CreateTenant(main, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	_, inMainLink := linkIn(t, db, main)
	_, inAcmeLink := linkIn(t, db, acme)
	defer func(old time.Duration) { rightsWait = old }(rightsWait)
	rightsWait = 2 * time.Second

	// A change of rights of Main holds the mutex of the process and the lock of the database.
	unlock, err := db.rights.lock(main)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.pool.Begin(main)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(main) }()
	if err := lockRights(main, tx); err != nil {
		t.Fatal(err)
	}
	quick := func(what string, f func() error) {
		t.Helper()
		start := time.Now()
		if err := f(); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		if took := time.Since(start); took > time.Second {
			t.Errorf("%s waited %v for the change in another tenant", what, took)
		}
	}
	quick("a link taken in another tenant", func() error { return db.UseLink(acme, inAcmeLink.ID, dora.ID) })
	if _, err := db.SetLocked(acme, dora.ID, true, anna.ID); err != nil {
		t.Fatal(err)
	}
	quick("an account unlocked in another tenant", func() error { _, err := db.SetLocked(acme, dora.ID, false, anna.ID); return err })
	if err := db.UseLink(main, inMainLink.ID, dora.ID); !errors.Is(err, ErrBusy) {
		t.Errorf("a link taken in the same tenant: %v", err)
	}
	// The same in the database alone, as another instance holds it: the mutex of this process is free.
	unlock()
	if err := db.UseLink(main, inMainLink.ID, dora.ID); !errors.Is(err, ErrBusy) {
		t.Errorf("a link taken while another instance changes rights of the tenant: %v", err)
	}
	if err := tx.Rollback(main); err != nil {
		t.Fatal(err)
	}
	if err := db.UseLink(main, inMainLink.ID, dora.ID); err != nil {
		t.Errorf("once nothing holds it: %v", err)
	}
}

// TestChangesOfRightsOfManyTenantsShareTheRoom: changes of rights of more tenants at once than the pool has connections
// all finish (T-126): only a part of the pool holds them, so each finds a connection for the reads it makes through the
// pool while it holds its transaction (the check of who manages, db.forRights).
func TestChangesOfRightsOfManyTenantsShareTheRoom(t *testing.T) {
	urls := pgtest.URL(t)
	urls.App += "&pool_max_conns=2"
	db, err := Open(inMain(), urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if db.rights.room != 1 {
		t.Fatalf("the room of a pool of two: %d", db.rights.room)
	}
	names := []string{"t1", "t2", "t3", "t4", "t5"}
	spaces := map[string]Object{}
	for _, name := range names {
		if _, err := db.CreateTenant(inMain(), name, name); err != nil {
			t.Fatal(err)
		}
		spaces[name], _ = linkIn(t, db, tenant.With(context.Background(), name))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var wait sync.WaitGroup
	errs := make(chan error, len(names))
	for _, name := range names {
		wait.Add(1)
		go func() {
			defer wait.Done()
			errs <- db.SetEntries(tenant.With(ctx, name), spaces[name].ID, Actor{ID: anna.ID}, ToPerson, bob.ID, map[string]string{ActWrite: Allow}, true)
		}()
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a change of rights of one of many tenants: %v", err)
		}
	}
}
