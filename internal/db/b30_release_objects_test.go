// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// TestReviewAReleaseGrowsWithAMove: a release of a folder covered what lay below it when an entry was read, not when
// the release was decided (log_object_under walked the tree of now). A page moved below the folder after the decision
// showed its entries by name, though the one who released never saw it there (review of wave 1, B-30). Now the objects
// of a release are kept at its decision; one moved out stays in it, one moved in stays out.
func TestReviewAReleaseGrowsWithAMove(t *testing.T) {
	db, ctx := setup(t)
	auditor := Actor{ID: carl.ID, Auditor: true}
	team, _ := db.CreateCollection(ctx, anna, "Team", "")
	harmless, _ := db.CreateFolder(ctx, anna, "Harmless", team.ID)
	hr, _ := db.CreateFolder(ctx, anna, "HR", team.ID)
	page, _ := db.CreatePage(ctx, anna, "Complaints", hr.ID)
	inside, _ := db.CreatePage(ctx, anna, "Minutes", harmless.ID)
	if err := db.Log(ctx, bob.ID, LogGrant, page.ID, "on the complaints"); err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, bob.ID, LogGrant, inside.ID, "on the minutes"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	id, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "the folder Harmless", Since: now.Add(-time.Hour), Until: now.Add(time.Hour),
		Object: harmless.ID})
	if err != nil {
		t.Fatal(err)
	}
	// Asked, not decided: a page moved out and back before the decision lay below the folder at both (B-42).
	if _, err := db.Move(ctx, inside.ID, anna.ID, hr.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(ctx, inside.ID, anna.ID, harmless.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.DecideLogRelease(ctx, admin, id, true); err != nil {
		t.Fatal(err)
	}
	if e := entryOf(t, db, ctx, auditor, "on the complaints"); e.Pseudonym == "" {
		t.Fatalf("before the move the release shows the page of HR: %+v", e)
	}
	if e := entryOf(t, db, ctx, auditor, "on the minutes"); !byName(e, bob.ID) {
		t.Fatalf("the release shows what lay below the folder at its decision: %+v", e)
	}
	if _, err := db.Move(ctx, page.ID, anna.ID, harmless.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(ctx, inside.ID, anna.ID, hr.ID, ""); err != nil {
		t.Fatal(err)
	}
	if e := entryOf(t, db, ctx, auditor, "on the complaints"); e.Pseudonym == "" {
		t.Errorf("a page moved below the released folder after the decision shows by name: %+v", e)
	}
	if e := entryOf(t, db, ctx, auditor, "on the minutes"); !byName(e, bob.ID) {
		t.Errorf("a page moved out after the decision leaves the release: %+v", e)
	}
	// The pool adds to the objects of a release only through the decision: it changes and deletes none of them.
	var pgErr *pgconn.PgError
	for _, sql := range []string{"UPDATE log_release_objects SET object = '" + page.ID + "'", "DELETE FROM log_release_objects"} {
		if _, err := db.pool.Exec(ctx, sql); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("the pool: %s: %v", sql, err)
		}
	}
}
