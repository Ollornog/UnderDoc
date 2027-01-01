// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// The horizon per account (T-67). Content taken out of a page while few read it stays in its versions; once more read
// the page, they would read it there. So each account sees the versions of an object from the moment it began to read
// it without a break, or all of them where whoever made it a reader gave the history along; its owner and whoever
// manages it see all of them. Readers who read before keep what they saw when more come (T-40 had one horizon per
// object, which every new reader moved for everyone).
//
// What an account read when is written at the change that made it a reader, into read_since (account, object, since),
// at the level of that change: the object of an entry, of the inheritance restored, of a move, of a link taken, of an
// entry of a group joined or left. since is NULL for the whole history. The row that holds is the nearest one on the
// object or above it, up to the first level that does not inherit (read_since_of); no row is the whole history. Nothing
// is derived from the time stamps of the tables of rights.
//
// A change is settled by comparing who reads before and after it, set-based like object_readers (B-14): for every
// account that begins to read an object it may change (a level), since is now, or NULL with the history; for every
// account that read it before and still does, it stays what it was, also where a row written above for the change would
// otherwise hide what it read (a row is written on such a level with what it held). Rows are written only where the
// nearest row would say something else, so a move of a space read by 10,000 accounts writes none for those who read
// both places from the same moment.

type historyKey struct{}

// historyChoice is what a request says of the history: who says it, and whether it gives it along; clear takes a
// choice kept on an entry or a link back, so the setting of the tenant holds for later readers again (T-91).
type historyChoice struct {
	who   string
	give  bool
	clear bool
}

// WithHistory marks the changes of a request as the wish of the account to give the history along to the new readers:
// old versions stay visible to whoever may read them from now on, as far as the account sees them all. The default is
// no. An empty account takes a wish of the context away.
func WithHistory(ctx context.Context, accountID string) context.Context {
	return WithHistoryChoice(ctx, accountID, true)
}

// WithHistoryChoice marks the changes of a request with the choice the account made about the history (T-67): given
// along or not. A choice made, also no, is kept on an entry and a link for whoever reads through it later; without one
// the setting of the tenant holds for them.
func WithHistoryChoice(ctx context.Context, accountID string, give bool) context.Context {
	return context.WithValue(ctx, historyKey{}, historyChoice{who: accountID, give: give})
}

// WithHistoryCleared marks the changes of a request as taking back the choice kept on an entry or a link (T-91): later
// readers through it get the history as the tenant sets it. It gives nothing along to the readers the change adds.
func WithHistoryCleared(ctx context.Context, accountID string) context.Context {
	return context.WithValue(ctx, historyKey{}, historyChoice{who: accountID, clear: true})
}

// historyOf returns the account that wishes to give the history along, empty for none.
func historyOf(ctx context.Context) string {
	if c, _ := ctx.Value(historyKey{}).(historyChoice); c.give {
		return c.who
	}
	return ""
}

// storedHistory returns the choice a change of the request keeps on an entry or a link of an object for whoever reads
// through it later (T-67), and whether it keeps one at all: the whole history only from who manages the object (an
// administrator who does not keeps none, and the setting of the tenant holds), no from anyone who says no, none from
// anyone who takes the choice back (T-91).
func storedHistory(ctx context.Context, q pgx.Tx, objectID string) (*bool, bool, error) {
	c, _ := ctx.Value(historyKey{}).(historyChoice)
	if c.who == "" {
		return nil, false, nil
	}
	if c.clear {
		return nil, true, nil
	}
	if !c.give {
		no := false
		return &no, true, nil
	}
	var manages bool
	if err := q.QueryRow(ctx, "SELECT object_may($1, $2, 'manage')", objectID, c.who).Scan(&manages); err != nil {
		return nil, false, err
	}
	if !manages {
		return nil, true, nil
	}
	return &manages, true, nil
}

// linkHistory is the choice kept on a link l that holds when an account begins to read through it (T-67): no always,
// since it only narrows (review by the team server, N21); yes only while its maker still manages the object; NULL where
// none holds, and the setting of the tenant decides.
const linkHistory = `CASE WHEN l.history = false THEN false
	WHEN l.history AND (object_decide(l.object, l.created_by, 'manage', false, false)).allowed THEN true END`

// laterReader resolves, for an account that begins to read through an entry of the tenant or a link without anyone
// asked at that moment, whether it gets the history (T-67, decided by the maintainer): the choice kept on the entry or
// the link (linkHistory), else the setting of the tenant. Resolved now and written, so a later change of either gives
// nothing back. A value of NULL from the change itself stays.
func laterReader(ctx context.Context, tx pgx.Tx, value func(d readerDecision) (*time.Time, error)) func(d readerDecision) (*time.Time, error) {
	return func(d readerDecision) (*time.Time, error) {
		v, err := value(d)
		if err != nil || v == nil || (d.kind != ToTenant && d.kind != "link") {
			return v, err
		}
		var give bool
		if err := tx.QueryRow(ctx, `SELECT coalesce(CASE $2
				WHEN 'tenant' THEN (SELECT g.history FROM grants g
					WHERE g.object = $1 AND g.kind = 'tenant' AND g.action = 'read' AND g.value = 'allow')
				ELSE (SELECT `+linkHistory+` FROM share_links l WHERE l.id = $3) END,
				(SELECT s.later_readers FROM history_settings s), false)`, d.level, d.kind, d.who).Scan(&give); err != nil {
			return nil, err
		}
		if give {
			return nil, nil
		}
		return v, nil
	}
}

// Horizon returns from when on the viewer sees the versions of an object: the moment it began to read it, by the
// nearest row of read_since on it or above it, or the zero time for all of them, for its owner, for whoever manages it,
// and where no row holds (T-67). It is version_horizon of the database (migration 136), which decides in SQL as well,
// such as which attachments of a page the viewer sees (attachmentSeen).
func (db *DB) Horizon(ctx context.Context, objectID, viewer string) (time.Time, error) {
	return horizonOf(ctx, db.pool, objectID, viewer)
}

// horizonOf is Horizon asked with q, such as an open transaction.
func horizonOf(ctx context.Context, q execer, objectID, viewer string) (time.Time, error) {
	var since *time.Time
	err := q.QueryRow(ctx, `SELECT version_horizon($1, $2)`, objectID, viewer).Scan(&since)
	if err != nil || since == nil {
		return time.Time{}, err
	}
	return *since, nil
}

// GivesHistory tells whether the wish of an account to give the history of an object along counts (T-40, T-51, T-67):
// only its owner and whoever manages it see all of it, whatever they read since; from anyone else the wish is ignored.
func (db *DB) GivesHistory(ctx context.Context, objectID, accountID string) (bool, error) {
	return db.May(ctx, objectID, accountID, ActManage)
}

// historyValue returns what a change of a request gives the accounts that begin to read a level through it: NULL, the
// whole history, where the account that wishes to give it along manages the level (GivesHistory); otherwise the moment
// of the change.
func historyValue(ctx context.Context, q pgx.Tx, level string, now time.Time) (*time.Time, error) {
	if who := historyOf(ctx); who != "" {
		var manages bool
		if err := q.QueryRow(ctx, "SELECT object_may($1, $2, 'manage')", level, who).Scan(&manages); err != nil {
			return nil, err
		}
		if manages {
			return nil, nil
		}
	}
	return &now, nil
}

// txNow returns the moment of the transaction, which every row of read_since of a change carries.
func txNow(ctx context.Context, q pgx.Tx) (time.Time, error) {
	var now time.Time
	err := q.QueryRow(ctx, "SELECT now()").Scan(&now)
	return now, err
}

// readLevel is an object whose readers a change may change, with what settling needs of it.
type readLevel struct {
	id string
	// root is the index of the level that made the change nearest above it (its value), -1 where none.
	root int
	// depth is how deep it lies after the change, so that levels above are settled first.
	depth int
	// before and after are its levels of rows (read_levels), nearest first, before and after the change.
	before, after []string
}

// readState tells of an account and a level whether it read the level before the change and reads it after, and what
// it is given where it begins to: a moment, or nil for the whole history.
type readState func(account string, l int) (before, after bool, value *time.Time)

type readKey struct{ account, object string }

// settleReads writes the rows of read_since that make the lookup tell, for each of accounts on each level it reads after
// the change, what it should: what it told before where the account read the level before, its value where it begins
// to. Levels go from the top down, so a row written above is seen below. It returns the levels where an account began
// to read.
func settleReads(ctx context.Context, tx pgx.Tx, levels []readLevel, accounts []string, state readState) ([]string, error) {
	if len(levels) == 0 || len(accounts) == 0 {
		return nil, nil
	}
	var objects []string
	for _, l := range levels {
		objects = append(objects, l.before...)
		objects = append(objects, l.after...)
	}
	slices.Sort(objects)
	objects = slices.Compact(objects)
	rows := map[readKey]*time.Time{}
	query := "SELECT account, object, since FROM read_since WHERE object = ANY ($1::text[]) AND account = ANY ($2::text[])"
	result, err := tx.Query(ctx, query, objects, accounts)
	if err != nil {
		return nil, err
	}
	var k readKey
	var since *time.Time
	if _, err := pgx.ForEachRow(result, []any{&k.account, &k.object, &since}, func() error {
		rows[k] = since
		return nil
	}); err != nil {
		return nil, err
	}
	// Who is held back (read_held, as read_since_of tells it): where such an account read a level before with no row,
	// it saw nothing from before now, and that is what it keeps, the moment of the change (review of T-85); a row it
	// has is what it was given before its mark and stays.
	result, err = tx.Query(ctx, "SELECT a FROM unnest($1::text[]) a WHERE read_held(a)", accounts)
	if err != nil {
		return nil, err
	}
	held, err := pgx.CollectRows(result, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	var now time.Time
	if len(held) > 0 {
		if now, err = txNow(ctx, tx); err != nil {
			return nil, err
		}
	}
	find := func(account string, chain []string) (*time.Time, bool) {
		for _, o := range chain {
			if v, ok := rows[readKey{account, o}]; ok {
				return v, true
			}
		}
		return nil, false
	}
	lookup := func(account string, chain []string) *time.Time {
		v, _ := find(account, chain)
		return v
	}
	told := func(account string, chain []string) *time.Time {
		v, ok := find(account, chain)
		if !ok && slices.Contains(held, account) {
			return &now
		}
		return v
	}
	// What each account should be told on each level, from the rows as they were before the change.
	type want struct {
		set   bool
		value *time.Time
	}
	wants := make([][]want, len(levels))
	grew := map[string]bool{}
	for i, l := range levels {
		wants[i] = make([]want, len(accounts))
		for j, a := range accounts {
			before, after, value := state(a, i)
			if !after {
				continue
			}
			if before {
				value = told(a, l.before)
			} else {
				grew[l.id] = true
			}
			wants[i][j] = want{true, value}
		}
	}
	order := make([]int, len(levels))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return levels[a].depth - levels[b].depth })
	var wAccounts, wObjects []string
	var wSince []*time.Time
	for _, i := range order {
		for j, a := range accounts {
			w := wants[i][j]
			if !w.set || sameSince(lookup(a, levels[i].after), w.value) {
				continue
			}
			rows[readKey{a, levels[i].id}] = w.value
			wAccounts = append(wAccounts, a)
			wObjects = append(wObjects, levels[i].id)
			wSince = append(wSince, w.value)
		}
	}
	if len(wAccounts) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO read_since (account, object, since)
			SELECT * FROM unnest($1::text[], $2::text[], $3::timestamptz[]) ORDER BY 1, 2
			ON CONFLICT (tenant, account, object) DO UPDATE SET since = EXCLUDED.since`, wAccounts, wObjects, wSince); err != nil {
			return nil, err
		}
	}
	out := make([]string, 0, len(grew))
	for id := range grew {
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}

func sameSince(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// markWidened notes that the readers of objects grew now: an agent restoring something from the trash into them, or
// below them, compares it with the moment of the deletion (T-40).
func markWidened(ctx context.Context, tx pgx.Tx, objects []string) error {
	if len(objects) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, "UPDATE objects SET widened = now() WHERE id = ANY ($1::text[]) AND widened IS DISTINCT FROM now()", objects)
	return err
}

// levelsQuery reads, for each object of $1, its levels of rows and how deep it lies.
const levelsQuery = `SELECT x.id, read_levels(x.id), (WITH RECURSIVE up AS (
		SELECT parent, 0 AS n FROM objects WHERE id = x.id
		UNION ALL SELECT o.parent, up.n + 1 FROM objects o JOIN up ON o.id = up.parent WHERE up.n < 200
	) SELECT max(n) FROM up)`

// readersChange runs change, a change that may let more accounts read the objects at roots and below them (an entry,
// the inheritance restored, a move, a group put inside another), and settles read_since for every account it lets read
// one of them newly (T-67). values gives what such an account is given at each root, worked out before the change; a
// level gets the value of the nearest root above it. whole takes everything below the roots, for a change that also
// holds where the inheritance is broken below (a move, the agents' ceiling); otherwise the levels end where it is. It
// runs in the transaction of the change, under its locks.
func readersChange(ctx context.Context, tx pgx.Tx, roots []string, whole bool, values func(root string) (*time.Time, error), change func() error) error {
	roots = slices.Compact(slices.Sorted(slices.Values(roots)))
	if len(roots) == 0 {
		return change()
	}
	rootValues := make([]*time.Time, len(roots))
	for i, r := range roots {
		var err error
		if rootValues[i], err = values(r); err != nil {
			return err
		}
	}
	return readersSettle(ctx, tx, roots, whole, nil, func(r int, _ string) (*time.Time, error) { return rootValues[r], nil }, change)
}

// readersSettle is readersChange for sorted roots: value gives what an account beginning to read is given at the root
// of index r, asked after the change; only, where not nil, are the accounts it settles (others are settled elsewhere).
func readersSettle(ctx context.Context, tx pgx.Tx, roots []string, whole bool, only map[string]bool, value func(r int, account string) (*time.Time, error),
	change func() error) error {
	// The levels: the roots, and below them every object where who reads may differ from its place (an entry, a link,
	// another owner, a private level, a break of the inheritance) or where a row is kept. Every other object reads as its
	// place does and is told what its place is told.
	rows, err := tx.Query(ctx, `WITH RECURSIVE down AS (
			SELECT o.id, 0 AS d, o.id AS root FROM objects o WHERE o.id = ANY ($1::text[])
			UNION ALL SELECT c.id, down.d + 1, down.root FROM objects c JOIN down ON c.parent = down.id
			WHERE ($2 OR c.inherit) AND down.d < 200
		) SELECT DISTINCT ON (d.id) d.id, d.root FROM down d JOIN objects o ON o.id = d.id LEFT JOIN objects p ON p.id = o.parent
		WHERE d.d = 0 OR NOT o.inherit OR o.private OR o.owner IS DISTINCT FROM p.owner
		   OR EXISTS (SELECT 1 FROM grants g WHERE g.object = d.id)
		   OR EXISTS (SELECT 1 FROM share_links l WHERE l.object = d.id)
		   OR EXISTS (SELECT 1 FROM read_since r WHERE r.object = d.id)
		ORDER BY d.id, d.d`, roots, whole)
	if err != nil {
		return err
	}
	var levels []readLevel
	var rootOf []string
	var id, root string
	if _, err := pgx.ForEachRow(rows, []any{&id, &root}, func() error {
		levels = append(levels, readLevel{id: id})
		rootOf = append(rootOf, root)
		return nil
	}); err != nil {
		return err
	}
	ids := make([]string, len(levels))
	for i, l := range levels {
		ids[i] = l.id
	}
	for i := range levels {
		levels[i].root = slices.Index(roots, rootOf[i])
	}
	readersOf := func() ([]map[string]bool, error) {
		out := make([]map[string]bool, len(levels))
		rows, err := tx.Query(ctx, "SELECT x.n, object_readers(x.id) FROM unnest($1::text[]) WITH ORDINALITY AS x(id, n)", ids)
		if err != nil {
			return nil, err
		}
		var n int
		var readers []string
		_, err = pgx.ForEachRow(rows, []any{&n, &readers}, func() error {
			m := make(map[string]bool, len(readers))
			for _, r := range readers {
				m[r] = true
			}
			out[n-1] = m
			return nil
		})
		return out, err
	}
	chains := func(after bool) error {
		rows, err := tx.Query(ctx, levelsQuery+" FROM unnest($1::text[]) WITH ORDINALITY AS x(id, n) ORDER BY x.n", ids)
		if err != nil {
			return err
		}
		i := 0
		var id string
		var chain []string
		var depth *int
		_, err = pgx.ForEachRow(rows, []any{&id, &chain, &depth}, func() error {
			if after {
				levels[i].after = chain
				if depth != nil {
					levels[i].depth = *depth
				}
			} else {
				levels[i].before = chain
			}
			i++
			return nil
		})
		return err
	}
	if err := chains(false); err != nil {
		return err
	}
	before, err := readersOf()
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	if err := chains(true); err != nil {
		return err
	}
	after, err := readersOf()
	if err != nil {
		return err
	}
	// The accounts to settle: those that begin to read a level, and where the levels of rows of a level changed (a move,
	// the inheritance restored), everyone who reads it, whose nearest row may be another one now.
	accounts := map[string]bool{}
	type rootKey struct {
		root    int
		account string
	}
	values := map[rootKey]*time.Time{}
	for i, l := range levels {
		moved := !slices.Equal(l.before, l.after)
		for a := range after[i] {
			if only != nil && !only[a] {
				continue
			}
			if moved || !before[i][a] {
				accounts[a] = true
			}
			if k := (rootKey{l.root, a}); !before[i][a] && l.root >= 0 {
				if _, ok := values[k]; !ok {
					if values[k], err = value(l.root, a); err != nil {
						return err
					}
				}
			}
		}
	}
	list := make([]string, 0, len(accounts))
	for a := range accounts {
		list = append(list, a)
	}
	slices.Sort(list)
	grew, err := settleReads(ctx, tx, levels, list, func(a string, i int) (bool, bool, *time.Time) {
		return before[i][a], after[i][a], values[rootKey{levels[i].root, a}]
	})
	if err != nil {
		return err
	}
	return markWidened(ctx, tx, grew)
}

// readerDecision is how object_decide decided reading for one account on one object: allowed, and at which level by
// what kind of holder (person, group, tenant, link).
type readerDecision struct {
	allowed          bool
	level, kind, who string
}

// readerChange runs change, a change of one account that may let it read more (a group joined or left, groups of the
// sign-in, a link taken, an unlock, a service account turned into a person, a new account), and settles read_since for
// it alone (T-67): object_decide on the levels where something decides for it, before and after. roots are the levels
// the change touches that it may not decide on yet (the objects with entries of a group it joins); fresh is an account
// that read nothing before. value gives what it is given where it begins to read, by how it reads there. It takes no
// lock of the rights itself: the callers hold what they need.
//
// What the account may read is also what its links lend (object_decide checks their maker): whoever took one of them may
// begin to read more as well, which lentChange settles (review by the team server, M8).
func readerChange(ctx context.Context, tx pgx.Tx, account string, roots []string, fresh bool, value func(d readerDecision) (*time.Time, error), change func() error) error {
	if change == nil {
		return accountChange(ctx, tx, account, roots, fresh, value, nil)
	}
	return lentChange(ctx, tx, account, func() error { return accountChange(ctx, tx, account, roots, fresh, value, change) })
}

// lentChange runs change, a change of what one account may read, and settles read_since for whoever took a link it made
// and begins to read through it (review by the team server, M8): the link lends what its maker may read and share, so
// leaving a group that denies a page below the object of the link opens the page to them. The levels are those of
// readersChange below the objects of its living links that someone took, ending where the inheritance is broken, as the
// links do; the accounts only those who took one, each given what the link gives a later reader (laterReader).
func lentChange(ctx context.Context, tx pgx.Tx, maker string, change func() error) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT l.object, u.account FROM share_links l JOIN share_link_users u ON u.link = l.id
		WHERE l.created_by = $1 AND u.account <> $1 AND l.mode IN ('comment', 'edit') AND (l.expires IS NULL OR l.expires > now())
		ORDER BY 1, 2`, maker)
	if err != nil {
		return err
	}
	var roots []string
	only := map[string]bool{}
	var object, taker string
	if _, err := pgx.ForEachRow(rows, []any{&object, &taker}, func() error {
		if len(roots) == 0 || roots[len(roots)-1] != object {
			roots = append(roots, object)
		}
		only[taker] = true
		return nil
	}); err != nil {
		return err
	}
	if len(roots) == 0 {
		return change()
	}
	now, err := txNow(ctx, tx)
	if err != nil {
		return err
	}
	// What each who took a link of the maker on a root is given there, asked once per root after the change: the choice
	// of the first of the links they took that lends reading, live and to comment or edit, as above and as object_decide
	// takes it (review by the team server, N25), else the setting of the tenant.
	gives := map[string]map[string]bool{}
	return readersSettle(ctx, tx, roots, false, only, func(r int, account string) (*time.Time, error) {
		root := roots[r]
		if gives[root] == nil {
			rows, err := tx.Query(ctx, `SELECT DISTINCT ON (u.account) u.account,
					coalesce(`+linkHistory+`, (SELECT s.later_readers FROM history_settings s), false)
				FROM share_links l JOIN share_link_users u ON u.link = l.id
				WHERE l.object = $1 AND l.created_by = $2 AND l.mode IN ('comment', 'edit') AND (l.expires IS NULL OR l.expires > now())
				ORDER BY u.account, l.id`, root, maker)
			if err != nil {
				return nil, err
			}
			gives[root] = map[string]bool{}
			var a string
			var give bool
			if _, err := pgx.ForEachRow(rows, []any{&a, &give}, func() error {
				gives[root][a] = give
				return nil
			}); err != nil {
				return nil, err
			}
		}
		if gives[root][account] {
			return nil, nil
		}
		return &now, nil
	}, change)
}

// accountChange is readerChange for the account alone.
func accountChange(ctx context.Context, tx pgx.Tx, account string, roots []string, fresh bool, value func(d readerDecision) (*time.Time, error), change func() error) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT x FROM (
			SELECT g.object FROM grants g WHERE g.action = 'read' AND (g.kind = 'tenant' OR (g.kind = 'person' AND g.who = $1)
				OR (g.kind = 'group' AND g.who = ANY (account_groups($1))))
			UNION ALL SELECT l.object FROM share_links l JOIN share_link_users u ON u.link = l.id WHERE u.account = $1
			UNION ALL SELECT r.object FROM read_since r WHERE r.account = $1
			UNION ALL SELECT o.id FROM objects o LEFT JOIN objects p ON p.id = o.parent
				WHERE o.owner = $1 AND (p.owner IS DISTINCT FROM $1 OR NOT o.inherit)
			UNION ALL SELECT unnest($2::text[])
		) c(x) JOIN objects o ON o.id = c.x ORDER BY x`, account, nonNil(roots))
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	levels := make([]readLevel, len(ids))
	for i, id := range ids {
		levels[i] = readLevel{id: id, root: -1}
	}
	decide := func() ([]readerDecision, error) {
		out := make([]readerDecision, len(ids))
		rows, err := tx.Query(ctx, `SELECT x.n, d.allowed, coalesce(d.object, ''), coalesce(d.kind, ''), coalesce(d.who, '')
			FROM unnest($2::text[]) WITH ORDINALITY AS x(id, n), LATERAL object_decide(x.id, $1, 'read', false, true) d`, account, ids)
		if err != nil {
			return nil, err
		}
		var n int
		var d readerDecision
		_, err = pgx.ForEachRow(rows, []any{&n, &d.allowed, &d.level, &d.kind, &d.who}, func() error {
			out[n-1] = d
			return nil
		})
		return out, err
	}
	chains := func(after bool) error {
		rows, err := tx.Query(ctx, levelsQuery+" FROM unnest($1::text[]) WITH ORDINALITY AS x(id, n) ORDER BY x.n", ids)
		if err != nil {
			return err
		}
		i := 0
		var id string
		var chain []string
		var depth *int
		_, err = pgx.ForEachRow(rows, []any{&id, &chain, &depth}, func() error {
			if after {
				levels[i].after = chain
				if depth != nil {
					levels[i].depth = *depth
				}
			} else {
				levels[i].before = chain
			}
			i++
			return nil
		})
		return err
	}
	if err := chains(false); err != nil {
		return err
	}
	before := make([]readerDecision, len(ids))
	if !fresh {
		if before, err = decide(); err != nil {
			return err
		}
	}
	if change != nil {
		if err := change(); err != nil {
			return err
		}
	}
	if err := chains(true); err != nil {
		return err
	}
	after, err := decide()
	if err != nil {
		return err
	}
	values := make([]*time.Time, len(ids))
	value = laterReader(ctx, tx, value)
	for i, d := range after {
		if d.allowed && !before[i].allowed {
			if values[i], err = value(d); err != nil {
				return err
			}
		}
	}
	grew, err := settleReads(ctx, tx, levels, []string{account}, func(_ string, i int) (bool, bool, *time.Time) {
		return before[i].allowed, after[i].allowed, values[i]
	})
	if err != nil {
		return err
	}
	return markWidened(ctx, tx, grew)
}

// groupEntryObjects returns the objects with an entry of reading of value to one of the groups, or to a group they are
// inside where the entry holds for subgroups; own tells whether the entries of the groups themselves count whatever they
// say of subgroups (for a person in them they do, for a group put inside them only those that hold for subgroups).
func groupEntryObjects(ctx context.Context, q pgx.Tx, groupIDs []string, own bool, value string) ([]string, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `WITH RECURSIVE up(id) AS (
			SELECT unnest($1::text[]) UNION SELECT gg.grp FROM group_groups gg JOIN up ON gg.member = up.id
		) SELECT DISTINCT g.object FROM grants g WHERE g.kind = 'group' AND g.action = 'read' AND g.value = $3
			AND g.who IN (SELECT id FROM up) AND (g.subgroups OR ($2 AND g.who = ANY ($1::text[]))) ORDER BY 1`, groupIDs, own, value)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// historyValues returns, for readersChange, what the accounts beginning to read through a change of the request are given
// at each root (historyValue), from the moment of the transaction.
func historyValues(ctx context.Context, tx pgx.Tx) (func(root string) (*time.Time, error), error) {
	now, err := txNow(ctx, tx)
	if err != nil {
		return nil, err
	}
	return func(root string) (*time.Time, error) { return historyValue(ctx, tx, root, now) }, nil
}

// historyDecisions is historyValues for readerChange: the account is given what the request gives at the level that
// decides for it.
func historyDecisions(ctx context.Context, tx pgx.Tx) (func(d readerDecision) (*time.Time, error), error) {
	now, err := txNow(ctx, tx)
	if err != nil {
		return nil, err
	}
	return func(d readerDecision) (*time.Time, error) { return historyValue(ctx, tx, d.level, now) }, nil
}

// noHistory gives an account beginning to read the moment of the change: nobody was asked (the sign-in, an unlock).
func noHistory(ctx context.Context, tx pgx.Tx) (func(d readerDecision) (*time.Time, error), error) {
	now, err := txNow(ctx, tx)
	if err != nil {
		return nil, err
	}
	return func(readerDecision) (*time.Time, error) { return &now, nil }, nil
}
