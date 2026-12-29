// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Who reads what an agent writes (T-38). An agent cannot be kept from writing what it read where more people read it; it
// is made visible instead: the agent learns the readers of a target before and after it writes, its reads are kept for a
// while, and a write to where more people read than read what it read carries a mark until a person checks it.

// DefaultAgentReadHours is how long a read of an agent counts as what it may carry into its next write, unless its person
// sets another time: the token context of an agent, which UnderDoc does not see, taken as one working day (T-38, B-7).
const DefaultAgentReadHours = 12

// MaxAgentReadHours is the longest a person sets it to.
const MaxAgentReadHours = 168

// ErrReadHours is a time for the reads of agents out of 1 to MaxAgentReadHours hours.
var ErrReadHours = fmt.Errorf("the reads of agents count for 1 to %d hours", MaxAgentReadHours)

// Readers is who may read an object.
type Readers struct {
	// IDs are the accounts that may read it, links they took included.
	IDs []string
	// Everyone tells that every person of the tenant may read it: every account that is no service account and not
	// locked (B-8).
	Everyone bool
	// Private tells that it lies in private notes: only its owner reads it.
	Private bool
	// Links counts the live links that show it to anyone who has one (all but upload), on it or above it.
	Links int
	// Groups are the groups an entry of read on it or above it allows, with how many of their persons read it.
	Groups []GroupReaders
	// Others counts the readers in none of Groups.
	Others int
}

// GroupReaders is a group that reads an object, by name, with how many of its persons do.
type GroupReaders struct {
	Name  string
	Count int
}

// ReadersOf returns who may read an object.
func (db *DB) ReadersOf(ctx context.Context, objectID string) (Readers, error) {
	var r Readers
	err := db.pool.QueryRow(ctx, `WITH r AS MATERIALIZED (SELECT object_readers($1) AS ids) SELECT r.ids, `+everyonePersons+`,
			(WITH RECURSIVE up AS (
				SELECT id, parent, 0 AS depth FROM objects WHERE id = $1
				UNION ALL SELECT o.id, o.parent, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent WHERE up.depth < 200
			) SELECT count(*) FROM share_links l JOIN up ON up.id = l.object
			  WHERE l.mode <> 'upload' AND (l.expires IS NULL OR l.expires > now())
			    AND (object_decide(l.object, l.created_by, 'share', false, false)).allowed) FROM r`, objectID).Scan(&r.IDs, &r.Everyone, &r.Links)
	if err != nil {
		return Readers{}, err
	}
	r.IDs = nonNil(r.IDs)
	if r.Private, err = isPrivate(ctx, db.pool, objectID); err != nil {
		return Readers{}, err
	}
	covered := map[string]bool{}
	reads := make(map[string]bool, len(r.IDs))
	for _, id := range r.IDs {
		reads[id] = true
	}
	// The members of each group, narrowed to the readers here in Go: in SQL every member against every reader took 0.1 s
	// at 5000 accounts (B-14). Where an entry of the group holds for subgroups, the members of the groups inside it at any
	// depth count as its own (T-69), as object_readers lets them read: down to an archived group, not through it.
	rows, err := db.pool.Query(ctx, `WITH RECURSIVE up AS (
			SELECT id, parent, 0 AS depth FROM objects WHERE id = $1
			UNION ALL SELECT o.id, o.parent, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent WHERE up.depth < 200
		), tops AS (
			SELECT g.id, bool_or(gr.subgroups) AS sub FROM grants gr JOIN up ON up.id = gr.object JOIN groups g ON g.id = gr.who
			WHERE gr.kind = 'group' AND gr.action = 'read' AND gr.value = 'allow' AND g.archived IS NULL GROUP BY g.id
		), below AS (
			SELECT id AS top, id AS grp FROM tops
			UNION SELECT b.top, gg.member FROM below b JOIN tops t ON t.id = b.top AND t.sub
				JOIN group_groups gg ON gg.grp = b.grp JOIN groups m ON m.id = gg.member AND m.archived IS NULL
		) SELECT g.name, (SELECT coalesce(array_agg(DISTINCT x.id), '{}') FROM (
				SELECT a.id FROM below b JOIN groups s ON s.id = b.grp AND s.source = 'synced' JOIN accounts a ON s.name = ANY (a.groups)
				WHERE b.top = g.id
				UNION ALL SELECT m.account FROM below b JOIN groups s ON s.id = b.grp AND s.source = 'local'
				JOIN group_members m ON m.grp = s.id WHERE b.top = g.id) x)
		FROM groups g WHERE g.id IN (SELECT id FROM tops) ORDER BY g.name`, objectID)
	if err != nil {
		return Readers{}, err
	}
	var name string
	var members []string
	if _, err := pgx.ForEachRow(rows, []any{&name, &members}, func() error {
		count := 0
		for _, m := range members {
			if reads[m] {
				covered[m] = true
				count++
			}
		}
		if count > 0 {
			r.Groups = append(r.Groups, GroupReaders{Name: name, Count: count})
		}
		return nil
	}); err != nil {
		return Readers{}, err
	}
	slices.SortStableFunc(r.Groups, func(a, b GroupReaders) int { return b.Count - a.Count })
	for _, id := range r.IDs {
		if !covered[id] {
			r.Others++
		}
	}
	return r, nil
}

// maxReadersLine is about how long the line of readers is at most.
const maxReadersLine = 60

// Line says the readers in one short line for an agent (T-38): "readers: only you", "readers: everyone", or the groups
// with how many of their persons read, the others, and the links that show it, never names of persons.
func (r Readers) Line(viewer string) string {
	switch {
	case len(r.IDs) == 1 && r.IDs[0] == viewer && r.Links == 0:
		return "readers: only you"
	case r.Everyone && r.Links == 0:
		return "readers: everyone"
	}
	var parts []string
	if r.Everyone {
		parts = append(parts, "everyone")
	} else {
		for _, g := range r.Groups {
			parts = append(parts, fmt.Sprintf("%s (%d)", g.Name, g.Count))
		}
		if r.Others > 0 {
			word := "persons"
			if r.Others == 1 {
				word = "person"
			}
			if len(r.Groups) == 0 {
				parts = append(parts, fmt.Sprintf("%d %s", r.Others, word))
			} else {
				parts = append(parts, fmt.Sprintf("%d more %s", r.Others, word))
			}
		}
		if len(parts) == 0 {
			parts = append(parts, "nobody")
		}
	}
	if r.Links > 0 {
		word := "public links"
		if r.Links == 1 {
			word = "public link"
		}
		parts = append(parts, fmt.Sprintf("%d %s", r.Links, word))
	}
	line := "readers: " + strings.Join(parts, ", ")
	if utf8.RuneCountInString(line) <= maxReadersLine {
		return line
	}
	// Too long: the first groups, then how many more, the links always.
	tail := ""
	if r.Links > 0 {
		tail = ", " + parts[len(parts)-1]
		parts = parts[:len(parts)-1]
	}
	for n := len(parts) - 1; n >= 1; n-- {
		short := "readers: " + strings.Join(parts[:n], ", ") + fmt.Sprintf(", +%d more", len(parts)-n) + tail
		if utf8.RuneCountInString(short) <= maxReadersLine || n == 1 {
			return short
		}
	}
	return line
}

// SameReaders tells whether two sets of readers are the same accounts, with or without links that show to anyone.
func SameReaders(a, b Readers) bool {
	return slices.Equal(a.IDs, b.IDs) && (a.Links > 0) == (b.Links > 0)
}

// Wider tells whether more may read target than may read source: an account reads target that does not read source, or a
// live link shows target and none shows source.
func Wider(target, source Readers) bool {
	if target.Links > 0 && source.Links == 0 {
		return true
	}
	for _, id := range target.IDs {
		if !slices.Contains(source.IDs, id) {
			return true
		}
	}
	return false
}

// everyonePersons is the SQL that tells whether the list r.ids holds every person of the tenant (B-8): every account
// that is no service account and not locked, and at least one. The list names each account that is not locked once
// (object_readers), so the persons in it are its length less the service accounts in it, and only the few service
// accounts are looked for in the list, never every account against every entry of it, which took up to 0.8 s per object
// at 5000 accounts where the planner did not hash (B-14).
const everyonePersons = `(SELECT count(*) > 0 AND count(*) = cardinality(r.ids)
		- (SELECT count(*) FROM accounts b WHERE b.service AND b.locked IS NULL AND b.id = ANY (r.ids))
	FROM accounts a WHERE a.locked IS NULL AND NOT a.service)`

// noteReadSQL keeps reads of objects ($2) by agents of an account ($1), as NoteAgentRead runs it.
// The readers of each object are
// decided once (MATERIALIZED): inlined, every use of r.ids would decide them again, for every account. The list is kept
// where not every person reads it, and also where every person does and a service account reads it too (B-8, review by
// the team server): every person says nothing about service accounts, so a write is compared with those by the list.
const noteReadSQL = `WITH r AS MATERIALIZED (
				SELECT o.id, object_readers(o.id) AS ids, object_public(o.id) AS links FROM objects o WHERE o.id = ANY ($2::text[])
			), h AS (
				SELECT r.id, r.ids, r.links, ` + everyonePersons + ` AS everyone, reader_hash(r.ids) AS hash,
					EXISTS (SELECT 1 FROM accounts a WHERE a.service AND a.id = ANY (r.ids)) AS service FROM r
			), sets AS (
				INSERT INTO reader_sets (hash, readers) SELECT DISTINCT ON (hash) hash, ids FROM h WHERE NOT everyone OR service
				ON CONFLICT (tenant, hash) DO UPDATE SET hash = EXCLUDED.hash
				RETURNING hash
			) INSERT INTO agent_reads (account, object, everyone, readers_count, readers_hash, links)
			SELECT $1, h.id, h.everyone, cardinality(h.ids), (SELECT s.hash FROM sets s WHERE s.hash = h.hash AND (NOT h.everyone OR h.service)), h.links FROM h
			ON CONFLICT (tenant, account, object) DO UPDATE SET at = now(), everyone = EXCLUDED.everyone,
				readers_count = EXCLUDED.readers_count, readers_hash = EXCLUDED.readers_hash, links = EXCLUDED.links`

// readsAgainstSQL compares the reads of the window of an account ($1, default hours $4) with a target: its readers ($2),
// whether a link shows it ($3), whether every person reads it ($5). A read every person read is compared by the service
// accounts of the target only: with its list where it kept one, else no service account read it (B-8). With a blob ($6,
// else empty), only the reads that held it count (T-40, readOfBlob).
var readsAgainstSQL = `WITH r AS (
			SELECT everyone, readers_hash, links, at FROM agent_reads a WHERE account = $1
			  AND at >= now() - make_interval(hours => coalesce((SELECT agent_read_hours FROM accounts WHERE id = $1), $4))
			  AND ($6 = '' OR ` + readOfBlob6 + `)
		), lists AS (
			SELECT readers_hash AS hash, everyone, max(at) AS at FROM r WHERE readers_hash IS NOT NULL GROUP BY readers_hash, everyone
		), bare AS (
			SELECT max(at) AS at FROM r WHERE readers_hash IS NULL
		), t AS (
			SELECT a.id, a.first_seen, a.unlocked, a.service FROM unnest($2::text[]) x(id) JOIN accounts a ON a.id = x.id
		) SELECT EXISTS (SELECT 1 FROM r),
			EXISTS (SELECT 1 FROM r WHERE links <> $3 OR everyone <> $5 OR readers_hash <> reader_hash($2::text[])
				OR readers_hash IS NULL AND EXISTS (SELECT 1 FROM t WHERE t.service)),
			EXISTS (SELECT 1 FROM r WHERE $3 AND NOT links)
			OR EXISTS (SELECT 1 FROM lists l JOIN reader_sets s ON s.hash = l.hash
				CROSS JOIN LATERAL (SELECT 1 FROM (
					SELECT t.id FROM t WHERE (t.service OR NOT l.everyone) AND t.first_seen <= l.at AND coalesce(t.unlocked, '-infinity') <= l.at
					EXCEPT SELECT unnest(s.readers)) out LIMIT 1) wider)
			OR EXISTS (SELECT 1 FROM bare b JOIN t ON t.service AND t.first_seen <= b.at AND coalesce(t.unlocked, '-infinity') <= b.at)`

// NoteAgentRead keeps that an agent of the account read objects through MCP, now, with who may read each of them at this
// moment (T-38, B-7): a later write is compared with that, also once the object went to the trash or is gone. A read
// keeps whether every person reads it and otherwise the hash of its list of readers; each list is kept once per tenant
// (B-8).
func (db *DB) NoteAgentRead(ctx context.Context, accountID string, objects ...string) error {
	if len(objects) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM agent_reads WHERE account = $1
			AND at < now() - make_interval(hours => coalesce((SELECT agent_read_hours FROM accounts WHERE id = $1), $2))`,
			accountID, DefaultAgentReadHours); err != nil {
			return err
		}
		// The list of a read is taken into reader_sets, or its row there touched: a list that no read needs any more and
		// that ExpireAgentReads takes away at this moment is taken again, not lost under the read.
		_, err := tx.Exec(ctx, noteReadSQL, accountID, objects)
		return err
	})
}

// ReadsAgainst compares what agents of the account read within its window with the readers of a target (B-7), in one
// query over every read: whether there are any, whether one had other readers than the target, and whether the target
// is wider than one of them: a live link shows the target and showed none of it, or a person reads the target who did not
// read it. A read every person read is as wide as any target; an account that came in or was unlocked after a read does
// not count against it (B-8). The lists of the reads are compared once each, by a set difference (hashed), not once per read.
func (db *DB) ReadsAgainst(ctx context.Context, accountID string, target Readers) (some, differ, wider bool, err error) {
	return db.readsAgainst(ctx, accountID, target, "")
}

// ReadsAgainstBlob is ReadsAgainst over the reads of files that hold a blob only (T-40): whether an upload of that
// content goes to where more may read it than read what the agent read.
func (db *DB) ReadsAgainstBlob(ctx context.Context, accountID string, target Readers, blob string) (wider bool, err error) {
	_, _, wider, err = db.readsAgainst(ctx, accountID, target, blob)
	return wider, err
}

func (db *DB) readsAgainst(ctx context.Context, accountID string, target Readers, blob string) (some, differ, wider bool, err error) {
	err = db.pool.QueryRow(ctx, readsAgainstSQL,
		accountID, nonNil(target.IDs), target.Links > 0, DefaultAgentReadHours, target.Everyone, blob).Scan(&some, &differ, &wider)
	return some, differ, wider, err
}

// readOfBlob tells whether a read a (of agent_reads) held a blob: the version of its file that was the current one when
// the agent read it, or an attachment its page had then (review by the team server, 2026-12-14). a.at is the last read of
// the object, so a version current only at an earlier read does not count (B-12, docs/rights.md). Older versions of a file
// do not count: the agent did not read them, and comparing with them would tell whether hidden versions hold a content
// (a hash oracle). readOfBlob2 names the blob $2, readOfBlob6 $6.
const readOfBlob = `(EXISTS (SELECT 1 FROM file_versions v WHERE v.file = a.object AND v.blob = $B
		AND v.number = (SELECT max(w.number) FROM file_versions w WHERE w.file = a.object AND w.at <= a.at))
	OR EXISTS (SELECT 1 FROM attachments t WHERE t.page = a.object AND t.blob = $B AND t.at <= a.at))`

var (
	readOfBlob2 = strings.ReplaceAll(readOfBlob, "$B", "$2")
	readOfBlob6 = strings.ReplaceAll(readOfBlob, "$B", "$6")
)

// ReadBlob tells whether agents of the account read a blob within its window (T-40), in a file or as an attachment of a
// page: only then is an upload of that content compared with readers at all.
func (db *DB) ReadBlob(ctx context.Context, accountID, blob string) (bool, error) {
	var read bool
	err := db.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent_reads a WHERE a.account = $1 AND `+readOfBlob2+`
		  AND a.at >= now() - make_interval(hours => coalesce((SELECT agent_read_hours FROM accounts WHERE id = $1), $3)))`,
		accountID, blob, DefaultAgentReadHours).Scan(&read)
	return read, err
}

// ExpireAgentReads takes away the reads of agents older than the window of their account, and the lists of readers no
// read needs any more (B-8): the reads outlive their objects on purpose (B-7), so they go here, after the window.
func (db *DB) ExpireAgentReads(ctx context.Context) error {
	if _, err := db.pool.Exec(ctx, `DELETE FROM agent_reads r USING accounts a
		WHERE a.id = r.account AND r.at < now() - make_interval(hours => a.agent_read_hours)`); err != nil {
		return err
	}
	// A list a read is being kept with at this moment is locked by it and stays. One kept by a read that committed after
	// this statement began (and before it came to the list) makes the deletion fail on the read's reference (23503): the
	// list is needed again, so this round leaves the lists alone and the next one takes the others (B-8, review by the
	// team server).
	_, err := db.pool.Exec(ctx, `DELETE FROM reader_sets WHERE hash IN (
		SELECT s.hash FROM reader_sets s WHERE NOT EXISTS (SELECT 1 FROM agent_reads r WHERE r.readers_hash = s.hash)
		FOR UPDATE SKIP LOCKED)`)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return nil
	}
	return err
}

// AgentReadHours returns how long the reads of the account's agents count.
func (db *DB) AgentReadHours(ctx context.Context, accountID string) (int, error) {
	var hours int
	err := db.pool.QueryRow(ctx, "SELECT agent_read_hours FROM accounts WHERE id = $1", accountID).Scan(&hours)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultAgentReadHours, nil
	}
	return hours, err
}

// SetAgentReadHours sets how long the reads of the account's agents count (B-7): the person, in the browser.
func (db *DB) SetAgentReadHours(ctx context.Context, accountID string, hours int) error {
	if err := browserSession(ctx, accountID); err != nil {
		return err
	}
	if hours < 1 || hours > MaxAgentReadHours {
		return ErrReadHours
	}
	_, err := db.pool.Exec(ctx, "UPDATE accounts SET agent_read_hours = $2 WHERE id = $1", accountID, hours)
	return err
}

// AgentMarkOn tells whether a write of an agent to an object is marked when it read narrower content before (T-38): as the
// space it lies in says, or by default off on an instance with one person and on otherwise.
func (db *DB) AgentMarkOn(ctx context.Context, objectID string) (bool, error) {
	var set *bool
	var persons int
	err := db.pool.QueryRow(ctx, `SELECT (WITH RECURSIVE up AS (
				SELECT id, parent, agent_mark, 0 AS depth FROM objects WHERE id = $1
				UNION ALL SELECT o.id, o.parent, o.agent_mark, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent WHERE up.depth < 200
			) SELECT agent_mark FROM up WHERE parent IS NULL),
			(SELECT count(*) FROM accounts WHERE NOT service)`, objectID).Scan(&set, &persons)
	if err != nil {
		return false, err
	}
	if set != nil {
		return *set, nil
	}
	return persons > 1, nil
}

// SetAgentMark sets the mark of a space (T-38): on, off, or nil for the default of the instance. Whoever manages the
// space, in the browser.
func (db *DB) SetAgentMark(ctx context.Context, spaceID string, actor Actor, mark *bool) error {
	if err := browserSession(ctx, actor.ID); err != nil {
		return err
	}
	o, err := db.forRights(ctx, spaceID, actor)
	if err != nil {
		return err
	}
	if o.Parent != "" || o.Kind != KindCollection {
		return ErrPlace
	}
	_, err = db.pool.Exec(ctx, "UPDATE objects SET agent_mark = $2 WHERE id = $1", o.ID, mark)
	return err
}

type widerKey struct{}

// WithWider marks the writes of a request as those of an agent that read narrower content before (T-38): its changes
// carry the mark in the hint of changes by agents, on every kind of page, until a person checks them.
func WithWider(ctx context.Context) context.Context { return context.WithValue(ctx, widerKey{}, true) }

func requestWider(ctx context.Context) bool {
	v, _ := ctx.Value(widerKey{}).(bool)
	return v
}

// BlockAuthor is who wrote a version of a block: the account and its name, the person an agent worked for included.
type BlockAuthor struct {
	Block, Account, Name string
}

// BlockAuthors returns, for each block of a page in the order of the page, everyone who wrote any of its versions, not
// only the last (B-7): text of someone else stays in a block when its owner changes a word of it.
func (db *DB) BlockAuthors(ctx context.Context, pageID string) ([]BlockAuthor, error) {
	// A version from the history of an imported wiki was written by its author there, not by whoever imported it
	// (T-109): no account, its name with " (imported)".
	rows, err := db.pool.Query(ctx, `SELECT b.id, CASE WHEN v.origin_author <> '' THEN '' ELSE v.author END,
			CASE WHEN v.origin_author <> '' THEN v.origin_author || ' (imported)' ELSE coalesce(a.name, v.author, '') END
		FROM blocks b JOIN LATERAL (SELECT author, origin_author, min(version) AS first FROM block_versions
			WHERE page = b.page AND block = b.id AND author <> '' GROUP BY author, origin_author) v ON true
		LEFT JOIN accounts a ON a.id = v.author WHERE b.page = $1 ORDER BY b.position, v.first`, pageID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (BlockAuthor, error) {
		var a BlockAuthor
		err := row.Scan(&a.Block, &a.Account, &a.Name)
		return a, err
	})
}

// AgentMarkOf returns how a space sets the mark (T-38): "on", "off" or "default", what the default of the instance is,
// and whether it is on.
func (db *DB) AgentMarkOf(ctx context.Context, spaceID string) (string, bool, bool, error) {
	var set *bool
	var persons int
	if err := db.pool.QueryRow(ctx, "SELECT agent_mark, (SELECT count(*) FROM accounts WHERE NOT service) FROM objects WHERE id = $1",
		spaceID).Scan(&set, &persons); err != nil {
		return "", false, false, err
	}
	def := persons > 1
	switch {
	case set == nil:
		return "default", def, def, nil
	case *set:
		return "on", def, true, nil
	}
	return "off", def, false, nil
}
