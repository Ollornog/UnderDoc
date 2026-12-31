// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// placeHash is the stored hash of the live entry at a place of the chain of the tenant of ctx.
func placeHash(t *testing.T, db *DB, ctx context.Context, seq int64) ChainHead {
	t.Helper()
	h := ChainHead{Seq: seq}
	if err := db.pool.QueryRow(ctx, "SELECT chain_hash FROM audit_log WHERE chain_seq = $1", seq).Scan(&h.Hash); err != nil {
		t.Fatalf("the hash of place %d: %v", seq, err)
	}
	return h
}

// problems are the problems of a walk in one line.
func problems(c ChainCheck) string { return strings.Join(c.Problems, " | ") }

// Whoever can write the database can delete every entry of the class audit, those younger than any retention too, and
// fold them into the anchor with a place dated back after them (M12): an entry dated back written after them, or a
// fresh one whose time is set back and whose hash is matched in the head. The anchor keeps the time of the chain of
// its place, which the writer does not set, so the walk alone finds both. Only a chain made anew with its times set
// back passes the walk alone; a head kept outside before shows all three: its place was folded, or the anchor at its
// place has another hash.
func TestAHeadKeptOutsideShowsAFoldThatHidesYoungDeletions(t *testing.T) {
	for _, c := range []struct {
		name string
		// attack runs with the rights to write the tables (asWriter; the pool has them no longer, T-157), after five
		// young entries.
		attack func(t *testing.T, db *DB, ctx context.Context)
		// alone is what the walk without a head finds, empty for nothing; kept what it finds with the head kept.
		alone, kept string
	}{
		{"an entry dated back after them", func(t *testing.T, db *DB, ctx context.Context) {
			if _, err := db.pool.Exec(ctx, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', $1, 'cover', now() - interval '400 days')", LogGrant); err != nil {
				t.Fatal(err)
			}
			if _, err := db.deleteAudit(ctx, "true"); err != nil {
				t.Fatal(err)
			}
		}, "the entries up to place 6 were deleted outside the retention", "the head kept outside, place 5, was folded into the start of the chain at place 6"},
		{"a fresh entry set back, the head matched", func(t *testing.T, db *DB, ctx context.Context) {
			if err := db.Log(ctx, bob.ID, LogGrant, "", "cover"); err != nil {
				t.Fatal(err)
			}
			for _, sql := range []string{"UPDATE audit_log SET at = now() - interval '400 days' WHERE chain_seq = 6"} {
				if _, err := db.pool.Exec(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.deleteAudit(ctx, "true"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.pool.Exec(ctx, "UPDATE audit_chain SET last_hash = anchor_hash"); err != nil {
				t.Fatal(err)
			}
		}, "the entries up to place 6 were deleted outside the retention", "the head kept outside, place 5, was folded into the start of the chain at place 6"},
		{"the chain made anew with its times set back", func(t *testing.T, db *DB, ctx context.Context) {
			ageChain(t, db, ctx, 5, 400)
			if _, err := db.deleteAudit(ctx, "true"); err != nil {
				t.Fatal(err)
			}
		}, "", "the start of the chain at place 5 is not the head kept outside"},
	} {
		t.Run(c.name, func(t *testing.T) {
			db := open(t)
			ctx := inMain()
			for i := range 5 {
				if err := db.Log(ctx, bob.ID, LogGrant, "", fmt.Sprintf("young %d", i)); err != nil {
					t.Fatal(err)
				}
			}
			before := checkChain(t, db, ctx)
			if len(before.Problems) != 0 || before.Entries != 5 {
				t.Fatalf("before: %+v", before)
			}
			kept := before.Head()
			if got := checkKept(t, db, ctx, time.Now(), kept); len(got.Problems) != 0 {
				t.Fatalf("the head just kept: %q", got.Problems)
			}
			c.attack(t, asWriter(t, db), ctx)
			alone := checkChain(t, db, ctx)
			if (c.alone == "") != (len(alone.Problems) == 0) || !strings.Contains(problems(alone), c.alone) {
				t.Errorf("the walk without a head kept outside found %q, want %q", alone.Problems, c.alone)
			}
			got := checkKept(t, db, ctx, time.Now(), kept)
			if !strings.Contains(problems(got), c.kept) {
				t.Errorf("five entries younger than any retention deleted and folded: the walk with the head found %q, want %q", got.Problems, c.kept)
			}
		})
	}
	// The head kept after the fresh entry: the anchor stands at its place with another hash.
	t.Run("the head kept after the fresh entry", func(t *testing.T) {
		db := open(t)
		ctx := inMain()
		for i := range 6 {
			if err := db.Log(ctx, bob.ID, LogGrant, "", fmt.Sprintf("young %d", i)); err != nil {
				t.Fatal(err)
			}
		}
		kept := checkChain(t, db, ctx).Head()
		w := asWriter(t, db)
		for _, sql := range []string{"UPDATE audit_log SET at = now() - interval '400 days' WHERE chain_seq = 6"} {
			if _, err := w.pool.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := w.deleteAudit(ctx, "true"); err != nil {
			t.Fatal(err)
		}
		if _, err := w.pool.Exec(ctx, "UPDATE audit_chain SET last_hash = anchor_hash"); err != nil {
			t.Fatal(err)
		}
		if alone := checkChain(t, db, ctx); !strings.Contains(problems(alone), "the entries up to place 6 were deleted outside the retention") {
			t.Errorf("the walk alone: %q", alone.Problems)
		}
		got := checkKept(t, db, ctx, time.Now(), kept)
		if want := "the start of the chain at place 6 is not the head kept outside"; !strings.Contains(problems(got), want) {
			t.Errorf("the walk with the head found %q, want %q", got.Problems, want)
		}
	})
}

// An entry dated back that was there before the head was kept, anywhere up to it, no longer lets whoever can write the
// database delete and fold every entry up to it unseen (M12, the limit the head alone left): the entry joined the
// chain when it was written, so the anchor folded onto it is young. Setting its time of the chain back breaks the time
// of the chain going forward while the entries before it are there, and changes the hash of every place after it, the
// head kept among them.
func TestAnEntryDatedBackBeforeTheHeadKeptHidesNothing(t *testing.T) {
	plant := func(t *testing.T) (*DB, context.Context, ChainHead) {
		db := open(t)
		ctx := inMain()
		for i := range 3 {
			if err := db.Log(ctx, bob.ID, LogGrant, "", fmt.Sprintf("young %d", i)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.pool.Exec(ctx, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', $1, 'planted', now() - interval '400 days')", LogGrant); err != nil {
			t.Fatal(err)
		}
		if err := db.Log(ctx, bob.ID, LogGrant, "", "young after"); err != nil {
			t.Fatal(err)
		}
		before := checkChain(t, db, ctx)
		if len(before.Problems) != 0 || before.HeadSeq != 5 {
			t.Fatalf("the check before the head is kept: %+v", before)
		}
		return db, ctx, before.Head()
	}
	t.Run("folded onto it", func(t *testing.T) {
		db, ctx, kept := plant(t)
		if _, err := asWriter(t, db).deleteAudit(ctx, "chain_seq <= 4"); err != nil {
			t.Fatal(err)
		}
		want := "the entries up to place 4 were deleted outside the retention"
		if got := checkChain(t, db, ctx); !strings.Contains(problems(got), want) {
			t.Errorf("the walk alone: %q, want %q", got.Problems, want)
		}
		if got := checkKept(t, db, ctx, time.Now(), kept); !strings.Contains(problems(got), want) {
			t.Errorf("the walk with the head kept: %q, want %q", got.Problems, want)
		}
	})
	t.Run("its time of the chain set back", func(t *testing.T) {
		db, ctx, kept := plant(t)
		rewriteChain(t, db, ctx, func(seq int64, _, chained time.Time) time.Time {
			if seq == 4 {
				return chained.AddDate(0, 0, -400)
			}
			return chained
		})
		if got := checkChain(t, db, ctx); !strings.Contains(problems(got), "the time of the chain goes back at place 4") {
			t.Errorf("the walk alone, the entries before still there: %q", got.Problems)
		}
		if _, err := asWriter(t, db).deleteAudit(ctx, "chain_seq <= 4"); err != nil {
			t.Fatal(err)
		}
		if got := checkKept(t, db, ctx, time.Now(), kept); !strings.Contains(problems(got), "the entry at place 5 is not the head kept outside") {
			t.Errorf("the walk with the head kept: %q", got.Problems)
		}
	})
}

// A head kept outside holds when its place is still there with its hash: alive, left by the retention, or the anchor
// itself (M12). Each other state is a break: past the head, folded, another hash at the anchor, alive or left behind,
// after a gap, or gone without a trace.
func TestAHeadKeptOutside(t *testing.T) {
	// chainWith: places 1-4 grant, owner, member, admin; 5-7 dated back 400, 10 and 500 days; 8 the agent's change.
	type setup struct {
		db   *DB
		ctx  context.Context
		hash map[int64]ChainHead
	}
	prepare := func(t *testing.T, expire bool) setup {
		db, ctx, _ := chainWith(t)
		s := setup{db: db, ctx: ctx, hash: map[int64]ChainHead{}}
		if expire {
			ageChain(t, db, ctx, 7, 400)
		}
		for seq := int64(1); seq <= 8; seq++ {
			s.hash[seq] = placeHash(t, db, ctx, seq)
		}
		if expire {
			// 5 and 7, joined 400 days ago, go and leave their places.
			if _, err := asWriter(t, db).deleteAudit(ctx, "chain_seq IN (5, 7)"); err != nil {
				t.Fatal(err)
			}
		}
		return s
	}
	wrong := func(h ChainHead) ChainHead {
		out := ChainHead{Seq: h.Seq, Hash: append([]byte(nil), h.Hash...)}
		out.Hash[0] ^= 1
		return out
	}
	t.Run("holds", func(t *testing.T) {
		s := prepare(t, true)
		for _, seq := range []int64{1, 4, 5, 7, 8} {
			if got := checkKept(t, s.db, s.ctx, time.Now(), s.hash[seq]); len(got.Problems) != 0 {
				t.Errorf("the head kept at place %d: %q", seq, got.Problems)
			}
		}
		head := checkChain(t, s.db, s.ctx).Head()
		if got := checkKept(t, s.db, s.ctx, time.Now(), head); len(got.Problems) != 0 || head.Seq != 8 {
			t.Errorf("the head of the chain itself, %s: %q", head, got.Problems)
		}
		if got := checkKept(t, s.db, s.ctx, time.Now(), ChainHead{}); len(got.Problems) != 0 {
			t.Errorf("the empty head, before the first entry: %q", got.Problems)
		}
		// A year and a half on everything before folds into the anchor: the anchor itself is a head that holds.
		ageLog(t, s.db, s.ctx, 548)
		later := time.Now()
		if _, err := s.db.ExpireLog(s.ctx); err != nil {
			t.Fatal(err)
		}
		anchor := ChainHead{}
		if err := s.db.pool.QueryRow(s.ctx, "SELECT anchor_seq, anchor_hash FROM audit_chain").Scan(&anchor.Seq, &anchor.Hash); err != nil || anchor.Seq == 0 {
			t.Fatalf("the anchor: %v %v", anchor, err)
		}
		if got := checkKept(t, s.db, s.ctx, later, anchor); len(got.Problems) != 0 {
			t.Errorf("the anchor as the head kept, %s: %q", anchor, got.Problems)
		}
	})
	for _, c := range []struct {
		name   string
		expire bool
		kept   func(s setup) ChainHead
		sql    string
		want   string
	}{
		{"past the head", false, func(s setup) ChainHead { return ChainHead{Seq: 9, Hash: s.hash[8].Hash} }, "",
			"the head kept outside, place 9, is past the head of the chain at place 8"},
		{"the chain written anew", false, func(s setup) ChainHead { return s.hash[8] },
			"DELETE FROM audit_log WHERE class = 'audit'; DELETE FROM audit_chain",
			"the head kept outside, place 8, is past the head of the chain at place 0"},
		{"folded", false, func(s setup) ChainHead { return s.hash[2] },
			"UPDATE audit_chain c SET anchor_seq = 3, anchor_hash = l.chain_hash, anchor_prev = (SELECT chain_hash FROM audit_log WHERE chain_seq = 2), anchor_at = l.at - interval '400 days', anchor_content = audit_content(l.tenant, l.id, l.actor, l.via, l.action, l.object, l.detail) FROM audit_log l WHERE l.chain_seq = 3; DELETE FROM audit_log WHERE chain_seq <= 3",
			"the head kept outside, place 2, was folded into the start of the chain at place 3"},
		{"another hash at the anchor", false, func(s setup) ChainHead { return wrong(s.hash[3]) },
			"UPDATE audit_chain c SET anchor_seq = 3, anchor_hash = l.chain_hash, anchor_prev = (SELECT chain_hash FROM audit_log WHERE chain_seq = 2), anchor_at = l.at - interval '400 days', anchor_content = audit_content(l.tenant, l.id, l.actor, l.via, l.action, l.object, l.detail) FROM audit_log l WHERE l.chain_seq = 3; DELETE FROM audit_log WHERE chain_seq <= 3",
			"the start of the chain at place 3 is not the head kept outside"},
		{"another hash alive", false, func(s setup) ChainHead { return wrong(s.hash[4]) }, "",
			"the entry at place 4 is not the head kept outside"},
		{"another hash left behind", true, func(s setup) ChainHead { return wrong(s.hash[5]) }, "",
			"the entry at place 5 is not the head kept outside"},
		{"left behind after a gap", true, func(s setup) ChainHead { return s.hash[5] }, "DELETE FROM audit_log WHERE chain_seq = 4",
			"the head kept outside, place 5, follows a gap and cannot be confirmed"},
		{"gone without a trace", false, func(s setup) ChainHead { return s.hash[3] }, "DELETE FROM audit_log WHERE chain_seq = 3",
			"the head kept outside, place 3, is gone without a trace"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := prepare(t, c.expire)
			kept := c.kept(s)
			if c.sql != "" {
				for _, sql := range strings.Split(c.sql, "; ") {
					if _, err := asWriter(t, s.db).pool.Exec(s.ctx, sql); err != nil {
						t.Fatalf("%s: %v", sql, err)
					}
				}
			}
			got := checkKept(t, s.db, s.ctx, time.Now(), kept)
			if !strings.Contains(problems(got), c.want) {
				t.Errorf("the walk with %s found %q, want %q", kept, got.Problems, c.want)
			}
		})
	}
}

// A head is read as the walk names it, and nothing else passes.
func TestParseChainHead(t *testing.T) {
	full := strings.Repeat("ab", 32)
	for _, s := range []string{"0:", "8:" + full, " 12:" + strings.ToUpper(full) + "\n"} {
		h, err := ParseChainHead(s)
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		if back, err := ParseChainHead(h.String()); err != nil || back.Seq != h.Seq || back.String() != h.String() {
			t.Errorf("%q written and read again: %v %v", s, back, err)
		}
	}
	for _, s := range []string{"", "8", "8:", ":" + full, "0:ab", "-1:", "-1:" + full, "x:" + full, "8:" + full[:62], "8:" + full + "ab", "8:" + strings.Repeat("zz", 32), "8 " + full} {
		if _, err := ParseChainHead(s); !errors.Is(err, ErrChainHead) {
			t.Errorf("%q: %v", s, err)
		}
	}
}

// A dump of the database brought back holds the head kept before it; a head kept after it is past the head of the
// chain brought back, so the operator keeps the head anew after a restore (M12).
func TestARestoreHoldsTheHeadKeptBeforeIt(t *testing.T) {
	ctx := inMain()
	url := pgtest.URL(t)
	db, err := Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := range 4 {
		if err := db.Log(ctx, bob.ID, LogGrant, "", fmt.Sprintf("before %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Log(ctx, bob.ID, LogGrant, "", "after the old one"); err != nil {
		t.Fatal(err)
	}
	// Place 4 joined 400 days ago and left its place.
	ageChain(t, db, ctx, 4, 400)
	if _, err := asWriter(t, db).deleteAudit(ctx, "chain_seq = 4"); err != nil {
		t.Fatal(err)
	}
	before := checkChain(t, db, ctx)
	if len(before.Problems) != 0 || before.Gone != 1 {
		t.Fatalf("before the dump: %+v", before)
	}
	dump := filepath.Join(t.TempDir(), "dump")
	if out, err := exec.Command(pgtest.Tool(t, "pg_dump"), "--format=custom", "--file="+dump, url.Migrate).CombinedOutput(); err != nil {
		t.Fatalf("pg_dump: %v %s", err, out)
	}
	if err := db.Log(ctx, bob.ID, LogGrant, "", "after the dump"); err != nil {
		t.Fatal(err)
	}
	after := checkChain(t, db, ctx)
	back := pgtest.URL(t)
	if out, err := exec.Command(pgtest.Tool(t, "pg_restore"), "--exit-on-error", "--dbname="+back.Migrate, dump).CombinedOutput(); err != nil {
		t.Fatalf("pg_restore: %v %s", err, out)
	}
	restored, err := Open(context.Background(), back)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if got := checkKept(t, restored, ctx, time.Now(), before.Head()); len(got.Problems) != 0 || got.Entries != before.Entries || got.Gone != 1 {
		t.Errorf("the head kept before the dump, after the restore: %+v", got)
	}
	got := checkKept(t, restored, ctx, time.Now(), after.Head())
	if want := fmt.Sprintf("the head kept outside, place %d, is past the head of the chain at place %d", after.HeadSeq, before.HeadSeq); !strings.Contains(problems(got), want) {
		t.Errorf("the head kept after the dump, after the restore: %q, want %q", got.Problems, want)
	}
	// The chain brought back goes on.
	if err := restored.Log(ctx, bob.ID, LogGrant, "", "after the restore"); err != nil {
		t.Fatal(err)
	}
	if got := checkKept(t, restored, ctx, time.Now(), before.Head()); len(got.Problems) != 0 || got.HeadSeq != before.HeadSeq+1 {
		t.Errorf("the next entry after the restore: %+v", got)
	}
}

// K19: two retentions at once, forced into the one order that breaks without the lock on the row of the chain. X
// (375 days, places 1-3) is held at its DELETE by a row lock of the test on place 3; Y (385 days, places 1-2) deletes
// and folds meanwhile and is held at its commit by a deferred trigger on audit_chain that waits for an advisory lock of
// the test. Then X goes on: without the lock its fold reads the anchor before Y's commit and writes it after, from a
// stale anchor, and the chain shows a gap. With the lock X holds the row from its start, Y waits for it, and the chain
// is whole. Both are the retention of the pool, audit_expire (migration 140).
func TestTwoRetentionsAtOnceKeepTheChainWhole(t *testing.T) {
	db := open(t)
	ctx := inMain()
	for i, age := range []int{400, 390, 380, 1} {
		if _, err := db.pool.Exec(ctx, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', $1, $2, now() - make_interval(days => $3))",
			LogGrant, fmt.Sprintf("entry %d", i), age); err != nil {
			t.Fatal(err)
		}
	}
	rewriteChain(t, db, ctx, func(seq int64, _, chained time.Time) time.Time {
		if seq <= 3 {
			return chained.AddDate(0, 0, -410+10*int(seq))
		}
		return chained
	})
	expire := func(days int) error {
		var n int64
		return db.pool.QueryRow(ctx, "SELECT audit_expire($1, false)", days).Scan(&n)
	}
	owner, err := pgx.ConnectConfig(ctx, db.owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(context.Background()) }()
	holder, err := pgx.ConnectConfig(ctx, db.owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close(context.Background()) }()
	for _, sql := range []string{
		`CREATE FUNCTION k19_hold() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock_shared(4242019); RETURN NULL; END $$`,
		`CREATE CONSTRAINT TRIGGER k19_hold AFTER UPDATE ON audit_chain DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION k19_hold()`,
		`SELECT pg_advisory_lock(4242019)`,
	} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	held, err := holder.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"SELECT set_config('underdoc.tenant', 'main', true)", "SELECT 1 FROM audit_log WHERE chain_seq = 3 FOR UPDATE"} {
		if _, err := held.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	waiters := func(event string) int {
		var n int
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()
			AND wait_event_type = 'Lock' AND wait_event = $1`, event).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	until := func(what string, ok func() bool) {
		deadline := time.Now().Add(20 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s (advisory %d, transactionid %d, tuple %d)", what,
					waiters("advisory"), waiters("transactionid"), waiters("tuple"))
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		errs[0] = expire(375)
	}()
	until("X at the row of place 3", func() bool { return waiters("transactionid") == 1 })
	go func() {
		defer wg.Done()
		errs[1] = expire(385)
	}()
	// Without the lock Y runs through to its commit; with it, Y waits for X at the row of the chain.
	until("Y at its commit or behind X", func() bool { return waiters("advisory") == 1 || waiters("transactionid") == 2 })
	if err := held.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// One stands at its commit, the other waits for it at the row of the chain.
	until("one at its commit, one behind it", func() bool { return waiters("advisory") == 1 && waiters("transactionid")+waiters("tuple") == 1 })
	if _, err := owner.Exec(ctx, "SELECT pg_advisory_unlock(4242019)"); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("retention %d: %v", i+1, err)
		}
	}
	got := checkChain(t, db, ctx)
	var anchor int64
	if err := db.pool.QueryRow(ctx, "SELECT anchor_seq FROM audit_chain").Scan(&anchor); err != nil {
		t.Fatal(err)
	}
	if len(got.Problems) != 0 || anchor != 3 || got.Entries != 1 || got.HeadSeq != 4 {
		t.Errorf("after two retentions at once: anchor %d, %+v", anchor, got)
	}
}

// The whole chain under load (M12, as T-134): writers in two tenants, the retention of each three times at once, and
// walks all the while, each with the head the walk before named. Entries dated back come before the load only, so the
// retention takes them and folds the start while the heads kept are young: no walk finds a break that is none, and
// nothing hangs.
func TestTheChainUnderLoadHoldsTheHeadsKept(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	tenants := []context.Context{ctx, acme}
	for _, c := range tenants {
		for i := range 20 {
			if _, err := db.pool.Exec(c, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', $1, $2, now() - interval '400 days')",
				LogGrant, fmt.Sprintf("old %d", i)); err != nil {
				t.Fatal(err)
			}
			if i%4 == 3 {
				if err := db.Log(c, bob.ID, LogGrant, "", fmt.Sprintf("young among the old %d", i)); err != nil {
					t.Fatal(err)
				}
			}
		}
		// What was there joined the chain 400 days ago; the retention takes it during the load.
		ageChain(t, db, c, 25, 400)
	}
	base, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	now := time.Now()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []string
	fail := func(s string) { mu.Lock(); errs = append(errs, s); mu.Unlock() }
	for _, c := range tenants {
		for w := range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range 150 {
					if err := db.Log(tenantCtx(base, c), bob.ID, LogGrant, "", fmt.Sprintf("writer %d %d", w, i)); err != nil {
						fail(err.Error())
						return
					}
				}
			}()
		}
		for range 3 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 30 {
					if _, err := db.ExpireLog(tenantCtx(base, c)); err != nil {
						fail("expire: " + err.Error())
						return
					}
				}
			}()
		}
	}
	stop := make(chan struct{})
	walked := make(chan int, 1)
	kept := map[context.Context]*ChainHead{}
	go func() {
		walks := 0
		for {
			select {
			case <-stop:
				walked <- walks
				return
			default:
			}
			for _, c := range tenants {
				got, err := db.CheckLogChain(tenantCtx(base, c), now, kept[c])
				if err != nil {
					fail("walk: " + err.Error())
					continue
				}
				for _, p := range got.Problems {
					fail("walk: " + p)
				}
				head := got.Head()
				kept[c] = &head
				walks++
			}
		}
	}()
	wg.Wait()
	close(stop)
	walks := <-walked
	t.Logf("%d walks", walks)
	if base.Err() != nil {
		t.Fatal("the load did not finish in 3 minutes")
	}
	if len(errs) > 0 {
		t.Errorf("%d problems, first: %q", len(errs), errs[:min(5, len(errs))])
	}
	if walks < 4 {
		t.Errorf("only %d walks under the load", walks)
	}
	for _, c := range tenants {
		got := checkKept(t, db, c, now, *kept[c])
		var anchor int64
		if err := db.pool.QueryRow(c, "SELECT anchor_seq FROM audit_chain").Scan(&anchor); err != nil {
			t.Fatal(err)
		}
		// Every place after the anchor is alive or left behind; the old ones at the start folded.
		if len(got.Problems) != 0 || anchor == 0 || int64(got.Entries+got.Gone)+anchor != got.HeadSeq {
			t.Errorf("at the end: %+v, anchor %d", got, anchor)
		}
		t.Logf("end: entries %d, gone %d, anchor %d, head %d", got.Entries, got.Gone, anchor, got.HeadSeq)
	}
}

// tenantCtx is base with the tenant of c.
func tenantCtx(base, c context.Context) context.Context {
	id, _ := tenant.From(c)
	return tenant.With(base, id)
}

// The age of an entry of the class audit counts from when it joined the chain, not from its own time, which whoever
// writes it sets (M12): an entry dated back, as an import writes it, stays through the retention at once and goes when
// it has been in the chain longer than the retention; deleted earlier it is a deletion younger than any retention.
func TestAnEntryDatedBackAgesFromItsTimeOfTheChain(t *testing.T) {
	db := open(t)
	ctx := inMain()
	for _, sql := range []string{
		"INSERT INTO audit_log (actor, action, detail, at) VALUES ('', 'grant', 'imported', now() - interval '400 days')",
		"INSERT INTO audit_log (actor, action, detail) VALUES ('', 'grant', 'written now')",
	} {
		if _, err := db.pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := db.ExpireLog(ctx); err != nil || n != 0 {
		t.Errorf("the retention took %d entries at once, %v", n, err)
	}
	if got := checkChain(t, db, ctx); len(got.Problems) != 0 || got.Entries != 2 {
		t.Errorf("the chain after the retention: %+v", got)
	}
	ageLog(t, db, ctx, 366)
	if n, err := db.ExpireLog(ctx); err != nil || n != 2 {
		t.Errorf("a year on, the retention took %d entries, %v", n, err)
	}
	if got := checkChain(t, db, ctx); len(got.Problems) != 0 {
		t.Errorf("the chain a year on: %+v", got)
	}
	// Deleted as the retention deletes, while it joined the chain just now: younger than any retention.
	if _, err := db.pool.Exec(ctx, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', 'grant', 'imported', now() - interval '400 days')"); err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, bob.ID, LogGrant, "", "after"); err != nil {
		t.Fatal(err)
	}
	seq := checkChain(t, db, ctx).HeadSeq - 1
	if _, err := asWriter(t, db).deleteAudit(ctx, "chain_seq = $1", seq); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("the entry at place %d was deleted outside the retention, younger than any retention", seq)
	if got := checkChain(t, db, ctx); !strings.Contains(problems(got), want) {
		t.Errorf("an entry dated back deleted at once: %q, want %q", got.Problems, want)
	}
}

// The time of the chain never goes back, also when the clock of the database does (M12): the next place takes the time
// of the head if the clock is behind it. A step back within chainAhead is no break; a larger one the walk names
// (TestATimeOfTheChainAheadIsNamed).
func TestTheTimeOfTheChainNeverGoesBackWhenTheClockDoes(t *testing.T) {
	db := open(t)
	ctx := inMain()
	for i := range 3 {
		if err := db.Log(ctx, bob.ID, LogGrant, "", fmt.Sprintf("entry %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	// As if the clock had stood ahead when place 3 joined, by less than the walk names.
	ahead := time.Now().Add(chainAhead / 2)
	rewriteChain(t, db, ctx, func(seq int64, _, chained time.Time) time.Time {
		if seq == 3 {
			return ahead
		}
		return chained
	})
	if err := db.Log(ctx, bob.ID, LogGrant, "", "after the clock went back"); err != nil {
		t.Fatal(err)
	}
	var chained time.Time
	if err := db.pool.QueryRow(ctx, "SELECT chained_at FROM audit_log WHERE chain_seq = 4").Scan(&chained); err != nil {
		t.Fatal(err)
	}
	if got := checkChain(t, db, ctx); len(got.Problems) != 0 || chained.Before(ahead.Truncate(time.Microsecond)) {
		t.Errorf("the place after the clock went back: %s before %s, %q", chained, ahead, got.Problems)
	}
}

// Migration 126 gives the chain that is there its time of the chain and makes every hash anew (M12): the newest own
// time up to each place, so an entry dated back among them takes the time of the one before it, nothing goes back, the
// places the retention left and the anchor keep holding, and the retention of what was there stays as it was.
func TestTheChainBeforeItsTimeIsMadeAnew(t *testing.T) {
	ctx := context.Background()
	url := pgtest.URL(t)
	conn, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, conn, 125); err != nil {
		t.Fatal(err)
	}
	// Places 1 to 3 old, 5 dated back between young ones; the retention deletes 1 (it folds into the anchor) and 3 from
	// the middle, in the format of 120.
	if _, err := conn.Exec(ctx, `SELECT set_config('underdoc.tenant', 'main', false);
		INSERT INTO audit_log (actor, action, detail, at) VALUES ('', 'grant', 'one', now() - interval '500 days');
		INSERT INTO audit_log (actor, action, detail, at) VALUES ('', 'grant', 'two', now() - interval '450 days');
		INSERT INTO audit_log (actor, action, detail, at) VALUES ('', 'grant', 'three', now() - interval '440 days');
		INSERT INTO audit_log (actor, action, detail) VALUES ('', 'grant', 'four');
		INSERT INTO audit_log (actor, action, detail, at) VALUES ('', 'grant', 'dated back', now() - interval '400 days');
		INSERT INTO audit_log (actor, action, detail) VALUES ('', 'grant', 'six')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `
		WITH gone AS (DELETE FROM audit_log WHERE chain_seq IN (1, 3)
			RETURNING chain_seq, at, audit_content(tenant, id, actor, via, action, object, detail) AS content)
		INSERT INTO audit_chain_gone (seq, at, content) SELECT chain_seq, at, content FROM gone`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `WITH RECURSIVE run AS (
			SELECT anchor_seq AS seq, anchor_hash AS hash, anchor_prev AS prev, anchor_at AS stamp, anchor_content AS content FROM audit_chain
			UNION ALL SELECT g.seq, audit_link(run.hash, g.seq, g.at, g.content), run.hash, g.at, g.content
			FROM audit_chain_gone g JOIN run ON g.seq = run.seq + 1),
		tip AS (SELECT * FROM run ORDER BY seq DESC LIMIT 1),
		folded AS (DELETE FROM audit_chain_gone WHERE seq <= (SELECT seq FROM tip))
		UPDATE audit_chain SET anchor_seq = tip.seq, anchor_hash = tip.hash, anchor_prev = tip.prev, anchor_at = tip.stamp,
			anchor_content = tip.content FROM tip`); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(ctx)
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	main := inMain()
	var anchor int64
	if err := db.pool.QueryRow(main, "SELECT anchor_seq FROM audit_chain").Scan(&anchor); err != nil {
		t.Fatal(err)
	}
	if got := checkChain(t, db, main); len(got.Problems) != 0 || got.Entries != 4 || got.Gone != 1 || got.HeadSeq != 6 || anchor != 1 {
		t.Errorf("the chain made anew: %+v, anchor %d", got, anchor)
	}
	var four, dated time.Time
	if err := db.pool.QueryRow(main, "SELECT (SELECT chained_at FROM audit_log WHERE chain_seq = 4), (SELECT chained_at FROM audit_log WHERE chain_seq = 5)").
		Scan(&four, &dated); err != nil || !dated.Equal(four) {
		t.Errorf("the entry dated back takes the time of the one before: %s, %s, %v", dated, four, err)
	}
	// Place 2 is as old as before and goes, the place left at 3 folds with it; the entry dated back stays.
	if n, err := db.ExpireLog(main); err != nil || n != 1 {
		t.Errorf("the retention after the migration took %d, %v", n, err)
	}
	if err := db.pool.QueryRow(main, "SELECT anchor_seq FROM audit_chain").Scan(&anchor); err != nil {
		t.Fatal(err)
	}
	if got := checkChain(t, db, main); len(got.Problems) != 0 || anchor != 3 || got.Entries != 4 || got.HeadSeq != 7 {
		t.Errorf("after the retention and its entry: %+v, anchor %d", got, anchor)
	}
}
