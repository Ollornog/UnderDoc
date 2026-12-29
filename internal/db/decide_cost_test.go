// SPDX-License-Identifier: MIT

package db

import (
	"slices"
	"testing"
	"time"
)

// Checking an action (mayDo, Decide) decided once per call, not once per object of the tenant (found by T-54): pulled up
// by the planner, the subquery of the title called object_decide for each row of objects, and a move took seconds in a
// tenant of a few thousand objects. Measured as a ratio to object_may of the same object, so a loaded machine does not
// decide it: with 3,000 objects it was about a thousand times slower, it is about as fast now.
func TestCheckingAnActionDoesNotGrowWithTheTenant(t *testing.T) {
	db, ctx := setup(t)
	space, err := db.createShared(ctx, anna, "Big")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, `INSERT INTO objects (id, kind, title, owner, parent, position, area)
		SELECT 'dc' || lpad(g::text, 8, '0'), 'page', 'P' || g, $1, $2, g, 'docs' FROM generate_series(1, 3000) g`, anna.ID, space.ID); err != nil {
		t.Fatal(err)
	}
	// As the owner: the role of the pool may not analyze, and PostgreSQL skips it with only a warning (T-80).
	if err := db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := db.CreatePage(ctx, anna, "Plan", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	median := func(f func() error) time.Duration {
		var took []time.Duration
		for range 7 {
			at := time.Now()
			if err := f(); err != nil {
				t.Fatal(err)
			}
			took = append(took, time.Since(at))
		}
		slices.Sort(took)
		return took[len(took)/2]
	}
	plain := median(func() error {
		return db.pool.QueryRow(asPerson(anna), "SELECT object_may($1, $2, 'delete')", page.ID, anna.ID).Scan(new(bool))
	})
	// Decide reads the same columns with the agent as a parameter; the planner keeps its subquery as it is (measured).
	for name, check := range map[string]func() error{
		"mayDo":  func() error { return db.mayDo(asPerson(anna), page, anna.ID, ActDelete) },
		"Decide": func() error { _, err := db.Decide(ctx, page.ID, anna.ID, ActDelete, false); return err },
	} {
		if took := median(check); took > 20*plain {
			t.Errorf("%s takes %v, object_may %v: it grows with the objects of the tenant", name, took, plain)
		}
	}
}
