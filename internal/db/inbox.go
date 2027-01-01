// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// The inbox of a person (T-97, T-36): their notices, the changes of agents to human documentation and to lists nobody
// checked, and the proposals of agents in reviewed places (T-35) they may decide. It is a person's own work list: only in their
// browser session, never for an agent, a key or an app password, and it names only what the person may read and change.

// inboxLimit is how many entries each list of the inbox shows; the counts say how many there are, not less.
const inboxLimit = 200

// InboxChange is one change of an agent to check: the page, the block, whom the agent works for and when. A list is one
// entry without a block, however many of its rows and fields have a hint: they are checked in the list.
type InboxChange struct {
	Page, Title, Block string
	By                 string
	At                 time.Time
	Deleted, Wider     bool
}

// InboxProposal is one proposal of an agent to decide, without its text: that shows on the page it changes.
type InboxProposal struct {
	ID                       int64
	Object, Title, Op, Block string
	By                       string
	At                       time.Time
	Older, Stale, Wider      bool
}

// InboxCounts are how many entries each list has, past what it shows.
type InboxCounts struct {
	Notices, Unread, ToCheck, Proposals int
}

// Inbox is what waits for a person.
type Inbox struct {
	Notices   []Notice
	ToCheck   []InboxChange
	Proposals []InboxProposal
	Counts    InboxCounts
}

// InboxOf returns the inbox of the viewer, newest first in each list. A list counts unless its kind is one of off: the
// kinds of modules that are off or hidden for the viewer (ADR-38), as in PagesToCheck.
func (db *DB) InboxOf(ctx context.Context, viewer string, off ...string) (Inbox, error) {
	if err := browserSession(ctx, viewer); err != nil {
		return Inbox{}, err
	}
	// What waits for review shows in every mode of a place: people check and decide also where only agents write (T-187).
	ctx = reviewing(ctx)
	var in Inbox
	var err error
	if in.Notices, in.Counts.Notices, in.Counts.Unread, err = db.inboxNotices(ctx, viewer); err != nil {
		return Inbox{}, err
	}
	if in.ToCheck, in.Counts.ToCheck, err = db.inboxToCheck(ctx, viewer, off); err != nil {
		return Inbox{}, err
	}
	if in.Proposals, in.Counts.Proposals, err = db.inboxProposals(ctx, viewer); err != nil {
		return Inbox{}, err
	}
	return in, nil
}

// noticeSeen is a notice of the viewer about a page they still see, or about none. A page in the trash is not seen: its
// notices are kept and show again once it is restored (B-67).
const noticeSeen = `n.account = $1 AND (n.page = '' OR EXISTS (SELECT 1 FROM objects o WHERE o.id = n.page AND ` + alive + ` AND ` + visible + `))`

func (db *DB) inboxNotices(ctx context.Context, viewer string) ([]Notice, int, int, error) {
	var total, unread int
	if err := db.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE n.read_at IS NULL) FROM notices n WHERE `+noticeSeen, viewer).
		Scan(&total, &unread); err != nil {
		return nil, 0, 0, err
	}
	notices, err := db.Notices(ctx, viewer, inboxLimit)
	return notices, total, unread, err
}

// NoticesOf returns the notices of the viewer, in their browser session only (T-97): an agent, a key or an app password
// gets no list.
func (db *DB) NoticesOf(ctx context.Context, viewer string, limit int) ([]Notice, error) {
	if err := browserSession(ctx, viewer); err != nil {
		return nil, err
	}
	return db.Notices(ctx, viewer, limit)
}

// ReadNotice marks a notice of the viewer as read, in their browser session.
func (db *DB) ReadNotice(ctx context.Context, id int64, viewer string) error {
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	tag, err := db.pool.Exec(ctx, "UPDATE notices SET read_at = coalesce(read_at, now()) WHERE id = $1 AND account = $2", id, viewer)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// changeToCheck is an open change of an agent the viewer may check: on a page they may change, of human documentation,
// or marked as written after reading narrower content (T-38), as AIChanges names them.
const changeToCheck = `o.kind = 'page' AND ` + alive + ` AND (o.page_kind = ANY($2) OR c.wider) AND object_may(o.id, $1, 'write')`

// listsToCheck names the lists the viewer may change that have an open hint on a row or field that is not in the trash
// (T-169), one line each with the newest hint of it, and how many such lists there are: in every kind of place, as the
// grid shows the hints.
const listsToCheck = `SELECT o.id, o.title, max(m.at), bool_or(m.wider), (array_agg(coalesce(a.name, m.author) ORDER BY m.at DESC))[1], count(*) OVER ()
	FROM objects o
	JOIN (SELECT list, at, wider, author FROM list_row_marks m WHERE ` + liveRowMark + `
		UNION ALL SELECT list, at, wider, author FROM list_field_marks m WHERE ` + liveFieldMark + `) m ON m.list = o.id
	LEFT JOIN accounts a ON a.id = m.author
	WHERE o.kind = $2 AND NOT o.kind = ANY($3) AND ` + alive + ` AND object_may(o.id, $1, 'write')
	GROUP BY o.id, o.title ORDER BY max(m.at) DESC, o.id LIMIT $4`

func (db *DB) inboxLists(ctx context.Context, viewer string, off []string) ([]InboxChange, int, error) {
	rows, err := db.pool.Query(ctx, listsToCheck, viewer, KindList, append([]string{}, off...), inboxLimit)
	if err != nil {
		return nil, 0, err
	}
	total := 0
	lists, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (InboxChange, error) {
		var c InboxChange
		err := row.Scan(&c.Page, &c.Title, &c.At, &c.Wider, &c.By, &total)
		return c, err
	})
	return lists, total, err
}

func (db *DB) inboxToCheck(ctx context.Context, viewer string, off []string) ([]InboxChange, int, error) {
	var total int
	if err := db.pool.QueryRow(ctx, `SELECT count(*) FROM ai_changes c JOIN objects o ON o.id = c.page WHERE `+changeToCheck,
		viewer, pagekind.PeopleKinds).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title FROM objects o JOIN ai_changes c ON c.page = o.id WHERE `+changeToCheck+`
		GROUP BY o.id, o.title ORDER BY max(c.at) DESC, o.id LIMIT $3`, viewer, pagekind.PeopleKinds, inboxLimit)
	if err != nil {
		return nil, 0, err
	}
	pages, err := pgx.CollectRows(rows, idAndTitle)
	if err != nil {
		return nil, 0, err
	}
	out := []InboxChange{}
	for _, p := range pages {
		changes, err := db.AIChanges(ctx, p.id, viewer)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		for _, c := range changes {
			out = append(out, InboxChange{Page: p.id, Title: p.title, Block: c.Block, By: c.By, At: c.At, Deleted: c.Deleted, Wider: c.Wider})
		}
		if len(out) >= inboxLimit {
			break
		}
	}
	lists, listCount, err := db.inboxLists(ctx, viewer, off)
	if err != nil {
		return nil, 0, err
	}
	out, total = append(out, lists...), total+listCount
	sortNewest(out, func(c InboxChange) time.Time { return c.At })
	if len(out) > inboxLimit {
		out = out[:inboxLimit]
	}
	return out, total, nil
}

// proposalToDecide is a proposal the viewer may decide: of an object they may change, or for a new page in a place they
// may create in.
const proposalToDecide = `` + alive + ` AND (NOT ` + placeOps + ` AND object_may(o.id, $1, 'write') OR ` + placeOps + ` AND object_may(o.id, $1, 'create'))
	AND (p.op <> 'restore' OR ` + restoreShown + `)`

// restoreShown is when a proposal of a restore (p.block: what comes back) shows to the viewer $1, as describeMoved
// decides it: in their trash, or back or gone for good (stale), never what lies in the trash of another.
const restoreShown = `(NOT EXISTS (SELECT 1 FROM objects t WHERE t.id = p.block) OR EXISTS (SELECT 1 FROM objects t WHERE t.id = p.block
	AND object_may(t.id, $1, 'read') AND (t.deleted_at IS NULL OR t.owner = $1 OR t.deleted_by = $1)))`

func (db *DB) inboxProposals(ctx context.Context, viewer string) ([]InboxProposal, int, error) {
	var total int
	if err := db.pool.QueryRow(ctx, `SELECT count(*) FROM proposals p JOIN objects o ON o.id = p.object WHERE `+proposalToDecide, viewer).
		Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title FROM proposals p JOIN objects o ON o.id = p.object WHERE `+proposalToDecide+`
		GROUP BY o.id, o.title ORDER BY max(p.at) DESC, o.id LIMIT $2`, viewer, inboxLimit)
	if err != nil {
		return nil, 0, err
	}
	objects, err := pgx.CollectRows(rows, idAndTitle)
	if err != nil {
		return nil, 0, err
	}
	out := []InboxProposal{}
	for _, o := range objects {
		// Proposals decides again what the viewer sees of each, the horizon included (T-67).
		found, err := db.Proposals(ctx, o.id, viewer)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		for _, p := range found {
			out = append(out, InboxProposal{ID: p.ID, Object: o.id, Title: o.title, Op: p.Op, Block: p.Block, By: p.By, At: p.At,
				Older: p.Older, Stale: p.Stale, Wider: p.Wider})
		}
		if len(out) >= inboxLimit {
			break
		}
	}
	sortNewest(out, func(p InboxProposal) time.Time { return p.At })
	if len(out) > inboxLimit {
		out = out[:inboxLimit]
	}
	return out, total, nil
}

type titled struct{ id, title string }

func idAndTitle(r pgx.CollectableRow) (titled, error) {
	var t titled
	err := r.Scan(&t.id, &t.title)
	return t, err
}

// sortNewest orders entries newest first, keeping the order of those of the same time.
func sortNewest[T any](entries []T, at func(T) time.Time) {
	slices.SortStableFunc(entries, func(a, b T) int { return at(b).Compare(at(a)) })
}
