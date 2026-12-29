// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"testing"
	"time"
)

// TestABrokenOffAcceptKeepsTheProposal (N11 of review round 8): Accept takes the proposal in a transaction of its own,
// makes the change through its door and puts the proposal back where the door fails. A request the client breaks off
// while the door waits on a lock fails the change; the proposal is put back all the same, so nothing is lost and
// accepting it again makes the change.
func TestABrokenOffAcceptKeepsTheProposal(t *testing.T) {
	db, _ := setup(t)
	_, _, guide, _, _ := reviewedGuide(t, db)
	_, err := db.Rename(asAgent(anna), guide.ID, anna.ID, "Renamed by the agent")
	id := proposed(t, err)[0]
	// Somebody holds the page while anna accepts.
	holder, err := db.pool.Begin(inMain())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(inMain()) }()
	if _, err := holder.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", guide.ID); err != nil {
		t.Fatal(err)
	}
	// The holder lets go a moment after the request was broken off, as any other transaction ends: putting the proposal
	// back waits for it (the key of its object), then goes through.
	released := make(chan error, 1)
	go func() {
		time.Sleep(1500 * time.Millisecond)
		released <- holder.Rollback(inMain())
	}()
	ctx, cancel := context.WithTimeout(asPerson(anna), 500*time.Millisecond)
	defer cancel()
	if _, err := db.AcceptProposal(ctx, id, anna.ID, 0, nil); err == nil {
		t.Fatal("the accept went through while the page was held")
	}
	if err := <-released; err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.pool.QueryRow(inMain(), "SELECT count(*) FROM proposals WHERE id = $1", id).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Fatalf("the accept broke off and the proposal is gone (%d left)", left)
	}
	if _, err := db.AcceptProposal(asPerson(anna), id, anna.ID, 0, nil); err != nil {
		t.Fatalf("accepting it again: %v", err)
	}
	if o, err := db.Object(asPerson(anna), guide.ID, anna.ID); err != nil || o.Title != "Renamed by the agent" {
		t.Errorf("accepted, the title is %q (%v)", o.Title, err)
	}
}
