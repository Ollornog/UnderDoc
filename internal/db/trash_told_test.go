// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The trash emptying itself told the same objects alive in it on every run, every hour, as "emptying the trash
// failed". It tells a set once per tenant now, as an *AliveInTrash with the tenant, and again only when the set changed
// or came back after a repair (T-53).
func TestSomethingAliveInTheTrashIsToldOnce(t *testing.T) {
	db, ctx := setup(t)
	_, p, y, _ := orphanTree(t, db)
	var mu sync.Mutex
	var told [][]string
	// keep runs KeepTrash until it has run the tenant runs times and answers what it told.
	keep := func(runs int32) [][]string {
		t.Helper()
		mu.Lock()
		told = nil
		mu.Unlock()
		var n atomic.Int32
		stop, cancel := context.WithCancel(context.Background())
		on := func(ctx context.Context) bool {
			if n.Add(1) > runs {
				cancel()
			}
			return true
		}
		done := make(chan struct{})
		go func() {
			db.KeepTrash(stop, time.Millisecond, on, func(err error) {
				var alive *AliveInTrash
				if !errors.As(err, &alive) {
					t.Errorf("a failure: %v", err)
					return
				}
				if alive.Tenant != "main" {
					t.Errorf("told in the tenant %q", alive.Tenant)
				}
				mu.Lock()
				told = append(told, alive.IDs)
				mu.Unlock()
			})
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Fatal("KeepTrash did not run")
		}
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(told)
	}
	if got := keep(5); len(got) != 1 || !slices.Equal(got[0], []string{y.ID}) {
		t.Fatalf("told over five runs: %v, Y once", got)
	}
	// Another object alive below P: told once, with both.
	w, err := db.CreatePage(ctx, bob, "W", y.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET parent = $2 WHERE id = $1", w.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	if got := keep(5); len(got) != 1 || len(got[0]) != 2 {
		t.Errorf("told after a second orphan: %v", got)
	}
	// Within one KeepTrash the same set goes untold, run after run.
	told2 := aliveTold{}
	var calls int
	for range 3 {
		if _, err := db.expireAllTrash(ctx, time.Now().Add(-TrashDays*24*time.Hour), nil, func(t string, alive *AliveInTrash) error {
			return told2.tell(t, alive, func(error) { calls++ })
		}); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Errorf("the same set told %d times", calls)
	}
	// Repaired, nothing is told; alive again, it is told again.
	if _, err := db.RepairOrphans(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.expireAllTrash(ctx, time.Now().Add(-TrashDays*24*time.Hour), nil, func(t string, alive *AliveInTrash) error {
		return told2.tell(t, alive, func(error) { calls++ })
	}); err != nil || calls != 1 {
		t.Fatalf("after the repair: %d told, %v", calls, err)
	}
	// The same set as before the repair comes back: it is told again.
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = ANY ($1::text[])", []string{y.ID, w.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.expireAllTrash(ctx, time.Now().Add(-TrashDays*24*time.Hour), nil, func(t string, alive *AliveInTrash) error {
		return told2.tell(t, alive, func(error) { calls++ })
	}); err != nil || calls != 2 {
		t.Errorf("alive again after the repair: %d told, %v", calls, err)
	}
}
