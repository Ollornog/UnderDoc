// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// chainWith writes entries of every class, in main and in acme, a few of the audit dated back, and returns the
// database, the context of main and that of acme.
func chainWith(t *testing.T) (*DB, context.Context, context.Context) {
	t.Helper()
	db := open(t)
	ctx := inMain()
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	for _, c := range []context.Context{ctx, acme} {
		for i, action := range []string{LogGrant, LogChange, LogOwner, LogOpen, LogMember, LogAdmin} {
			if err := db.Log(c, bob.ID, action, "", fmt.Sprintf("entry %d", i)); err != nil {
				t.Fatal(err)
			}
		}
		// Dated back between the others, as an import of old entries might: the retention takes them from the middle.
		for _, age := range []int{400, 10, 500} {
			if _, err := db.pool.Exec(c, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', $1, $2, now() - make_interval(days => $3))",
				LogGrant, fmt.Sprintf("%d days", age), age); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.LogAgent(c, bob.ID, LogChange, "", "an agent's change is audit"); err != nil {
			t.Fatal(err)
		}
	}
	return db, ctx, acme
}

func checkChain(t *testing.T, db *DB, ctx context.Context) ChainCheck {
	t.Helper()
	return checkChainAt(t, db, ctx, time.Now())
}

func checkChainAt(t *testing.T, db *DB, ctx context.Context, now time.Time) ChainCheck {
	t.Helper()
	got, err := db.CheckLogChain(ctx, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// rewriteChain sets the times of the chain of the tenant of ctx with change (place, own time, time of the chain → new
// time) and
// makes every hash anew from the anchor, as whoever can write the tables can (asWriter): the chain stays whole for the
// walk. Tests age a part of the chain with it, and attack it.
func rewriteChain(t *testing.T, db *DB, ctx context.Context, change func(seq int64, at, chained time.Time) time.Time) {
	t.Helper()
	err := pgx.BeginFunc(ctx, asWriter(t, db).pool, func(tx pgx.Tx) error {
		var seq int64
		var prev, hash, content []byte
		var at, chained *time.Time
		if err := tx.QueryRow(ctx, "SELECT anchor_seq, anchor_prev, anchor_hash, anchor_at, anchor_chained, anchor_content FROM audit_chain").
			Scan(&seq, &prev, &hash, &at, &chained, &content); err != nil {
			return err
		}
		var last time.Time
		if seq > 0 {
			c := change(seq, *at, *chained)
			hash, last = chainLink(prev, seq, *at, c, content), c
			if _, err := tx.Exec(ctx, "UPDATE audit_chain SET anchor_chained = $1, anchor_hash = $2", c, hash); err != nil {
				return err
			}
		}
		type place struct {
			seq, id     int64
			at, chained time.Time
			content     []byte
		}
		rows, err := tx.Query(ctx, `SELECT chain_seq, id, at, chained_at, audit_content(tenant, id, actor, via, action, object, detail)
			FROM audit_log WHERE chain_seq IS NOT NULL UNION ALL SELECT seq, 0, at, chained, content FROM audit_chain_gone ORDER BY 1`)
		if err != nil {
			return err
		}
		places, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (place, error) {
			var p place
			return p, row.Scan(&p.seq, &p.id, &p.at, &p.chained, &p.content)
		})
		if err != nil {
			return err
		}
		for _, p := range places {
			c := change(p.seq, p.at, p.chained)
			hash = chainLink(hash, p.seq, p.at, c, p.content)
			last = c
			if p.id == 0 {
				_, err = tx.Exec(ctx, "UPDATE audit_chain_gone SET chained = $1 WHERE seq = $2", c, p.seq)
			} else {
				_, err = tx.Exec(ctx, "UPDATE audit_log SET chained_at = $1, chain_hash = $2 WHERE id = $3", c, hash, p.id)
			}
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE audit_chain SET last_hash = $1, last_chained = $2", hash, last)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// ageChain makes the places up to upTo older by days, as if they had joined the chain then: the chain stays whole.
func ageChain(t *testing.T, db *DB, ctx context.Context, upTo int64, days int) {
	t.Helper()
	rewriteChain(t, db, ctx, func(seq int64, _, chained time.Time) time.Time {
		if seq <= upTo {
			return chained.AddDate(0, 0, -days)
		}
		return chained
	})
}

// checkKept walks the chain as of now with a head kept outside.
func checkKept(t *testing.T, db *DB, ctx context.Context, now time.Time, kept ChainHead) ChainCheck {
	t.Helper()
	got, err := db.CheckLogChain(ctx, now, &kept)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The class audit is a chain (T-134): each entry of it, and only of it, takes the next place as it is written, and the
// walk finds it whole, per tenant; the retention, which takes old entries from the middle, leaves it whole.
func TestTheAuditIsAChainTheRetentionKeepsWhole(t *testing.T) {
	db, ctx, acme := chainWith(t)
	// grant, owner, member, admin, three dated back and the agent's change: 8 of 10 entries.
	for _, c := range []context.Context{ctx, acme} {
		got := checkChain(t, db, c)
		if len(got.Problems) != 0 || got.Entries != 8 || got.HeadSeq != 8 || len(got.HeadHash) != 64 {
			t.Errorf("a whole chain: %+v", got)
		}
	}
	var other int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE class <> 'audit' AND chain_seq IS NOT NULL").Scan(&other); err != nil || other != 0 {
		t.Errorf("entries of other classes in the chain: %d %v", other, err)
	}
	// The entries dated back joined the chain now: their age counts from then, so none goes (M12).
	if _, err := db.ExpireLog(ctx); err != nil {
		t.Fatal(err)
	}
	got := checkChain(t, db, ctx)
	if len(got.Problems) != 0 || got.Entries != 8 || got.Gone != 0 || got.HeadSeq != 8 {
		t.Errorf("the chain after the retention, nothing old: %+v", got)
	}
	// Places 1 to 7 joined 400 days ago: they go, and fold into the anchor; the entry of the expiry joins at the end.
	ageChain(t, db, ctx, 7, 400)
	if _, err := db.ExpireLog(ctx); err != nil {
		t.Fatal(err)
	}
	got = checkChain(t, db, ctx)
	var first int64
	if err := db.pool.QueryRow(ctx, "SELECT anchor_seq FROM audit_chain").Scan(&first); err != nil {
		t.Fatal(err)
	}
	if len(got.Problems) != 0 || got.Entries != 2 || got.Gone != 0 || got.HeadSeq != 9 || first != 7 {
		t.Errorf("the chain after the retention: %+v, anchor %d", got, first)
	}
	// A year and a half on, everything before goes: the places left fold into the anchor. The time is the clock of the
	// database, so the chain is aged, not the moment of the expiry moved (T-157).
	ageLog(t, db, ctx, 548)
	if _, err := db.ExpireLog(ctx); err != nil {
		t.Fatal(err)
	}
	got = checkChain(t, db, ctx)
	var anchor int64
	if err := db.pool.QueryRow(ctx, "SELECT anchor_seq FROM audit_chain").Scan(&anchor); err != nil {
		t.Fatal(err)
	}
	if len(got.Problems) != 0 || got.Gone != 0 || anchor == 0 || got.Entries != int(got.HeadSeq-anchor) {
		t.Errorf("the chain a year and a half on: %+v, anchor %d", got, anchor)
	}
	if acmes := checkChain(t, db, acme); len(acmes.Problems) != 0 || acmes.Entries != 8 {
		t.Errorf("acme's chain after main's retention: %+v", acmes)
	}
}

// The walk finds what was deleted or changed outside the retention (T-134): an entry from the middle, the newest one,
// a changed detail, a changed time, an entry moved to another place, and an entry of the class written past the chain.
func TestTheChainShowsWhatWasDeletedOrChanged(t *testing.T) {
	for _, c := range []struct {
		name, sql, want string
	}{
		{"deleted from the middle", "DELETE FROM audit_log WHERE chain_seq = 3", "the entry at place 3 was deleted outside the retention"},
		{"two deleted", "DELETE FROM audit_log WHERE chain_seq IN (3, 4)", "the entries at places 3 to 4 were deleted outside the retention"},
		{"the newest deleted", "DELETE FROM audit_log WHERE chain_seq = 8", "the entry at place 8 was deleted at the end of the chain"},
		{"a detail changed", "UPDATE audit_log SET detail = 'nothing' WHERE chain_seq = 2", "the entry at place 2 (id "},
		{"a time changed", "UPDATE audit_log SET at = at - interval '1 day' WHERE chain_seq = 5", "the entry at place 5 (id "},
		{"an actor changed", "UPDATE audit_log SET actor = 'u-anna' WHERE chain_seq = 1", "the entry at place 1 (id "},
		{"a time of the chain changed", "UPDATE audit_log SET chained_at = chained_at - interval '400 days' WHERE chain_seq = 3", "the entry at place 3 (id "},
		{"a time of the chain taken", "UPDATE audit_log SET chained_at = NULL WHERE chain_seq = 4", "the entry at place 4 has no time of the chain"},
		{"the newest changed", "UPDATE audit_log SET detail = 'nothing' WHERE chain_seq = 8", "the entry at place 8 (id "},
		{"the newest rewritten with its hash", "UPDATE audit_log l SET detail = 'nothing', chain_hash = audit_link((SELECT chain_hash FROM audit_log WHERE chain_seq = 7), l.chain_seq, l.at, l.chained_at, audit_content(l.tenant, l.id, l.actor, l.via, l.action, l.object, 'nothing')) WHERE chain_seq = 8",
			"the entry at place 8 is not the head the chain wrote"},
		{"a place moved", "UPDATE audit_log SET chain_seq = 20 WHERE chain_seq = 4", "the entry at place 4 was deleted outside the retention"},
		{"a place left behind made up", "INSERT INTO audit_chain_gone (seq, at, chained, content) SELECT chain_seq, at - interval '400 days', chained_at - interval '400 days', '\\x00' FROM audit_log WHERE chain_seq = 6; DELETE FROM audit_log WHERE chain_seq = 6",
			"the entry at place 7 (id "},
		// As the retention would leave it, copied right: the time tells it, younger than any retention.
		{"a place left behind copied", "INSERT INTO audit_chain_gone (seq, at, chained, content) SELECT chain_seq, at, chained_at, audit_content(tenant, id, actor, via, action, object, detail) FROM audit_log WHERE chain_seq = 6; DELETE FROM audit_log WHERE chain_seq = 6",
			"the entry at place 6 was deleted outside the retention, younger than any retention"},
		{"the start moved on", "UPDATE audit_chain c SET anchor_seq = 2, anchor_hash = l.chain_hash, anchor_prev = (SELECT chain_hash FROM audit_log WHERE chain_seq = 1), anchor_at = l.at, anchor_chained = l.chained_at, anchor_content = audit_content(l.tenant, l.id, l.actor, l.via, l.action, l.object, l.detail) FROM audit_log l WHERE l.chain_seq = 2; DELETE FROM audit_log WHERE chain_seq <= 2",
			"the entries up to place 2 were deleted outside the retention"},
		{"the start moved on, made up", "UPDATE audit_chain c SET anchor_seq = 2, anchor_hash = l.chain_hash, anchor_prev = '\\x00', anchor_at = l.at - interval '400 days', anchor_chained = l.chained_at - interval '400 days', anchor_content = '\\x00' FROM audit_log l WHERE l.chain_seq = 2; DELETE FROM audit_log WHERE chain_seq <= 2",
			"the start of the chain at place 2 was changed"},
		{"the start changed", "UPDATE audit_chain SET anchor_seq = 0, anchor_hash = '\\x00'",
			"the start of the chain was changed"},
		{"an entry past the chain", "ALTER TABLE audit_log DISABLE TRIGGER audit_chain_link; INSERT INTO audit_log (actor, action, detail) VALUES ('', 'grant', 'past'); ALTER TABLE audit_log ENABLE TRIGGER audit_chain_link",
			"1 entries of the class audit are not in the chain"},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, ctx, acme := chainWith(t)
			// The change comes from a role that may write the tables, as main (the pool may not, T-157); switching the
			// trigger off needs the owner.
			owner, err := pgx.ConnectConfig(ctx, db.owner)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = owner.Close(context.Background()) }()
			for _, sql := range strings.Split(c.sql, "; ") {
				run := asWriter(t, db).pool.Exec
				if strings.HasPrefix(sql, "ALTER ") {
					run = owner.Exec
				}
				if _, err := run(ctx, sql); err != nil {
					t.Fatalf("%s: %v", sql, err)
				}
			}
			got := checkChain(t, db, ctx)
			if !strings.Contains(strings.Join(got.Problems, " | "), c.want) {
				t.Errorf("%s: the walk found %q, want %q", c.name, got.Problems, c.want)
			}
			if acmes := checkChain(t, db, acme); len(acmes.Problems) != 0 {
				t.Errorf("acme's chain broke with main's: %q", acmes.Problems)
			}
		})
	}
}

// Entries written at once each take a place of their own, in one chain without a gap (T-134): the row of the chain is
// locked per tenant until each transaction ends, also when one rolls back.
func TestEntriesWrittenAtOnceMakeOneChain(t *testing.T) {
	db, ctx, _ := chainWith(t)
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%5 == 0 {
				// A transaction that writes an entry and rolls back takes no place.
				tx, err := db.pool.Begin(ctx)
				if err != nil {
					errs <- err
					return
				}
				if err := writeLog(ctx, tx, bob.ID, "", LogGrant, "", "rolled back"); err != nil {
					errs <- err
				}
				_ = tx.Rollback(ctx)
				return
			}
			errs <- db.Log(ctx, bob.ID, LogGrant, "", fmt.Sprintf("at once %d", i))
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := checkChain(t, db, ctx); len(got.Problems) != 0 || got.Entries != 8+32 || got.HeadSeq != 8+32 {
		t.Errorf("entries written at once: %+v", got)
	}
}

// Migration 120 puts the entries of the class audit written before it into the chain of their tenant, in the order
// they were written, and none of another class (T-134).
func TestTheAuditBeforeTheChainJoinsIt(t *testing.T) {
	ctx := context.Background()
	url := pgtest.URL(t)
	conn, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, conn, 119); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ('acme', 'Acme');
		SELECT set_config('underdoc.tenant', 'main', false);
		INSERT INTO audit_log (actor, action, detail) VALUES ('u-bob', 'grant', 'one'), ('u-bob', 'change', 'versions'), ('u-bob', 'owner', 'two');
		SELECT set_config('underdoc.tenant', 'acme', false);
		INSERT INTO audit_log (actor, action, detail) VALUES ('u-bob', 'open', 'access'), ('u-bob', 'member', 'three')`); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(ctx)
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for c, want := range map[context.Context]int{inMain(): 2, tenant.With(ctx, "acme"): 1} {
		if got := checkChain(t, db, c); len(got.Problems) != 0 || got.Entries != want || got.HeadSeq != int64(want) {
			t.Errorf("the chain of what was there: %+v, want %d", got, want)
		}
		// The next entry follows on.
		if err := db.Log(c, bob.ID, LogGrant, "", "after"); err != nil {
			t.Fatal(err)
		}
		if got := checkChain(t, db, c); len(got.Problems) != 0 || got.HeadSeq != int64(want+1) {
			t.Errorf("the chain after the next entry: %+v", got)
		}
	}
}

// A transaction that writes an entry and then waits for a row another holds, while that other writes an entry too,
// does not deadlock on the chain (T-134): an entry joins the chain at commit, so the chain is the last lock taken.
// Neither does an entry through the pool while a transaction that wrote one is still open.
func TestTheChainTakesNoLockBeforeTheCommit(t *testing.T) {
	db, main, _ := chainWith(t)
	ctx, cancel := context.WithTimeout(main, 20*time.Second)
	defer cancel()
	team, err := db.CreateCollection(ctx, bob, "Team", "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Rollback(context.Background()) }()
	b, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Rollback(context.Background()) }()
	if _, err := b.Exec(ctx, "UPDATE objects SET title = 'B' WHERE id = $1", team.ID); err != nil {
		t.Fatal(err)
	}
	if err := writeLog(ctx, a, bob.ID, "", LogGrant, team.ID, "a first"); err != nil {
		t.Fatal(err)
	}
	// Through the pool while a holds an entry not yet committed.
	if err := db.Log(ctx, bob.ID, LogGrant, "", "through the pool"); err != nil {
		t.Fatalf("an entry through the pool waits for a transaction that wrote one: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		// b waits until a stands at its row, then writes its entry and commits.
		time.Sleep(200 * time.Millisecond)
		if err := writeLog(ctx, b, carl.ID, "", LogGrant, team.ID, "b second"); err != nil {
			done <- err
			return
		}
		done <- b.Commit(ctx)
	}()
	if _, err := a.Exec(ctx, "UPDATE objects SET title = 'A' WHERE id = $1", team.ID); err != nil {
		t.Fatalf("a, waiting for the row of b: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("b: %v", err)
	}
	if err := a.Commit(ctx); err != nil {
		t.Fatalf("a: %v", err)
	}
	if got := checkChain(t, db, main); len(got.Problems) != 0 || got.HeadSeq != 8+3 {
		t.Errorf("the chain after both: %+v", got)
	}
}

// The walk sees one moment while entries are written and the retention runs twice at once (T-134): it never finds a
// break that is none, and the chain is whole at the end.
func TestTheChainIsWalkedWhileItGrows(t *testing.T) {
	db, ctx, _ := chainWith(t)
	// What is there is two years old, so the retention has something to take while the new entries join.
	ageLog(t, db, ctx, 730)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	errs := make(chan error, 100)
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 25 {
				if err := db.Log(ctx, bob.ID, LogGrant, "", fmt.Sprintf("writer %d, %d", w, i)); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				if _, err := db.ExpireLog(ctx); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	checked := make(chan []string, 1)
	go func() {
		var found []string
		for {
			select {
			case <-stop:
				checked <- found
				return
			default:
			}
			got, err := db.CheckLogChain(ctx, time.Now(), nil)
			if err != nil {
				found = append(found, err.Error())
			}
			found = append(found, got.Problems...)
		}
	}()
	wg.Wait()
	close(stop)
	if found := <-checked; len(found) != 0 {
		t.Errorf("the walk found breaks that are none: %q", found)
	}
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := checkChain(t, db, ctx); len(got.Problems) != 0 || got.Entries < 100 || got.Gone != 0 {
		t.Errorf("the chain at the end, the hundred new entries and what the expiry logged: %+v", got)
	}
}
