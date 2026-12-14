// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/search"
)

// What search learns from use (T-25, migration 047). Searches are kept without names and only for a short while; only
// what several different people did is learned, and only that is ever shown.
const (
	// LearnPeople is how many different people must have done the same before it is learned.
	LearnPeople = 3
	// LearnKeep is how long a search is kept, LearnReformulation how soon after a search the next one counts as saying
	// the same in other words, LearnSession how long searches count as made together.
	LearnKeep          = 15 * time.Minute
	LearnReformulation = 3 * time.Minute
	LearnSession       = 10 * time.Minute
	// LearnSaltDays is how long the key of the hashes of searchers lives. With it go every hash and what was seen but
	// not learned.
	LearnSaltDays = 90
	// learnRelated is how many earlier searches of a session pair with a new one.
	learnRelated = 5
)

// Kinds and states of what search learns.
const (
	LearnSynonym = "synonym"
	LearnRelated = "related"
	LearnNoHits  = "nohits"

	LearnSeen      = "seen"
	LearnLearned   = "learned"
	LearnConfirmed = "confirmed"
	LearnDiscarded = "discarded"
)

// ErrLearnState is a state an administrator cannot set.
var ErrLearnState = errors.New("db: confirm or discard only")

// SearchSeen is a search a person made and saw the hits of: its query as search.LearnQuery made it, whether it found
// anything for them, and whether they opened a hit. Which hit is never kept.
type SearchSeen struct {
	Query  string
	Found  bool
	Opened bool
}

// searcher is the keyed hash a person searches under: no name, and no use outside the tenant and its key.
func searcher(ctx context.Context, tx pgx.Tx, accountID string) (string, error) {
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO search_salts (salt) VALUES ($1) ON CONFLICT (tenant) DO NOTHING", fresh); err != nil {
		return "", err
	}
	var salt []byte
	if err := tx.QueryRow(ctx, "SELECT salt FROM search_salts").Scan(&salt); err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, salt)
	mac.Write([]byte(accountID))
	return hex.EncodeToString(mac.Sum(nil)[:16]), nil
}

// LearnSearch records a search a person saw, and learns from it with what the same person searched just before: a
// search that opened nothing followed by another one whose hit was opened is a proposed synonym, searches of one session
// are related, and a search without hits is one. Only what LearnPeople different people did is learned.
func (db *DB) LearnSearch(ctx context.Context, accountID string, seen SearchSeen) error {
	if seen.Query == "" {
		return nil
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		who, err := searcher(ctx, tx, accountID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM search_events WHERE at < now() - $1 * interval '1 second'", LearnKeep.Seconds()); err != nil {
			return err
		}
		type event struct {
			query  string
			opened bool
			age    time.Duration
		}
		rows, err := tx.Query(ctx, `SELECT query, opened, extract(epoch FROM now() - at) FROM search_events
			WHERE searcher = $1 AND at >= now() - $2 * interval '1 second' ORDER BY at DESC, id DESC`, who, LearnSession.Seconds())
		if err != nil {
			return err
		}
		before, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (event, error) {
			var e event
			var seconds float64
			err := row.Scan(&e.query, &e.opened, &seconds)
			e.age = time.Duration(seconds * float64(time.Second))
			return e, err
		})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO search_events (searcher, query, found, opened) VALUES ($1, $2, $3, $4)",
			who, seen.Query, seen.Found || seen.Opened, seen.Opened); err != nil {
			return err
		}
		if !seen.Found && !seen.Opened {
			if err := learn(ctx, tx, who, LearnNoHits, seen.Query, ""); err != nil {
				return err
			}
		}
		if !search.Learnable(seen.Query) {
			return nil
		}
		// The search right before, in other words, opened nothing: the two say the same.
		if seen.Opened {
			for _, e := range before {
				if e.query == seen.Query {
					continue
				}
				if !e.opened && e.age <= LearnReformulation && search.Learnable(e.query) && !search.Refines(e.query, seen.Query) {
					if err := learn(ctx, tx, who, LearnSynonym, e.query, seen.Query); err != nil {
						return err
					}
				}
				break
			}
		}
		// Searched together in one session.
		paired := map[string]bool{seen.Query: true}
		for _, e := range before {
			if len(paired) > learnRelated {
				break
			}
			if paired[e.query] || !search.Learnable(e.query) || search.Refines(e.query, seen.Query) {
				continue
			}
			paired[e.query] = true
			a, b := e.query, seen.Query
			if b < a {
				a, b = b, a
			}
			if err := learn(ctx, tx, who, LearnRelated, a, b); err != nil {
				return err
			}
		}
		return nil
	})
}

// learn counts that a person did something once more. A person counts once; when LearnPeople did it, it is learned and
// the hashes of who did it go. A discarded entry stays discarded.
func learn(ctx context.Context, tx pgx.Tx, who, kind, a, b string) error {
	var state string
	err := tx.QueryRow(ctx, `INSERT INTO search_learned (kind, a, b, times) VALUES ($1, $2, $3, 1)
		ON CONFLICT (tenant, kind, a, b) DO UPDATE SET times = search_learned.times + 1, last_at = now()
		RETURNING state`, kind, a, b).Scan(&state)
	if err != nil || state != LearnSeen {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO search_learned_people (kind, a, b, searcher) VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING`, kind, a, b, who)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	err = tx.QueryRow(ctx, `UPDATE search_learned SET people = people + 1,
		state = CASE WHEN state = 'seen' AND people + 1 >= $4 THEN 'learned' ELSE state END
		WHERE kind = $1 AND a = $2 AND b = $3 RETURNING state`, kind, a, b, LearnPeople).Scan(&state)
	if err != nil || state == LearnSeen {
		return err
	}
	_, err = tx.Exec(ctx, "DELETE FROM search_learned_people WHERE kind = $1 AND a = $2 AND b = $3", kind, a, b)
	return err
}

// Synonym is a learned synonym in effect: searching From also searches To. Checked tells that an administrator
// confirmed it.
type Synonym struct {
	From, To string
	Checked  bool
}

// LearnedSynonyms returns the synonyms in effect for a query or any of its words, confirmed first, then the most used.
func (db *DB) LearnedSynonyms(ctx context.Context, keys []string) ([]Synonym, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	rows, err := db.pool.Query(ctx, `SELECT a, b, state = 'confirmed' FROM search_learned
		WHERE kind = 'synonym' AND state IN ('learned', 'confirmed') AND a = ANY($1)
		ORDER BY state = 'confirmed' DESC, times DESC, b LIMIT 20`, keys)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Synonym, error) {
		var s Synonym
		err := row.Scan(&s.From, &s.To, &s.Checked)
		return s, err
	})
}

// RelatedSearches returns what was learned to be searched together with a query, the most used first. Whether the
// reader may see any of it is for the caller to decide, by searching it.
func (db *DB) RelatedSearches(ctx context.Context, query string, limit int) ([]string, error) {
	rows, err := db.pool.Query(ctx, `SELECT CASE WHEN a = $1 THEN b ELSE a END FROM search_learned
		WHERE kind = 'related' AND state IN ('learned', 'confirmed') AND (a = $1 OR b = $1)
		ORDER BY state = 'confirmed' DESC, times DESC, 1 LIMIT $2`, query, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Learned is one entry of what search learned, for its administrators. People is how many different people did it, up
// to the point it was learned; Times how often it was done.
type Learned struct {
	Kind, A, B, State string
	People, Times     int
	First, Last       time.Time
}

// LearnedList returns what search learned, of every kind: never what was only seen, by fewer people than it takes.
func (db *DB) LearnedList(ctx context.Context, limit int) ([]Learned, error) {
	rows, err := db.pool.Query(ctx, `SELECT kind, a, b, state, people, times, first_at, last_at FROM (
			SELECT *, row_number() OVER (PARTITION BY kind ORDER BY state = 'learned' DESC, times DESC, a, b) AS n
			FROM search_learned WHERE state <> 'seen') l
		WHERE n <= $1 ORDER BY kind DESC, state = 'learned' DESC, times DESC, a, b`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Learned, error) {
		var l Learned
		err := row.Scan(&l.Kind, &l.A, &l.B, &l.State, &l.People, &l.Times, &l.First, &l.Last)
		return l, err
	})
}

// SetLearnedState confirms or discards what search learned. Only learned entries change: nothing that was only seen.
func (db *DB) SetLearnedState(ctx context.Context, kind, a, b, state string) error {
	if state != LearnConfirmed && state != LearnDiscarded {
		return ErrLearnState
	}
	tag, err := db.pool.Exec(ctx, `UPDATE search_learned SET state = $4 WHERE kind = $1 AND a = $2 AND b = $3 AND state <> 'seen'`,
		kind, a, b, state)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteLearned deletes one learned entry; when people do it again, it can be learned again.
func (db *DB) DeleteLearned(ctx context.Context, kind, a, b string) error {
	tag, err := db.pool.Exec(ctx, "DELETE FROM search_learned WHERE kind = $1 AND a = $2 AND b = $3 AND state <> 'seen'", kind, a, b)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ForgetSearches deletes everything search learned in the tenant, with every search kept and the key of the hashes.
func (db *DB) ForgetSearches(ctx context.Context) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		for _, table := range []string{"search_events", "search_learned_people", "search_learned", "search_salts"} {
			if _, err := tx.Exec(ctx, "DELETE FROM "+table); err != nil {
				return err
			}
		}
		return nil
	})
}

// ExpireSearches deletes, in the tenant of ctx, the searches older than LearnKeep and, once the key of the hashes is
// older than LearnSaltDays, the key with every hash and what was seen but not learned. It runs whether the module is on
// or not: nothing personal outlives its time.
func (db *DB) ExpireSearches(ctx context.Context, now time.Time) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM search_events WHERE at < $1", now.Add(-LearnKeep)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM search_salts WHERE made < $1", now.AddDate(0, 0, -LearnSaltDays))
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		for _, statement := range []string{"DELETE FROM search_events", "DELETE FROM search_learned_people",
			"DELETE FROM search_learned WHERE state = 'seen'"} {
			if _, err := tx.Exec(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
}

// KeepSearches runs ExpireSearches for every tenant, at once and then every so often, until ctx ends.
func (db *DB) KeepSearches(ctx context.Context, every time.Duration, onError func(error)) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := db.ForEachTenant(ctx, func(ctx context.Context) error { return db.ExpireSearches(ctx, time.Now()) }); err != nil && ctx.Err() == nil {
			onError(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
