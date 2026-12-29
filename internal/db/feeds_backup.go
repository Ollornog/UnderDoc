// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/id"
)

// FeedOut is a subscription in UnderDoc's own backup (T-120, ADR-40): whose it is (Account here, Login in the file), the
// address, the title the person gave, the entries the source holds and which of them the person read. Only the command
// line writes it.
type FeedOut struct {
	Account string `json:"-"` // the account here: of FeedsOut, or as the restore resolved Login
	Login   string `json:"login"`
	URL     string `json:"url"`
	Title   string `json:"title,omitempty"`
	// FeedTitle and Site are what the feed said of itself at its last fetch.
	FeedTitle string         `json:"feed_title,omitempty"`
	Site      string         `json:"site,omitempty"`
	Entries   []FeedEntryOut `json:"entries,omitempty"`
}

// FeedEntryOut is an entry of a source in the backup, with whether the person of the subscription read it.
type FeedEntryOut struct {
	ID        string     `json:"id"`
	Title     string     `json:"title,omitempty"`
	Link      string     `json:"link,omitempty"`
	Summary   string     `json:"summary,omitempty"`
	Published *time.Time `json:"published,omitempty"`
	Seen      time.Time  `json:"seen"`
	Read      bool       `json:"read,omitempty"`
}

// FeedsOut returns every subscription of the tenant with its entries, for the backup of the command line; by account
// and address.
func (db *DB) FeedsOut(ctx context.Context) ([]FeedOut, error) {
	rows, err := db.pool.Query(ctx, `SELECT s.id, s.account, a.login, f.id, f.url, s.title, f.title, f.site FROM feed_subscriptions s
		JOIN feed_sources f ON f.id = s.source JOIN accounts a ON a.id = s.account ORDER BY a.login, f.url`)
	if err != nil {
		return nil, err
	}
	type sub struct {
		id, source string
		out        FeedOut
	}
	subs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sub, error) {
		var s sub
		err := row.Scan(&s.id, &s.out.Account, &s.out.Login, &s.source, &s.out.URL, &s.out.Title, &s.out.FeedTitle, &s.out.Site)
		return s, err
	})
	if err != nil {
		return nil, err
	}
	out := make([]FeedOut, 0, len(subs))
	for _, s := range subs {
		rows, err := db.pool.Query(ctx, `SELECT e.entry, e.title, e.link, e.summary, e.published, e.seen,
				EXISTS (SELECT 1 FROM feed_reads r WHERE r.subscription = $2 AND r.entry = e.entry)
			FROM feed_entries e WHERE e.source = $1 ORDER BY coalesce(e.published, e.seen) DESC, e.entry`, s.source, s.id)
		if err != nil {
			return nil, err
		}
		s.out.Entries, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (FeedEntryOut, error) {
			var e FeedEntryOut
			err := row.Scan(&e.ID, &e.Title, &e.Link, &e.Summary, &e.Published, &e.Seen, &e.Read)
			return e, err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, s.out)
	}
	return out, nil
}

// importFeeds brings the subscriptions of a backup back in the transaction of the import (ImportSet.Feeds), each to the
// account in Account, with the entries and what was read. A subscription the account has already stays and gets the
// entries it lacks and the reads. The sources are due at once.
func importFeeds(ctx context.Context, tx pgx.Tx, feeds []FeedOut) (int, error) {
	n := 0
	for _, f := range feeds {
		if f.Account == "" {
			continue
		}
		var source string
		if err := tx.QueryRow(ctx, `INSERT INTO feed_sources (id, url, title, site) VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant, url) DO UPDATE SET title = CASE WHEN feed_sources.title = '' THEN EXCLUDED.title ELSE feed_sources.title END,
				site = CASE WHEN feed_sources.site = '' THEN EXCLUDED.site ELSE feed_sources.site END
			RETURNING id`, id.New(), f.URL, f.FeedTitle, f.Site).Scan(&source); err != nil {
			return n, err
		}
		var subscription string
		if err := tx.QueryRow(ctx, `INSERT INTO feed_subscriptions (id, account, source, title) VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant, account, source) DO UPDATE SET title = feed_subscriptions.title RETURNING id`,
			id.New(), f.Account, source, f.Title).Scan(&subscription); err != nil {
			return n, err
		}
		for i, e := range f.Entries {
			if i >= MaxFeedEntriesKept {
				break
			}
			if _, err := tx.Exec(ctx, `INSERT INTO feed_entries (source, entry, title, link, summary, published, seen)
				VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`,
				source, e.ID, e.Title, e.Link, e.Summary, e.Published, e.Seen); err != nil {
				return n, err
			}
			if e.Read {
				if _, err := tx.Exec(ctx, `INSERT INTO feed_reads (subscription, source, entry) VALUES ($1, $2, $3)
					ON CONFLICT DO NOTHING`, subscription, source, e.ID); err != nil {
					return n, err
				}
			}
		}
		n++
	}
	return n, nil
}
