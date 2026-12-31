// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// Which versions of a page show which attachment is kept as they are written (M15 of review round 11a, migration 139):
// the rule of the horizon for attachments (T-67, migration 136) stays as it was, and asking it no longer reads the
// history of the page.

// oldAttachmentSeen is attachment_seen as migration 136 defined it, over the versions themselves: the oracle the rows
// are measured against.
const oldAttachmentSeen = `
CREATE FUNCTION pg_temp.old_shows(body text, pg text, att text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
    SELECT body IS NOT NULL AND strpos(body, '/api/pages/' || pg || '/attachments/' || att) > 0
        AND body ~ ('/api/pages/' || pg || '/attachments/' || att || '([^0-9]|$)')
$$;
CREATE FUNCTION pg_temp.old_seen(pg text, att text, at timestamptz, horizon timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT horizon IS NULL OR at >= horizon
        OR NOT EXISTS (SELECT 1 FROM block_versions v WHERE v.page = pg AND pg_temp.old_shows(v.body, pg, att))
        OR EXISTS (
        SELECT 1 FROM block_versions v WHERE v.page = pg AND pg_temp.old_shows(v.body, pg, att)
            AND NOT EXISTS (SELECT 1 FROM block_versions w
                WHERE w.page = pg AND w.block = v.block AND w.version > v.version AND w.at < horizon))
$$;`

// shownVersion is one version of a block written straight into block_versions, minutes after a moment in the past.
type shownVersion struct {
	block   string
	minutes int
	body    *string
}

func showing(page string, ids ...string) *string {
	body := "text"
	for _, id := range ids {
		body += " ![p](" + AttachmentPath(page, id) + ")"
	}
	return &body
}

// compareWithTheOldRule asks the old and the new rule for every attachment number, horizon and time of adding on the
// pages, and fails on every answer that differs; it returns how many answers were yes and no, so that a test sees it
// asked both.
func compareWithTheOldRule(t *testing.T, tx pgx.Tx, ctx context.Context, base time.Time, pages ...string) (yes, no int) {
	t.Helper()
	atts := []string{"a1", "a2", "a3", "a4", "a5", "a10", "a11", "a12", "a13"}
	var horizons []any
	horizons = append(horizons, nil, "infinity")
	for m := 0; m <= 110; m += 5 {
		horizons = append(horizons, base.Add(time.Duration(m)*time.Minute).Format(time.RFC3339Nano))
	}
	for _, page := range pages {
		for _, h := range horizons {
			for _, added := range []time.Time{base.Add(-time.Hour), base.Add(30 * time.Minute)} {
				rows, err := tx.Query(ctx, `SELECT x, pg_temp.old_seen($1, x, $3, $2::timestamptz), attachment_seen($1, x, $3, $2::timestamptz)
					FROM unnest($4::text[]) x`, page, h, added, atts)
				if err != nil {
					t.Fatal(err)
				}
				for rows.Next() {
					var att string
					var old, now bool
					if err := rows.Scan(&att, &old, &now); err != nil {
						t.Fatal(err)
					}
					if old != now {
						t.Errorf("page %s, %s added %s, horizon %v: the old rule says %v, the new %v", page, att, added.Format(time.TimeOnly), h, old, now)
					}
					if now {
						yes++
					} else {
						no++
					}
				}
				if err := rows.Err(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	return yes, no
}

// writeVersions writes the versions, one statement each or all in one statement.
func writeVersions(t *testing.T, tx pgx.Tx, ctx context.Context, page, author string, base time.Time, versions []shownVersion, oneStatement bool) {
	t.Helper()
	if oneStatement {
		var blocks, bodies []*string
		var ats []time.Time
		for _, v := range versions {
			blocks = append(blocks, &v.block)
			bodies = append(bodies, v.body)
			ats = append(ats, base.Add(time.Duration(v.minutes)*time.Minute))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO block_versions (page, block, body, author, at)
			SELECT $1, b, x, $2, at FROM unnest($3::text[], $4::text[], $5::timestamptz[]) WITH ORDINALITY AS v(b, x, at, n) ORDER BY n`,
			page, author, blocks, bodies, ats); err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, v := range versions {
		if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, at) VALUES ($1, $2, $3, $4, $5)",
			page, v.block, v.body, author, base.Add(time.Duration(v.minutes)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
}

// TestTheShownAttachmentsAreTheOldRule: the rows give the same answer as the versions did, for a history written by
// hand with the hard cases and for random ones, one version per statement or all in one; and rebuilt from the versions
// (the backfill of the migration), they are the rows the trigger kept.
func TestTheShownAttachmentsAreTheOldRule(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	var pages []Object
	for i := range 5 {
		p, err := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d", i), space.ID)
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, p)
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, oldAttachmentSeen); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-24 * time.Hour).Truncate(time.Minute)
	p, q := pages[0].ID, pages[1].ID
	adjacent := "![x](" + AttachmentPath(p, "a10") + AttachmentPath(p, "a2") + ")"
	other := "![x](" + AttachmentPath(q, "a5") + ")"
	writeVersions(t, tx, ctx, p, anna.ID, base, []shownVersion{
		{"b1", 10, showing(p, "a1")}, {"b1", 20, showing(p)}, {"b1", 30, showing(p, "a1")}, {"b1", 40, nil},
		{"b2", 15, &adjacent}, {"b2", 50, showing(p, "a2")},
		// A version with a time before the one it follows, as an import writes: a11 went at 25 though shown at 60.
		{"b3", 60, showing(p, "a11")}, {"b3", 25, showing(p)},
		{"b4", 35, showing(p, "a4")},
		{"b5", 45, &other}, {"b6", 45, showing(p, "a12")},
		// Taken out and put back in another block.
		{"b7", 5, showing(p, "a3")}, {"b7", 12, showing(p)}, {"b8", 55, showing(p, "a3")}, {"b8", 65, showing(p)},
	}, false)
	// The address of p's attachment in another page shows nothing of p.
	writeVersions(t, tx, ctx, q, anna.ID, base, []shownVersion{{"b1", 10, showing(p, "a13")}}, false)
	random := rand.New(rand.NewPCG(67, 139))
	history := func() []shownVersion {
		var out []shownVersion
		for range 120 {
			v := shownVersion{block: fmt.Sprintf("b%d", 1+random.IntN(6)), minutes: random.IntN(110)}
			switch r := random.IntN(10); {
			case r == 0:
			case r < 4:
				v.body = showing(pages[2].ID)
			default:
				var ids []string
				for _, id := range []string{"a1", "a2", "a10", "a11"} {
					if random.IntN(3) == 0 {
						ids = append(ids, id)
					}
				}
				v.body = showing(pages[2].ID, ids...)
			}
			out = append(out, v)
		}
		return out
	}
	random1 := history()
	writeVersions(t, tx, ctx, pages[2].ID, anna.ID, base, random1, false)
	// The same history once more on two pages, one statement each: the trigger fires at its end, row by row.
	for _, page := range []string{pages[3].ID, pages[4].ID} {
		again := slices.Clone(random1)
		for i := range again {
			if again[i].body != nil {
				body := (*again[i].body)
				body = strings.ReplaceAll(body, pages[2].ID, page)
				again[i].body = &body
			}
		}
		writeVersions(t, tx, ctx, page, anna.ID, base, again, page == pages[3].ID)
	}
	var ids []string
	for _, page := range pages {
		ids = append(ids, page.ID)
	}
	yes, no := compareWithTheOldRule(t, tx, ctx, base, ids...)
	if yes == 0 || no == 0 {
		t.Errorf("the rules said yes %d and no %d times: the history proves too little", yes, no)
	}
	compareWithTheRebuilt(t, tx, ctx)
}

// compareWithTheRebuilt fails where the rows the trigger kept are not those rebuilt from the versions, or where there
// are none; the rows are rebuilt in tx.
func compareWithTheRebuilt(t *testing.T, tx pgx.Tx, ctx context.Context) {
	t.Helper()
	rowsOf := func() []string {
		rows, err := tx.Query(ctx, "SELECT concat_ws(' ', page, attachment, block, gone) FROM attachment_shows ORDER BY 1")
		if err != nil {
			t.Fatal(err)
		}
		out, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	kept := rowsOf()
	if _, err := tx.Exec(ctx, "SELECT attachment_shows_rebuild(current_setting('underdoc.tenant'))"); err != nil {
		t.Fatal(err)
	}
	if rebuilt := rowsOf(); !slices.Equal(kept, rebuilt) || len(kept) == 0 {
		t.Errorf("the rows rebuilt from the versions are not the rows the trigger kept:\nkept    %v\nrebuilt %v", kept, rebuilt)
	}
}

// queryWork runs a query under EXPLAIN (ANALYZE, BUFFERS) and returns the pages of the database it touched, read or
// found in the cache: the work, which does not hang on the load of the machine as a time does.
func queryWork(t *testing.T, db *DB, ctx context.Context, sql string, args ...any) int {
	t.Helper()
	var plan []byte
	if err := db.pool.QueryRow(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+sql, args...).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	var out []struct {
		Plan struct {
			Hit  int `json:"Shared Hit Blocks"`
			Read int `json:"Shared Read Blocks"`
		}
	}
	if err := json.Unmarshal(plan, &out); err != nil || len(out) != 1 {
		t.Fatalf("plan %s: %v", plan, err)
	}
	return out[0].Plan.Hit + out[0].Plan.Read
}

// TestTheListOfAttachmentsDoesNotReadTheHistory (M15 of review round 11a): the list of the attachments of a page and
// the names the search checks cost a later reader the same for a page of a short history and one of a long one. Before,
// every attachment read all versions of the page, twice for one hidden: 20 attachments of 2,000 versions were twenty
// times the work of 20 of 100. Counted in pages of the database, not in time.
func TestTheListOfAttachmentsDoesNotReadTheHistory(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	const attachments = 20
	page := func(name string, edits, first int) Object {
		p, err := db.CreatePage(ctx, anna, name, space.ID)
		if err != nil {
			t.Fatal(err)
		}
		for i := range attachments {
			upload(t, db, anna.ID, UploadTarget{Page: p.ID}, fmt.Sprintf("f%d.pdf", i), 4, sha(first+i))
		}
		// One block per attachment, edited many times; the last edit of every second one drops the picture (history).
		if _, err := db.pool.Exec(ctx, `INSERT INTO block_versions (page, block, body, author, at)
			SELECT $1, 'b' || i, CASE WHEN e = $4 AND i % 2 = 0 THEN 'text ' || repeat('x', 200)
				ELSE '![p](/api/pages/' || $1 || '/attachments/a' || i || ') ' || repeat('x', 200) || e END, $2,
				now() - interval '1 day' + e * interval '1 second'
			FROM generate_series(1, $3) i, generate_series(1, $4) e`, p.ID, anna.ID, attachments, edits); err != nil {
			t.Fatal(err)
		}
		return p
	}
	short, long := page("Short", 5, 9000), page("Long", 100, 9100)
	time.Sleep(5 * time.Millisecond)
	for _, p := range []Object{short, long} {
		if err := db.SetGrant(ctx, p.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []Object{short, long} {
		for who, want := range map[string]int{carl.ID: attachments / 2, anna.ID: attachments} {
			list, err := db.Attachments(ctx, p.ID, who)
			if err != nil || len(list) != want {
				t.Fatalf("%s lists %d attachments of %s (%v), want %d", who, len(list), p.Title, err, want)
			}
			names, err := db.SeenAttachmentNames(ctx, []string{p.ID}, who)
			if err != nil || len(names[p.ID]) != want {
				t.Fatalf("%s is given %d names of %s (%v), want %d", who, len(names[p.ID]), p.Title, err, want)
			}
		}
	}
	for _, q := range []struct {
		name string
		sql  string
		args func(p Object) []any
	}{
		{"the list", attachmentsQuery, func(p Object) []any { return []any{p.ID, carl.ID} }},
		{"the names of the search", seenNamesQuery, func(p Object) []any { return []any{[]string{p.ID}, carl.ID} }},
	} {
		queryWork(t, db, ctx, q.sql, q.args(long)...) // warm
		few, many := queryWork(t, db, ctx, q.sql, q.args(short)...), queryWork(t, db, ctx, q.sql, q.args(long)...)
		t.Logf("%s for carl: %d pages of the database for %d versions, %d for %d", q.name, few, attachments*5, many, attachments*100)
		if many > few+few/10+10 {
			t.Errorf("%s for carl reads the history: %d pages of the database for %d versions, %d for %d", q.name, few,
				attachments*5, many, attachments*100)
		}
	}
}

// TestTwoWritersOfABlockAtOnce: the second of two writers of a block waits for the first, so the rows it settles hold
// what the first wrote. The first shows an attachment in a block it had never shown and has not committed; the second
// writes a version of the block without it, waits, and then marks it gone by that version. Without the wait the second
// would not see the first's new row, and the attachment would stand as shown in the block's last version, for every
// later reader.
func TestTwoWritersOfABlockAtOnce(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	b, err := db.AddBlock(ctx, h.page.ID, anna.ID, "", "plain")
	if err != nil {
		t.Fatal(err)
	}
	first, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Rollback(ctx)
	if _, err := first.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) VALUES ($1, $2, $3, $4)",
		h.page.ID, b.ID, *showing(h.page.ID, h.shown), anna.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) VALUES ($1, $2, 'plain again', $3)",
				h.page.ID, b.ID, anna.ID)
			return err
		})
	}()
	select {
	case err := <-done:
		t.Fatalf("the second writer did not wait for the first: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var gone *time.Time
	if err := db.pool.QueryRow(ctx, "SELECT gone FROM attachment_shows WHERE page = $1 AND attachment = $2 AND block = $3",
		h.page.ID, h.shown, b.ID).Scan(&gone); err != nil {
		t.Fatal(err)
	}
	if gone == nil {
		t.Errorf("%s stands as shown in the last version of %s, which the second writer wrote without it", h.shown, b.ID)
	}
}

// TestALowerVersionSettledAfterAHigherOne: the version number is given at the insert, the lock on the block is taken in
// the trigger after it. carl holds the block's row (as a writer that changes the block does), anna's insert draws the
// lower number and waits in her trigger; carl then writes the higher version, without the attachment, and commits.
// anna's trigger runs last, for the lower version: it must find the rows anew from the versions, else the attachment
// stands as shown in the block's last version, for every later reader.
func TestALowerVersionSettledAfterAHigherOne(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	b, err := db.AddBlock(ctx, h.page.ID, anna.ID, "", "plain")
	if err != nil {
		t.Fatal(err)
	}
	holder, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback(ctx)
	if _, err := holder.Exec(ctx, "SELECT 1 FROM blocks WHERE page = $1 AND id = $2 FOR NO KEY UPDATE", h.page.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) VALUES ($1, $2, $3, $4)",
				h.page.ID, b.ID, *showing(h.page.ID, h.shown), anna.ID)
			return err
		})
	}()
	// anna's row is in, with its number, once her trigger waits for the lock.
	deadline := time.Now().Add(30 * time.Second)
	for waiting := false; !waiting; time.Sleep(20 * time.Millisecond) {
		if len(done) > 0 {
			t.Fatalf("anna's insert ended without waiting: %v", <-done)
		}
		if err := db.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
			WHERE NOT l.granted AND a.datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("anna's insert does not wait for the lock of the block")
		}
	}
	if _, err := holder.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) VALUES ($1, $2, 'plain again', $3)",
		h.page.ID, b.ID, carl.ID); err != nil {
		t.Fatal(err)
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var last string
	if err := db.pool.QueryRow(ctx, "SELECT coalesce(body, '') FROM block_versions WHERE page = $1 AND block = $2 ORDER BY version DESC LIMIT 1",
		h.page.ID, b.ID).Scan(&last); err != nil {
		t.Fatal(err)
	}
	if last != "plain again" {
		t.Fatalf("the higher version is not carl's, the race did not come about: %q", last)
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	compareWithTheRebuilt(t, tx, ctx)
}

// TestTheBackfillHidesWhatWasThere: a page with history from before migration 139, in two tenants. a1 was shown in b1
// and taken out the day after; a2 still stands in b2. After the migration a later reader (horizon now) does not see a1
// and sees a2, as by the rule of migration 136.
func TestTheBackfillHidesWhatWasThere(t *testing.T) {
	ctx := context.Background()
	url := pgtest.URL(t)
	conn, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, conn, 138); err != nil {
		t.Fatal(err)
	}
	const page = "ppppppppp2"
	for _, tenantID := range []string{tenant.Main, "acme"} {
		if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', $1, false)", tenantID); err != nil {
			t.Fatal(err)
		}
		if tenantID != tenant.Main {
			if _, err := conn.Exec(ctx, "INSERT INTO tenants (id, name) VALUES ($1, $1)", tenantID); err != nil {
				t.Fatal(err)
			}
		}
		for _, step := range []string{
			`INSERT INTO accounts (id, login, name) VALUES ('u-anna', 'anna', 'Anna')`,
			`INSERT INTO objects (id, kind, title, owner, parent, area) VALUES
				('ppppppppp1', 'collection', 'Space', 'u-anna', NULL, 'docs'),
				('ppppppppp2', 'page', 'Page', 'u-anna', 'ppppppppp1', 'docs')`,
			`INSERT INTO blobs (sha256, size) VALUES (repeat('a', 64), 1)`,
			`INSERT INTO attachments (page, id, blob, size, name, content_type, author, at) VALUES
				('ppppppppp2', 'a1', repeat('a', 64), 1, 'old.png', 'image/png', 'u-anna', now() - interval '3 days'),
				('ppppppppp2', 'a2', repeat('a', 64), 1, 'new.png', 'image/png', 'u-anna', now() - interval '3 days')`,
			`INSERT INTO blocks (page, id, position, body) VALUES ('ppppppppp2', 'b1', 1, 'plain'),
				('ppppppppp2', 'b2', 2, '![x](/api/pages/ppppppppp2/attachments/a2)')`,
			`INSERT INTO block_versions (page, block, body, author, at) VALUES
				('ppppppppp2', 'b1', '![x](/api/pages/ppppppppp2/attachments/a1)', 'u-anna', now() - interval '2 days'),
				('ppppppppp2', 'b2', '![x](/api/pages/ppppppppp2/attachments/a2)', 'u-anna', now() - interval '2 days'),
				('ppppppppp2', 'b1', 'plain', 'u-anna', now() - interval '1 day')`,
		} {
			if _, err := conn.Exec(ctx, step); err != nil {
				t.Fatalf("%s: %s: %v", tenantID, step, err)
			}
		}
	}
	if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', '', false)"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tenantID := range []string{tenant.Main, "acme"} {
		rows, err := db.pool.Query(tenant.With(ctx, tenantID), `SELECT a.id || ':' || attachment_seen(a.page, a.id, a.at, now())::text
			FROM attachments a WHERE a.page = $1 ORDER BY a.id`, page)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"a1:false", "a2:true"}; !slices.Equal(got, want) {
			t.Errorf("%s: after the backfill a later reader sees %v, want %v", tenantID, got, want)
		}
	}
}

// TestTheHorizonOfThePageItself: attachmentSeen2 takes the horizon of $1 and holds the attachments to that page, so a
// query whose $1 is another object, here a page carl owns, finds none of anna's page instead of asking carl's horizon on
// his own page (review of M15).
func TestTheHorizonOfThePageItself(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	space, _ := db.CreateCollection(ctx, carl, "Carl's", "")
	own, err := db.CreatePage(ctx, carl, "Own", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM attachments a WHERE a.id = $3 AND "+attachmentSeen2,
		own.ID, carl.ID, h.old).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("with carl's own page as $1 the hidden attachment of anna's page is seen %d times", n)
	}
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM attachments a WHERE a.id = $3 AND "+attachmentSeen2,
		h.page.ID, anna.ID, h.old).Scan(&n); err != nil || n != 1 {
		t.Errorf("anna sees her old attachment %d times (%v)", n, err)
	}
}

// TestABlockMovedInShowsNoHiddenAttachment (review round 11a): carl writes the address of the old attachment of anna's
// page in a page of his own, where it is no attachment of that page (UD067 asks only the page's own), then moves the
// block into anna's page. Moved in, the block is a new version of her page by carl: refused, and the attachment stays
// hidden.
func TestABlockMovedInShowsNoHiddenAttachment(t *testing.T) {
	db, ctx := setup(t)
	h := newHorizonPage(t, db, ctx)
	space, _ := db.CreateCollection(ctx, carl, "Carl's", "")
	own, err := db.CreatePage(ctx, carl, "Own", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := db.AddBlock(ctx, own.ID, carl.ID, "", "![x]("+AttachmentPath(h.page.ID, h.old)+")")
	if err != nil {
		t.Fatalf("the address of another page's attachment in carl's own page: %v", err)
	}
	if _, err := db.MoveBlockTo(ctx, own.ID, b.ID, carl.ID, h.page.ID, ""); err == nil {
		t.Errorf("carl moved a block with the hidden attachment into anna's page")
	}
	if got := attachmentIDs(t, db, ctx, h.page.ID, carl.ID); slices.Contains(got, h.old) {
		t.Errorf("after the move carl is listed %v", got)
	}
	if _, err := db.GetAttachment(ctx, h.page.ID, h.old, carl.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("carl opens the old attachment: %v", err)
	}
}
