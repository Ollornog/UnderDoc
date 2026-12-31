// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// TestThePoolWritesNoPlaceOfTheChain: the role of the pool writes an entry of the log with its content and its own
// time, never with a place in the chain, a hash or a time of the chain, which the trigger sets (T-199): such an entry
// is refused with a missing right, in both setups, and the next real entry takes the next place. A right on one of those
// columns given by hand goes at the next start.
func TestThePoolWritesNoPlaceOfTheChain(t *testing.T) {
	inBothSetups(t, func(t *testing.T, urls URLs, owner string) {
		db, conn, acme := openTwo(t, urls)
		ctx := context.Background()
		for _, sql := range []string{
			"INSERT INTO audit_log (actor, action, detail, chain_seq) VALUES ('', 'grant', 'ahead', 4)",
			"INSERT INTO audit_log (actor, action, detail, chain_hash) VALUES ('', 'grant', 'hashed', '\\x00')",
			"INSERT INTO audit_log (actor, action, detail, chained_at) VALUES ('', 'grant', 'stamped', now() - interval '400 days')",
		} {
			refused(t, ctx, conn, sql)
		}
		// Its own time, as an import writes it, and the content stay the pool's.
		if _, err := conn.Exec(ctx, "INSERT INTO audit_log (actor, action, object, detail, via, at) VALUES ('', 'grant', '', 'imported', '', now() - interval '400 days')"); err != nil {
			t.Errorf("an entry with its own time: %v", err)
		}
		if err := db.Log(inMain(), bob.ID, LogGrant, "", "after"); err != nil {
			t.Fatalf("the next real entry: %v", err)
		}
		for c, want := range map[context.Context]int64{inMain(): 5, acme: 3} {
			if got := checkChain(t, db, c); len(got.Problems) != 0 || got.HeadSeq != want || got.Entries != int(want) {
				t.Errorf("the chain: %+v, want the head at %d", got, want)
			}
		}
		// A right on a column of the chain given by hand goes at the next start.
		execAll(t, superConn(t, urls), "GRANT INSERT (chain_seq), UPDATE (chain_hash) ON audit_log TO "+pgtest.App)
		again, err := Open(inMain(), urls)
		if err != nil {
			t.Fatal(err)
		}
		again.Close()
		var seq, hash, detail bool
		if err := superConn(t, urls).QueryRow(ctx, `SELECT has_column_privilege($1, 'audit_log', 'chain_seq', 'INSERT'),
			has_column_privilege($1, 'audit_log', 'chain_hash', 'UPDATE'), has_column_privilege($1, 'audit_log', 'detail', 'INSERT')`,
			pgtest.App).Scan(&seq, &hash, &detail); err != nil || seq || hash || !detail {
			t.Errorf("after a second start: the place %v, the hash %v, the detail %v, %v", seq, hash, detail, err)
		}
	})
}
