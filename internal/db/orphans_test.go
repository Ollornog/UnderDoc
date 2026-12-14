// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// orphanTree is the tree of deletionTree with bob's page Y in P and his page Z below Y, A deleted by anna 40 days ago,
// and Y and Z alive again below P: what a deletion at the same moment as making Y left before B-13.
func orphanTree(t *testing.T, db *DB) (a, p, y, z Object) {
	t.Helper()
	ctx := inMain()
	_, a, p = deletionTree(t, db)
	var err error
	if y, err = db.CreatePage(ctx, bob, "Y", p.ID); err != nil {
		t.Fatal(err)
	}
	if z, err = db.CreatePage(ctx, bob, "Z", y.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(asPerson(anna), a.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = now() - interval '40 days' WHERE id = ANY ($1::text[])",
		[]string{a.ID, p.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = ANY ($1::text[])",
		[]string{y.ID, z.ID}); err != nil {
		t.Fatal(err)
	}
	return a, p, y, z
}

// deletedState returns when an object was deleted and by whom, nil and "" when it is alive.
func deletedState(t *testing.T, db *DB, id string) (*time.Time, string) {
	t.Helper()
	var at *time.Time
	var by *string
	if err := db.pool.QueryRow(inMain(), "SELECT deleted_at, deleted_by FROM objects WHERE id = $1", id).Scan(&at, &by); err != nil {
		t.Fatal(err)
	}
	if by == nil {
		return at, ""
	}
	return at, *by
}

// A page alive below something in the trash, as a deletion before B-13 left it, goes into the trash with what is below
// it (T-52): deleted by whoever deleted its place, at the moment of the repair, not of its place, whose 30 days are over.
// It shows in the trash of both, the log keeps it, the trash goes by itself again, and its place comes back without it.
func TestARepairPutsALiveOrphanIntoTheTrash(t *testing.T) {
	db, ctx := setup(t)
	a, p, y, z := orphanTree(t, db)
	if list, err := db.Orphans(ctx); err != nil || len(list) != 1 || list[0].ID != y.ID || list[0].DeletedBy != anna.ID {
		t.Fatalf("orphans before the repair = %+v, %v", list, err)
	}
	before := time.Now().Add(-time.Minute)
	repaired, err := db.RepairOrphans(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(repaired) != 1 || repaired[0].ID != y.ID || repaired[0].Objects != 2 || repaired[0].Parent != p.ID {
		t.Fatalf("repaired = %+v", repaired)
	}
	for _, id := range []string{y.ID, z.ID} {
		at, by := deletedState(t, db, id)
		if at == nil || at.Before(before) {
			t.Errorf("%s deleted at %v, not now", id, at)
		}
		if by != anna.ID {
			t.Errorf("%s deleted by %q, not by anna, who deleted its place", id, by)
		}
	}
	if list, err := db.Orphans(ctx); err != nil || len(list) != 0 {
		t.Errorf("orphans after the repair = %+v, %v", list, err)
	}
	// In the trash of anna, who deleted its place, and of bob, whose it is: each as a deletion of its own, Z with it.
	for _, who := range []string{anna.ID, bob.ID} {
		list, err := db.Trash(ctx, who)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, x := range list {
			if x.ID == z.ID {
				t.Errorf("Z shows in the trash of %s on its own", who)
			}
			if x.ID == y.ID {
				found = true
				if !x.PlaceDeleted {
					t.Errorf("Y in the trash of %s does not tell that its place is in the trash", who)
				}
			}
		}
		if !found {
			t.Errorf("Y is not in the trash of %s", who)
		}
	}
	entries, err := db.LogEntries(ctx, Actor{ID: anna.ID, Admin: true}, LogFilter{Object: y.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Action != LogOrphan || !strings.Contains(entries[0].Detail, p.ID) ||
		!strings.Contains(entries[0].Detail, anna.Name) || !strings.Contains(entries[0].Detail, "2 objects") {
		t.Errorf("log of Y = %+v", entries)
	}
	// The trash goes by itself again: nothing alive is told, and A and P wait for Y, whose time runs from now.
	if _, err := db.ExpireTrash(ctx, time.Now().Add(-TrashDays*24*time.Hour)); err != nil {
		t.Errorf("emptying the trash after the repair = %v", err)
	}
	for _, id := range []string{a.ID, p.ID, y.ID, z.ID} {
		if at, _ := deletedState(t, db, id); at == nil {
			t.Errorf("%s alive after the run", id)
		}
	}
	// Once its place is back, Y comes back where it lay, with Z.
	if _, err := db.Restore(asPerson(anna), a.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Restore(asPerson(bob), y.ID, bob.ID); err != nil {
		t.Fatalf("restoring Y into P: %v", err)
	}
	if alive := aliveBelow(t, db, y.ID); len(alive) != 1 || alive[0] != z.ID {
		t.Errorf("alive below Y: %v, not Z", alive)
	}
	// Nothing left: a second repair does nothing.
	if again, err := db.RepairOrphans(ctx, ""); err != nil || len(again) != 0 {
		t.Errorf("a second repair = %+v, %v", again, err)
	}
}

// A page made below the orphan while the repair runs goes into the trash with it, as with a deletion (B-13).
func TestARepairTakesAPageMadeBelowMeanwhile(t *testing.T) {
	db, ctx := setup(t)
	_, _, y, z := orphanTree(t, db)
	held := begin(t, db)
	w, err := insertObject(ctx, held, Object{Kind: KindPage, Title: "W", Owner: bob.ID, Parent: z.ID})
	if err != nil {
		t.Fatal(err)
	}
	var repaired []Orphan
	if err := whileHeld(t, db, held, func() error {
		var err error
		repaired, err = db.RepairOrphans(ctx, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(repaired) != 1 || repaired[0].ID != y.ID || repaired[0].Objects != 3 {
		t.Errorf("repaired = %+v", repaired)
	}
	if at, _ := deletedState(t, db, w.ID); at == nil {
		t.Error("W, made below Z meanwhile, stays alive below something in the trash")
	}
}

// A restore of the place at the same moment comes first: the repair waits for it and then finds no orphan, so the page
// stays alive where its place is back.
func TestARepairWaitsForARestoreOfThePlace(t *testing.T) {
	db, ctx := setup(t)
	a, p, y, _ := orphanTree(t, db)
	held := begin(t, db)
	if _, err := held.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = ANY ($1::text[])",
		[]string{a.ID, p.ID}); err != nil {
		t.Fatal(err)
	}
	var repaired []Orphan
	if err := whileHeld(t, db, held, func() error {
		var err error
		repaired, err = db.RepairOrphans(ctx, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(repaired) != 0 {
		t.Errorf("repaired beside a restore of its place: %+v", repaired)
	}
	if at, _ := deletedState(t, db, y.ID); at != nil {
		t.Error("Y went into the trash although its place came back")
	}
}

// A repair is for the tenant of ctx only.
func TestARepairStaysInItsTenant(t *testing.T) {
	db, ctx := setup(t)
	_, _, y, _ := orphanTree(t, db)
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	other := tenant.With(context.Background(), "acme")
	if list, err := db.Orphans(other); err != nil || len(list) != 0 {
		t.Errorf("orphans of another tenant = %+v, %v", list, err)
	}
	if repaired, err := db.RepairOrphans(other, ""); err != nil || len(repaired) != 0 {
		t.Errorf("a repair in another tenant = %+v, %v", repaired, err)
	}
	if at, _ := deletedState(t, db, y.ID); at != nil {
		t.Error("a repair in another tenant put Y into the trash")
	}
}
