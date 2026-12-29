// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// RightsOut is what an export of the rights of a team wiki reads beside its spaces (T-58, docs/export.md#rights-of-a-wiki):
// the accounts, the groups with their places, admins and members, the share links, and what the exporter manages. Whoever
// runs the server exports every right; a person in a request only those of what they manage; an agent none.
type RightsOut struct {
	Accounts []Account
	Groups   []GroupOut
	// Links counts the share links of each object that still live.
	Links map[string]int
	// Admin tells that the exporter administers the tenant: whoever runs the server, or an administrator.
	Admin bool
	// Manages tells whether the exporter manages an object with rights of its own (a top, a root of files, an object
	// with entries or a break of the inheritance); nil where whoever runs the server exports, who manages everything.
	Manages func(objectID string) bool
}

// GroupOut is a group as an export of rights names it: its parents by name, its admins and the persons in it directly
// (the admins among them) by account ID, the time it was archived, and whether the exporter administers it.
type GroupOut struct {
	ID, Name, Source, Description string
	Parents                       []string
	Admins, Members               []string
	Archived                      time.Time
	Managed                       bool
}

// RightsOut reads what an export of rights needs, for the request in ctx: everything for whoever runs the server (no
// account in ctx); for a person, the objects they manage and the groups they administer (every group for an
// administrator); an agent, a key and an app password are refused, as for every change of rights (ADR-36).
func (db *DB) RightsOut(ctx context.Context) (RightsOut, error) {
	var out RightsOut
	if err := noAgent(ctx); err != nil {
		return out, err
	}
	user, inRequest := account.From(ctx)
	var err error
	if out.Accounts, err = db.Accounts(ctx); err != nil {
		return out, err
	}
	administered := map[string]bool{}
	admin := !inRequest
	if inRequest {
		i := slices.IndexFunc(out.Accounts, func(a Account) bool { return a.ID == user.ID })
		if i < 0 {
			return out, ErrNoAccount
		}
		admin = out.Accounts[i].Admin
		groups, err := db.AdministeredGroups(ctx, user.ID)
		if err != nil {
			return out, err
		}
		for _, g := range groups {
			administered[g] = true
		}
		// The objects with rights of their own that this person manages, in one query (B-14); an administrator manages
		// every one that is not private (ADR-29).
		rows, err := db.pool.Query(ctx, `SELECT o.id FROM objects o WHERE `+alive+` AND NOT o.private
			AND (o.parent IS NULL OR NOT o.inherit OR EXISTS (SELECT 1 FROM grants g WHERE g.object = o.id))
			AND ($2 OR object_may(o.id, $1, 'manage'))`, user.ID, admin)
		if err != nil {
			return out, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return out, err
		}
		managed := map[string]bool{}
		for _, id := range ids {
			managed[id] = true
		}
		out.Manages = func(objectID string) bool { return managed[objectID] }
	}
	out.Admin = admin
	rows, err := db.pool.Query(ctx, `SELECT g.id, g.name, g.source, g.description, coalesce(g.archived, 'epoch'::timestamptz), g.archived IS NOT NULL,
			coalesce((SELECT array_agg(p.name ORDER BY lower(p.name), p.id) FROM group_groups x JOIN groups p ON p.id = x.grp WHERE x.member = g.id), '{}'),
			coalesce((SELECT array_agg(a.account ORDER BY a.account) FROM group_admins a WHERE a.grp = g.id), '{}'),
			coalesce((SELECT array_agg(m.account ORDER BY m.account) FROM group_members m WHERE m.grp = g.id), '{}')
		FROM groups g ORDER BY lower(g.name), g.source, g.id`)
	if err != nil {
		return out, err
	}
	out.Groups, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (GroupOut, error) {
		var g GroupOut
		var archived time.Time
		var isArchived bool
		err := row.Scan(&g.ID, &g.Name, &g.Source, &g.Description, &archived, &isArchived, &g.Parents, &g.Admins, &g.Members)
		if isArchived {
			g.Archived = archived
		}
		// Who is in a group goes out only where the exporter administers it.
		if g.Managed = admin || administered[g.ID]; !g.Managed {
			g.Admins, g.Members = nil, nil
		}
		return g, err
	})
	if err != nil {
		return out, err
	}
	rows, err = db.pool.Query(ctx, `SELECT object, count(*) FROM share_links WHERE expires IS NULL OR expires > now() GROUP BY object`)
	if err != nil {
		return out, err
	}
	out.Links = map[string]int{}
	err = func() error {
		defer rows.Close()
		for rows.Next() {
			var object string
			var n int
			if err := rows.Scan(&object, &n); err != nil {
				return err
			}
			out.Links[object] = n
		}
		return rows.Err()
	}()
	return out, err
}

// VersionOut is a version of a block as UnderDoc's own backup carries it (T-109).
type VersionOut struct {
	Block        string
	Body         *string
	Author       string
	OriginAuthor string
	At           time.Time
	Origin       string
	// Agent is whether an agent wrote it (ADR-33): a restore keeps the mark (migration 077).
	Agent bool
	// Open is the change of agents nobody checked yet whose head this version is (T-122), For by account ID.
	Open *OpenChange
}

// ProposalsOut returns the proposals of agents of the documents by object, oldest first (T-35, T-122), each proposal of a
// block with the place of the version it was made on in the history of its page as HistoryOut gives it. Only the
// command line asks, for the backup.
func (db *DB) ProposalsOut(ctx context.Context) (map[string][]ProposalOut, error) {
	if err := noAgent(ctx); err != nil {
		return nil, err
	}
	if _, inRequest := account.From(ctx); inRequest {
		return nil, ErrNotAllowed
	}
	rows, err := db.pool.Query(ctx, `SELECT p.object, p.op, p.block,
			CASE WHEN p.base IS NULL THEN NULL
				WHEN EXISTS (SELECT 1 FROM block_versions v WHERE v.version = p.base AND v.page = p.object)
				THEN (SELECT count(*) FROM block_versions v WHERE v.page = p.object AND v.version < p.base)::int ELSE -1 END,
			p.body, p.align, p.after, p.payload, p.author, p.wider, p.at, p.was
		FROM proposals p JOIN objects o ON o.id = p.object WHERE o.area = 'docs' ORDER BY p.id`)
	if err != nil {
		return nil, err
	}
	proposals := map[string][]ProposalOut{}
	var object string
	var p ProposalOut
	if _, err := pgx.ForEachRow(rows, []any{&object, &p.Op, &p.Block, &p.Base, &p.Body, &p.Align, &p.After, &p.Payload, &p.For, &p.Wider, &p.At, &p.Was}, func() error {
		proposals[object] = append(proposals[object], p)
		p = ProposalOut{}
		return nil
	}); err != nil {
		return nil, err
	}
	return proposals, nil
}

// HistoryOut returns every version of the blocks of the pages of the documents, by page, oldest first, and when each
// account began to read each object it reads from a moment on (read_since, T-67). Only the command line asks, for the
// backup: who runs it runs the server and reads everything.
func (db *DB) HistoryOut(ctx context.Context) (map[string][]VersionOut, []ReadSince, error) {
	if err := noAgent(ctx); err != nil {
		return nil, nil, err
	}
	if _, inRequest := account.From(ctx); inRequest {
		return nil, nil, ErrNotAllowed
	}
	rows, err := db.pool.Query(ctx, `SELECT v.page, v.version, v.block, v.body, v.author, v.origin_author, v.at, v.origin, v.agent
		FROM block_versions v JOIN objects o ON o.id = v.page WHERE o.area = 'docs' ORDER BY v.version`)
	if err != nil {
		return nil, nil, err
	}
	out := map[string][]VersionOut{}
	// place is where each version lies in the history of its page, for the open changes of agents.
	place := map[int64]int{}
	var page string
	var number int64
	var v VersionOut
	if _, err := pgx.ForEachRow(rows, []any{&page, &number, &v.Block, &v.Body, &v.Author, &v.OriginAuthor, &v.At, &v.Origin, &v.Agent}, func() error {
		place[number] = len(out[page])
		out[page] = append(out[page], v)
		v = VersionOut{}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	// The changes of agents nobody checked yet go on the version that is their head (T-122).
	rows, err = db.pool.Query(ctx, `SELECT c.page, c.base, c.head, c.follows, c.precedes, c.at, c.wider, c.author
		FROM ai_changes c JOIN objects o ON o.id = c.page WHERE o.area = 'docs'`)
	if err != nil {
		return nil, nil, err
	}
	var base *int64
	var head int64
	var c OpenChange
	if _, err := pgx.ForEachRow(rows, []any{&page, &base, &head, &c.Follows, &c.Precedes, &c.At, &c.Wider, &c.For}, func() error {
		at, ok := place[head]
		if !ok || at >= len(out[page]) {
			return nil
		}
		open := c
		if base != nil {
			b, ok := place[*base]
			if !ok {
				b = -1
			}
			open.Base = &b
		}
		out[page][at].Open = &open
		c = OpenChange{}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	rows, err = db.pool.Query(ctx, `SELECT a.login, r.object, r.since FROM read_since r JOIN accounts a ON a.id = r.account
		ORDER BY r.object, a.login`)
	if err != nil {
		return nil, nil, err
	}
	since, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReadSince, error) {
		var r ReadSince
		err := row.Scan(&r.Login, &r.Object, &r.Since)
		return r, err
	})
	return out, since, err
}
