// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/id"
)

// Feeds of the module News (M-26, T-120, ADR-40, migration 114). A subscription belongs to its person alone; the source
// behind it is fetched once for the tenant, for all who subscribe to its address. Nothing here fetches: package feeds
// does, and hands what it read to StoreFeed.

// LogFeeds is the action of the log for what the server fetched for the tenant: the host and the count, no address and
// nothing of the content (ADR-40).
const LogFeeds = "feeds"

// The limits of feeds in the database.
const (
	MaxFeedsPerAccount = 200 // subscriptions of one person
	MaxFeedEntriesKept = 500 // entries of one source; the oldest go first
)

// ErrFeedLimit is a person at MaxFeedsPerAccount.
var ErrFeedLimit = errors.New("you subscribe to the most feeds there may be: unsubscribe from one first")

// FeedSource is an address the server fetches.
type FeedSource struct {
	ID, URL, Title, Site, ETag, LastModified, Problem string
	Due                                               time.Time
	Failures                                          int
	Fetched                                           time.Time // zero: never fetched
}

// FeedSubscription is a subscription of a person, as they see it.
type FeedSubscription struct {
	ID      string    `json:"id"`
	URL     string    `json:"url"`
	Title   string    `json:"title"` // the title the person gave, else that of the feed, else the address
	Site    string    `json:"site"`
	Problem string    `json:"problem,omitempty"`
	Fetched time.Time `json:"fetched"`
	Unread  int       `json:"unread"`
	Created time.Time `json:"created"`
}

// FeedEntry is an entry as a person sees it.
type FeedEntry struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Link      string    `json:"link,omitempty"`
	Summary   string    `json:"summary,omitempty"`
	Published time.Time `json:"published"` // the date of the feed, else when the server first saw it
	Read      bool      `json:"read"`
}

// FeedItem is an entry as the server read it, for StoreFeed.
type FeedItem struct {
	ID, Title, Link, Summary string
	Published                time.Time
}

const subscriptionColumns = `s.id, f.url, coalesce(nullif(s.title, ''), nullif(f.title, ''), f.url), f.site, f.problem,
	coalesce(f.fetched, 'epoch'), s.created,
	(SELECT count(*) FROM feed_entries e WHERE e.source = f.id AND NOT EXISTS
		(SELECT 1 FROM feed_reads r WHERE r.subscription = s.id AND r.entry = e.entry))`

func scanSubscription(row pgx.Row) (FeedSubscription, error) {
	var s FeedSubscription
	err := row.Scan(&s.ID, &s.URL, &s.Title, &s.Site, &s.Problem, &s.Fetched, &s.Created, &s.Unread)
	if s.Fetched.Equal(time.Unix(0, 0)) {
		s.Fetched = time.Time{}
	}
	return s, err
}

// Subscribe subscribes the person to the feed at url, which the caller checked (feeds.CheckFeedURL), and returns the
// subscription; one that exists already is returned as it is. The source is due at once.
func (db *DB) Subscribe(ctx context.Context, accountID, url, title string) (FeedSubscription, error) {
	var out FeedSubscription
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM feed_subscriptions WHERE account = $1`, accountID).Scan(&n); err != nil {
			return err
		}
		var source string
		if err := tx.QueryRow(ctx, `INSERT INTO feed_sources (id, url) VALUES ($1, $2)
			ON CONFLICT (tenant, url) DO UPDATE SET url = EXCLUDED.url RETURNING id`, id.New(), url).Scan(&source); err != nil {
			return err
		}
		var subscription string
		err := tx.QueryRow(ctx, `SELECT id FROM feed_subscriptions WHERE account = $1 AND source = $2`, accountID, source).Scan(&subscription)
		if errors.Is(err, pgx.ErrNoRows) {
			if n >= MaxFeedsPerAccount {
				return ErrFeedLimit
			}
			subscription = id.New()
			_, err = tx.Exec(ctx, `INSERT INTO feed_subscriptions (id, account, source, title) VALUES ($1, $2, $3, $4)`,
				subscription, accountID, source, title)
		}
		if err != nil {
			return err
		}
		out, err = scanSubscription(tx.QueryRow(ctx, `SELECT `+subscriptionColumns+`
			FROM feed_subscriptions s JOIN feed_sources f ON f.id = s.source WHERE s.id = $1`, subscription))
		return err
	})
	return out, err
}

// Subscriptions returns the subscriptions of the person, by title.
func (db *DB) Subscriptions(ctx context.Context, accountID string) ([]FeedSubscription, error) {
	rows, err := db.pool.Query(ctx, `SELECT `+subscriptionColumns+`
		FROM feed_subscriptions s JOIN feed_sources f ON f.id = s.source WHERE s.account = $1
		ORDER BY lower(coalesce(nullif(s.title, ''), nullif(f.title, ''), f.url)), s.id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FeedSubscription
	for rows.Next() {
		s, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Unsubscribe ends a subscription of the person; the source goes with its entries when nobody subscribes to it any
// longer. A subscription of someone else answers ErrNotFound, as one that is not there.
func (db *DB) Unsubscribe(ctx context.Context, accountID, subscriptionID string) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var source string
		err := tx.QueryRow(ctx, `DELETE FROM feed_subscriptions WHERE id = $1 AND account = $2 RETURNING source`,
			subscriptionID, accountID).Scan(&source)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM feed_sources f WHERE f.id = $1
			AND NOT EXISTS (SELECT 1 FROM feed_subscriptions s WHERE s.source = f.id)`, source)
		return err
	})
}

// FeedEntries returns the entries of a subscription of the person, the newest first, at most limit.
func (db *DB) FeedEntries(ctx context.Context, accountID, subscriptionID string, limit int) ([]FeedEntry, error) {
	var source string
	err := db.pool.QueryRow(ctx, `SELECT source FROM feed_subscriptions WHERE id = $1 AND account = $2`,
		subscriptionID, accountID).Scan(&source)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT e.entry, e.title, e.link, e.summary, coalesce(e.published, e.seen),
			EXISTS (SELECT 1 FROM feed_reads r WHERE r.subscription = $2 AND r.entry = e.entry)
		FROM feed_entries e WHERE e.source = $1 ORDER BY coalesce(e.published, e.seen) DESC, e.entry LIMIT $3`,
		source, subscriptionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FeedEntry
	for rows.Next() {
		var e FeedEntry
		if err := rows.Scan(&e.ID, &e.Title, &e.Link, &e.Summary, &e.Published, &e.Read); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MarkFeedRead marks entries of a subscription of the person read (read true) or unread; all marks every entry the
// source holds now. An entry that is not there is passed over.
func (db *DB) MarkFeedRead(ctx context.Context, accountID, subscriptionID string, entries []string, all, read bool) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var source string
		err := tx.QueryRow(ctx, `SELECT source FROM feed_subscriptions WHERE id = $1 AND account = $2`,
			subscriptionID, accountID).Scan(&source)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		const which = `($4 OR e.entry = ANY($3::text[]))`
		if entries == nil {
			entries = []string{}
		}
		if !read {
			_, err = tx.Exec(ctx, `DELETE FROM feed_reads r USING feed_entries e WHERE r.subscription = $1 AND e.source = $2
				AND e.entry = r.entry AND `+which, subscriptionID, source, entries, all)
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO feed_reads (subscription, source, entry)
			SELECT $1, e.source, e.entry FROM feed_entries e WHERE e.source = $2 AND `+which+` ON CONFLICT DO NOTHING`,
			subscriptionID, source, entries, all)
		return err
	})
}

// DueFeeds returns the sources of the tenant due at now, the longest due first, at most limit.
func (db *DB) DueFeeds(ctx context.Context, now time.Time, limit int) ([]FeedSource, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, url, title, site, etag, last_modified, problem, due, failures,
			coalesce(fetched, 'epoch') FROM feed_sources WHERE due <= $1 ORDER BY due, id LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FeedSource
	for rows.Next() {
		var f FeedSource
		if err := rows.Scan(&f.ID, &f.URL, &f.Title, &f.Site, &f.ETag, &f.LastModified, &f.Problem, &f.Due, &f.Failures, &f.Fetched); err != nil {
			return nil, err
		}
		if f.Fetched.Equal(time.Unix(0, 0)) {
			f.Fetched = time.Time{}
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// FeedFetched records a fetch that worked: what the feed said of itself, the entries it holds (new ones added, known
// ones updated, the oldest beyond MaxFeedEntriesKept removed), and when it is due again. items nil is an answer "not
// modified", which keeps the entries and the title.
func (db *DB) FeedFetched(ctx context.Context, f FeedSource, items []FeedItem, due time.Time) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE feed_sources SET title = CASE WHEN $2 = '' THEN title ELSE $2 END,
				site = CASE WHEN $3 = '' THEN site ELSE $3 END, etag = $4, last_modified = $5, due = $6, failures = 0,
				fetched = now(), problem = '' WHERE id = $1`,
			f.ID, f.Title, f.Site, f.ETag, f.LastModified, due)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound // unsubscribed by all while it was fetched
		}
		for _, it := range items {
			var published *time.Time
			if !it.Published.IsZero() {
				published = &it.Published
			}
			if _, err := tx.Exec(ctx, `INSERT INTO feed_entries (source, entry, title, link, summary, published)
				VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (tenant, source, entry) DO UPDATE SET
				title = EXCLUDED.title, link = EXCLUDED.link, summary = EXCLUDED.summary, published = EXCLUDED.published`,
				f.ID, it.ID, it.Title, it.Link, it.Summary, published); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM feed_entries WHERE source = $1 AND entry IN (SELECT entry FROM feed_entries
			WHERE source = $1 ORDER BY coalesce(published, seen) DESC, entry OFFSET $2)`, f.ID, MaxFeedEntriesKept)
		return err
	})
}

// FeedFailed records a fetch that failed, with the problem as a person reads it (ADR-40: never the reason), and when
// it is due again. The entries stay.
func (db *DB) FeedFailed(ctx context.Context, sourceID, problem string, due time.Time) error {
	_, err := db.pool.Exec(ctx, `UPDATE feed_sources SET failures = failures + 1, problem = $2, due = $3 WHERE id = $1`,
		sourceID, problem, due)
	return err
}
