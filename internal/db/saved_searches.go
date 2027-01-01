// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// Saved searches of the module Saved searches (T-207, ADR-16, ADR-50, migration 176). A saved search is an object of the
// kind search (ADR-38): its title, place and rights are those of the object, as for any document, and this table holds
// its query. Only the query is kept, never a hit: whoever opens it searches again with their own rights.

// KindSearch is the kind of object of a saved search.
const KindSearch = "search"

// The limits of a saved query.
const (
	MaxSavedText = 500 // characters of the words searched for
	maxSavedID   = 200 // characters of the ID of a collection or an author
)

// The strategies of a saved search (ADR-16): exact words, the full text, or similar meaning, which is the full text
// until the AI brings its own (M-13).
const (
	StrategyFull    = "full"
	StrategyExact   = "exact"
	StrategyMeaning = "meaning"
)

// SavedQuery is what a saved search keeps (ADR-50): the words, the strategy and the filters of the search, as the
// results page sets them. Collection and Author are IDs, never names, so a name never outlives the right to see it.
type SavedQuery struct {
	Text       string   `json:"q"`
	Strategy   string   `json:"strategy"`
	Type       string   `json:"type,omitempty"`
	Collection string   `json:"collection,omitempty"`
	Author     string   `json:"author,omitempty"`
	From       string   `json:"from,omitempty"` // YYYY-MM-DD
	To         string   `json:"to,omitempty"`   // YYYY-MM-DD
	Tags       []string `json:"tags"`
	Check      bool     `json:"check,omitempty"`   // only the AI changes to check (ADR-33)
	Archive    bool     `json:"archive,omitempty"` // the archived spaces too (T-34)
}

// SavedSearch is a saved search as its reader sees it.
type SavedSearch struct {
	Object
	Query SavedQuery `json:"query"`
}

// ErrSavedQuery is a query a saved search does not take.
var ErrSavedQuery = errors.New("a saved search takes words of at most 500 characters, a strategy (exact, full or meaning), " +
	"dates as YYYY-MM-DD and the filters of the search")

var savedKind = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

// plainText tells text without a zero byte or another control character.
func plainText(s string, most int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > most {
		return false
	}
	return !strings.ContainsFunc(s, unicode.IsControl)
}

// CleanQuery returns a query as a saved search keeps it: the words trimmed, the strategy full where none is given,
// the tags as CleanTags writes them. Anything else the table does not take is ErrSavedQuery.
func CleanQuery(q SavedQuery) (SavedQuery, error) {
	q.Text = strings.TrimSpace(q.Text)
	if !plainText(q.Text, MaxSavedText) {
		return SavedQuery{}, ErrSavedQuery
	}
	switch q.Strategy {
	case "":
		q.Strategy = StrategyFull
	case StrategyFull, StrategyExact, StrategyMeaning:
	default:
		return SavedQuery{}, ErrSavedQuery
	}
	if q.Type != "" && !savedKind.MatchString(q.Type) {
		return SavedQuery{}, ErrSavedQuery
	}
	for _, id := range []string{q.Collection, q.Author} {
		if !plainText(id, maxSavedID) || strings.ContainsRune(id, ' ') {
			return SavedQuery{}, ErrSavedQuery
		}
	}
	for _, day := range []string{q.From, q.To} {
		if _, err := time.Parse(time.DateOnly, day); day != "" && err != nil {
			return SavedQuery{}, ErrSavedQuery
		}
	}
	tags, err := CleanTags(q.Tags)
	if err != nil {
		return SavedQuery{}, ErrSavedQuery
	}
	q.Tags = tags
	return q, nil
}

// emptyQuery is the query of a saved search made by New of the workspace, before anything is saved into it.
func emptyQuery() SavedQuery { return SavedQuery{Strategy: StrategyFull, Tags: []string{}} }

func writeQuery(ctx context.Context, tx pgx.Tx, objectID string, q SavedQuery) error {
	raw, err := json.Marshal(q)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO saved_searches (object, query) VALUES ($1, $2)
		ON CONFLICT (tenant, object) DO UPDATE SET query = EXCLUDED.query`, objectID, raw)
	return err
}

// CreateSavedSearch makes a saved search inside parent, where the person may create, with its query.
func (db *DB) CreateSavedSearch(ctx context.Context, owner account.User, parent, title string, q SavedQuery) (SavedSearch, error) {
	if !IsModuleKind(KindSearch) {
		return SavedSearch{}, ErrUnknownKind
	}
	q, err := CleanQuery(q)
	if err != nil {
		return SavedSearch{}, err
	}
	if parent == "" {
		return SavedSearch{}, ErrPlace
	}
	p, err := db.Object(ctx, parent, owner.ID)
	if err != nil {
		return SavedSearch{}, err
	}
	if err := db.mayDo(ctx, p, owner.ID, ActCreate); err != nil {
		return SavedSearch{}, err
	}
	if holdsNothing(p.Kind) || p.Area != AreaDocs {
		return SavedSearch{}, ErrPlace
	}
	var out SavedSearch
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		o, err := insertObject(ctx, tx, Object{Kind: KindSearch, Title: title, Owner: owner.ID, Parent: parent})
		if err != nil {
			return err
		}
		if err := writeQuery(ctx, tx, o.ID, q); err != nil {
			return err
		}
		out = SavedSearch{Object: o, Query: q}
		return nil
	})
	return out, err
}

// SavedSearchOf returns a saved search the viewer may read, or ErrNotFound. One made by New of the workspace as any
// object of a module (CreateObject) has the empty query until SetSavedQuery gives it one.
func (db *DB) SavedSearchOf(ctx context.Context, objectID, viewer string) (SavedSearch, error) {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return SavedSearch{}, err
	}
	if o.Kind != KindSearch {
		return SavedSearch{}, ErrNotFound
	}
	s := SavedSearch{Object: o, Query: emptyQuery()}
	var raw []byte
	err = db.pool.QueryRow(ctx, `SELECT query FROM saved_searches WHERE object = $1`, objectID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return SavedSearch{}, err
	}
	if err := json.Unmarshal(raw, &s.Query); err != nil {
		return SavedSearch{}, err
	}
	if s.Query.Tags == nil {
		s.Query.Tags = []string{}
	}
	return s, nil
}

// SetSavedQuery changes the query of a saved search the viewer may change; its title changes as that of any object
// (Rename). As a rename, it waits for nothing in an archived space and holds the object while it writes.
func (db *DB) SetSavedQuery(ctx context.Context, objectID, viewer string, q SavedQuery) (SavedSearch, error) {
	s, err := db.SavedSearchOf(ctx, objectID, viewer)
	if err != nil {
		return SavedSearch{}, err
	}
	if err := db.mayDo(ctx, s.Object, viewer, ActWrite); err != nil {
		return SavedSearch{}, err
	}
	if q, err = CleanQuery(q); err != nil {
		return SavedSearch{}, err
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", objectID); err != nil {
			return err
		}
		if err := holdSpace(ctx, tx, objectID); err != nil {
			return err
		}
		if err := writeQuery(ctx, tx, objectID, q); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE objects SET changed = now() WHERE id = $1`, objectID)
		return err
	})
	if err != nil {
		return SavedSearch{}, err
	}
	s.Query = q
	return s, nil
}
