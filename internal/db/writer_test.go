// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// writers are the pools of asWriter, one per database; written are those pools themselves.
var writers, written sync.Map

// asWriter is db with a pool that logs in as a role that may write every table, as the role of the pool could before
// T-157: whoever has the rights of the owner, or a role given them by hand. It is no superuser and owns nothing, so
// row-level security holds it to the tenant of the context, as the pool. The tests of the chain attack the audit with
// it, and age the log as time would: the pool itself changes and deletes no entry (migration 140).
func asWriter(t *testing.T, db *DB) *DB {
	t.Helper()
	if w, ok := writers.Load(db); ok {
		return w.(*DB)
	}
	if _, ok := written.Load(db); ok {
		return db
	}
	ctx := context.Background()
	role := "writer_" + db.owner.Database
	// The superuser of the test server, also where another role migrates (inBothSetups).
	super := db.owner.Copy()
	super.User = pgtest.Owner
	owner, err := pgx.ConnectConfig(ctx, super)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(ctx) }()
	name := pgx.Identifier{role}.Sanitize()
	for _, sql := range []string{
		"DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '" + role + "') THEN CREATE ROLE " + name + " LOGIN; END IF; END $$",
		"GRANT ALL ON ALL TABLES IN SCHEMA public TO " + name,
		"GRANT ALL ON ALL SEQUENCES IN SCHEMA public TO " + name,
	} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	config, err := pgxpool.ParseConfig(db.owner.ConnString())
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.User = role
	config.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		id, _ := tenant.From(ctx)
		_, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', $1, false)", id)
		return err == nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	w := &DB{pool: pool, owner: db.owner}
	t.Cleanup(func() {
		writers.Delete(db)
		written.Delete(w)
		pool.Close()
	})
	writers.Store(db, w)
	written.Store(w, true)
	return w
}

// deleteAudit deletes the entries of the class audit of the tenant of ctx that where selects (with args from $1 on), as
// the retention did before migration 140 but with any condition, the young entries too: called on asWriter, it is the
// attack whose traces the walk and the head kept outside must show (M12). Each entry leaves its place, its times and
// the hash of its fields behind, and a run of such places from the start of the chain folds into its anchor.
func (db *DB) deleteAudit(ctx context.Context, where string, args ...any) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO audit_chain DEFAULT VALUES ON CONFLICT (tenant) DO NOTHING`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM audit_chain FOR UPDATE`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `WITH gone AS (DELETE FROM audit_log WHERE class = 'audit' AND `+where+`
				RETURNING chain_seq, at, chained_at, audit_content(tenant, id, actor, via, action, object, detail) AS content),
			behind AS (INSERT INTO audit_chain_gone (seq, at, chained, content) SELECT chain_seq, at, chained_at, content FROM gone WHERE chain_seq IS NOT NULL)
			SELECT count(*) FROM gone`, args...).Scan(&n); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `WITH RECURSIVE run AS (
				SELECT anchor_seq AS seq, anchor_hash AS hash, anchor_prev AS prev, anchor_at AS stamp, anchor_chained AS chained,
					anchor_content AS content FROM audit_chain
				UNION ALL SELECT g.seq, audit_link(run.hash, g.seq, g.at, g.chained, g.content), run.hash, g.at, g.chained, g.content
				FROM audit_chain_gone g JOIN run ON g.seq = run.seq + 1),
			tip AS (SELECT * FROM run ORDER BY seq DESC LIMIT 1),
			folded AS (DELETE FROM audit_chain_gone WHERE seq <= (SELECT seq FROM tip))
			UPDATE audit_chain SET anchor_seq = tip.seq, anchor_hash = tip.hash, anchor_prev = tip.prev, anchor_at = tip.stamp,
				anchor_chained = tip.chained, anchor_content = tip.content FROM tip`)
		return err
	})
	return n, err
}

// ageLog makes the entries of the log of the tenant of ctx older by days, as time would: their own time, and for the
// class audit the time of the chain with every hash made anew, so the chain stays whole.
func ageLog(t *testing.T, db *DB, ctx context.Context, days int) {
	t.Helper()
	if _, err := asWriter(t, db).pool.Exec(ctx, "UPDATE audit_log SET at = at - make_interval(days => $1) WHERE class <> 'audit'", days); err != nil {
		t.Fatal(err)
	}
	ageChain(t, db, ctx, 1<<62, days)
}
