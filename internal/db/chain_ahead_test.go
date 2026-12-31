// SPDX-License-Identifier: MIT

package db

import (
	"strings"
	"testing"
	"time"
)

// TestATimeOfTheChainAheadIsNamed (N14 of review round 10): the time of the chain never goes back (migration 126), so
// once the clock of the database stood ahead, say a year, while an entry joined, every later entry takes that time, and
// the retention of the class audit, which counts from it, holds them that year too long. The walk names a time of the
// chain ahead of the clock, once, and that the retention holds it too long; the chain itself stays as it is (ADR-41).
func TestATimeOfTheChainAheadIsNamed(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if err := db.Log(ctx, bob.ID, LogGrant, "", "before"); err != nil {
		t.Fatal(err)
	}
	// Set ahead at the head alone, as whoever can write the tables can (the pool no longer, T-157), or a clock of the
	// database that stood ahead, before any entry took it: the walk names it already.
	ahead := time.Now().AddDate(1, 0, 0)
	if _, err := asWriter(t, db).pool.Exec(ctx, "UPDATE audit_chain SET last_chained = $1", ahead); err != nil {
		t.Fatal(err)
	}
	if got := checkChain(t, db, ctx); len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "at the head of the chain, place 1,") {
		t.Errorf("the walk names no time of the chain a year ahead at the head: %+v", got.Problems)
	}
	if err := db.Log(ctx, bob.ID, LogGrant, "", "written now"); err != nil {
		t.Fatal(err)
	}
	got := checkChain(t, db, ctx)
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "at place 2 is") || !strings.Contains(got.Problems[0], "the retention of the class holds it") {
		t.Errorf("the walk names the time of the chain ahead once, at its first place, with what it does: %+v", got.Problems)
	}
	// So does a clock that stood ahead while an entry joined, the place made anew with its hash (review round 10).
	rewriteChain(t, db, ctx, func(seq int64, _, chained time.Time) time.Time {
		if seq == 1 {
			return ahead
		}
		return chained
	})
	if got := checkChain(t, db, ctx); len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "at place 1 is") {
		t.Errorf("the walk names no place a year ahead: %+v", got.Problems)
	}
	// The known limit (ADR-41): the entry written now took the time ahead, and the retention keeps it until then. The
	// walk is what tells the operator.
	var chained time.Time
	if err := db.pool.QueryRow(ctx, "SELECT chained_at FROM audit_log WHERE detail = 'written now'").Scan(&chained); err != nil {
		t.Fatal(err)
	}
	if chained.Before(ahead.Truncate(time.Microsecond)) {
		t.Errorf("the time of the chain went back: %v before %v", chained, ahead)
	}
}

// TestATimeOfTheChainALittleAheadIsNoBreak: the walk compares the clock of the database at the commit with now of the
// application, maybe on another host; a time of the chain within chainAhead of now is no break.
func TestATimeOfTheChainALittleAheadIsNoBreak(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if err := db.Log(ctx, bob.ID, LogGrant, "", "a little ahead"); err != nil {
		t.Fatal(err)
	}
	near := time.Now().Add(chainAhead / 2)
	rewriteChain(t, db, ctx, func(int64, time.Time, time.Time) time.Time { return near })
	if got := checkChain(t, db, ctx); len(got.Problems) != 0 {
		t.Errorf("a time of the chain %v ahead is a break: %+v", chainAhead/2, got.Problems)
	}
}

// TestADatabaseClockStillAheadIsNamed: while the clock of the database stands ahead, it stamps every entry ahead and would
// hide itself as the measure; the walk measures by now of whoever walks alone. A walk an hour behind the database's
// clock is what a database clock an hour ahead looks like, and it is named.
func TestADatabaseClockStillAheadIsNamed(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if err := db.Log(ctx, bob.ID, LogGrant, "", "stamped by the clock of the database"); err != nil {
		t.Fatal(err)
	}
	if got := checkChainAt(t, db, ctx, time.Now().Add(-time.Hour)); len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "ahead of the clock") {
		t.Errorf("a database clock an hour ahead of the walk is not named: %+v", got.Problems)
	}
}
