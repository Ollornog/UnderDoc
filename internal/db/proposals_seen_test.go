// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestTheDoorChecksWhatAProposalSaw (N8 of review round 8): Accept compared what a proposal remembers of its object with
// what is there before the door that makes it ran, outside its transaction. A person's change committed in between was
// set over blindly. The door checks again in its own transaction, the row of the object locked: a person holds the page,
// changes it and commits while the accept waits, and the accept is stale, the person's value stays and the proposal is
// back. For all five doors (title, tags, description, fields and terms) and the kind, whose check is the text since.
func TestTheDoorChecksWhatAProposalSaw(t *testing.T) {
	for _, c := range []struct {
		op      string
		propose func(db *DB, guide Object) error
		change  func(t *testing.T, held pgx.Tx, guide Object)
		now     string
		want    string
	}{
		{ProposeTitle, func(db *DB, g Object) error {
			_, err := db.Rename(asAgent(anna), g.ID, anna.ID, "By the agent")
			return err
		},
			heldExec("UPDATE objects SET title = 'By a person' WHERE id = $1"), "SELECT title", "By a person"},
		{ProposeTags, func(db *DB, g Object) error {
			_, err := db.SetTags(asAgent(anna), g.ID, anna.ID, []string{"agent"})
			return err
		},
			heldExec("UPDATE objects SET tags = ARRAY['person'] WHERE id = $1"), "SELECT array_to_string(tags, ',')", "person"},
		{ProposeDescription, func(db *DB, g Object) error {
			_, err := db.SetDescription(asAgent(anna), g.ID, anna.ID, "By the agent")
			return err
		}, heldExec("UPDATE objects SET description = 'By a person' WHERE id = $1"), "SELECT description", "By a person"},
		{ProposeFields, func(db *DB, g Object) error {
			_, err := db.SetPageFields(asAgent(anna), g.ID, anna.ID, Fields{Category: "agent"})
			return err
		}, heldExec(`UPDATE objects SET fields = '{"category": "person"}' WHERE id = $1`), "SELECT fields ->> 'category'", "person"},
		{ProposeTerms, func(db *DB, g Object) error {
			_, err := db.SetSearchTerms(asAgent(anna), g.ID, anna.ID, []string{"agent"})
			return err
		}, heldExec(`UPDATE objects SET fields = '{"search_terms": ["person"]}' WHERE id = $1`), "SELECT fields -> 'search_terms' ->> 0", "person"},
		{ProposeKind, func(db *DB, g Object) error {
			_, err := db.SetPageKind(asAgent(anna), g.ID, anna.ID, pagekind.Reference)
			return err
		}, func(t *testing.T, held pgx.Tx, g Object) {
			t.Helper()
			heldExec("SELECT 1 WHERE $1 <> ''")(t, held, g)
			if err := insertAt(inMain(), held, g.ID, "b77", "", "A step a person adds.", anna.ID, "test"); err != nil {
				t.Fatal(err)
			}
		}, "SELECT page_kind", pagekind.HowTo},
	} {
		t.Run(c.op, func(t *testing.T) {
			db, _ := setup(t)
			_, _, guide, _, _ := reviewedGuide(t, db)
			id := proposed(t, c.propose(db, guide))[0]
			// A person holds the page and changes it, uncommitted: Accept sees the value the agent saw.
			held := begin(t, db)
			if _, err := held.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", guide.ID); err != nil {
				t.Fatal(err)
			}
			c.change(t, held, guide)
			err := whileHeld(t, db, held, func() error {
				_, err := db.AcceptProposal(asPerson(anna), id, anna.ID, 0, nil)
				return err
			})
			if !errors.Is(err, ErrProposalStale) {
				t.Errorf("accepted over a change made while it waited: %v", err)
			}
			var now string
			if err := db.pool.QueryRow(inMain(), c.now+" FROM objects WHERE id = $1", guide.ID).Scan(&now); err != nil {
				t.Fatal(err)
			}
			if now != c.want {
				t.Errorf("the person's value is %q, want %q", now, c.want)
			}
			var left int
			if err := db.pool.QueryRow(inMain(), "SELECT count(*) FROM proposals WHERE id = $1", id).Scan(&left); err != nil || left != 1 {
				t.Errorf("the proposal is not back: %d %v", left, err)
			}
		})
	}
}

// heldExec runs sql with the ID of the page in the transaction held.
func heldExec(sql string) func(t *testing.T, held pgx.Tx, guide Object) {
	return func(t *testing.T, held pgx.Tx, guide Object) {
		t.Helper()
		if _, err := held.Exec(inMain(), sql, guide.ID); err != nil {
			t.Fatal(err)
		}
	}
}

// TestAPersonsOwnChangeIsNoProposal: the doors check only what a proposal of their own object and op carries; a person's
// change, and a proposal of another op on the same page, pass as before.
func TestAPersonsOwnChangeIsNoProposal(t *testing.T) {
	db, _ := setup(t)
	_, _, guide, _, _ := reviewedGuide(t, db)
	id := proposed(t, func() error { _, err := db.Rename(asAgent(anna), guide.ID, anna.ID, "By the agent"); return err }())[0]
	if _, err := db.SetDescription(asPerson(anna), guide.ID, anna.ID, "A person's own"); err != nil {
		t.Fatalf("a person's own change: %v", err)
	}
	if _, err := db.AcceptProposal(asPerson(anna), id, anna.ID, 0, nil); err != nil {
		t.Fatalf("the title after a change of the description: %v", err)
	}
	if o, err := db.Object(asPerson(anna), guide.ID, anna.ID); err != nil || o.Title != "By the agent" || o.Description != "A person's own" {
		t.Errorf("accepted: %q %q %v", o.Title, o.Description, err)
	}
}

// TestTheDoorOfAKindLocksBeforeItChecks: the door of a kind checks the text since the proposal after it locked the page,
// so a block a person writes while the door waits is seen. Accept waits elsewhere first in that case, so the door is
// called here directly, with the proposal in the context as Accept hands it on.
func TestTheDoorOfAKindLocksBeforeItChecks(t *testing.T) {
	db, _ := setup(t)
	_, _, guide, _, _ := reviewedGuide(t, db)
	var at time.Time
	if err := db.pool.QueryRow(inMain(), "SELECT now()").Scan(&at); err != nil {
		t.Fatal(err)
	}
	held := begin(t, db)
	if _, err := held.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", guide.ID); err != nil {
		t.Fatal(err)
	}
	if err := insertAt(inMain(), held, guide.ID, "b77", "", "A step a person adds.", anna.ID, "test"); err != nil {
		t.Fatal(err)
	}
	ctx := withSeen(asPerson(anna), proposalRow{op: ProposeKind, at: at}, guide)
	err := whileHeld(t, db, held, func() error {
		_, err := db.SetPageKind(ctx, guide.ID, anna.ID, pagekind.Reference)
		return err
	})
	if !errors.Is(err, ErrProposalStale) {
		t.Errorf("the kind went over a block written while the door waited: %v", err)
	}
}
