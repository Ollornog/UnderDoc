// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// Places for AI (T-187, ADR-45, docs/rights.md#who-writes-here). A collection, space, folder or page says who writes it:
// people only, together, or agents only; '' inherits, and the nearest mode set on the way up decides (none: together).
// The one check decides it after the rights (object_decide, migration 148), for an agent or a person, so every door
// that checks a right holds it. People review in every mode: checking, taking back and deciding proposals run as
// reviewing, which a place of agents only does not refuse.

// Modes of writing of a place.
const (
	WritingInherit  = ""
	WritingPeople   = "people"
	WritingTogether = "together"
	WritingAgents   = "agents"
)

// WritingNone is what the rights dialog offers beside the modes: no agents at all, the deny on read for the group
// Agents (ADR-36), a ceiling nothing below lifts. It is an entry, not a mode.
const WritingNone = "none"

// LogWriting is the log of a switch of the mode.
const LogWriting = "writing mode"

// lockWriting is the lock of the mode: switching it takes the lock alone, the guard of the database takes it shared
// (migration 148 names the same number), so an agent's write decided before a switch to people only does not land
// after it.
const lockWriting = 7272148

// ErrWriting is a mode that is none of people, together, agents or inherit.
var ErrWriting = errors.New("no such mode: people, together, agents, or empty to take it from above")

// ErrWritingAbove is a mode that differs from the one a place above sets, by someone who does not manage that place: a
// page's owner manages their page, but does not leave a rule of the space on their own (F1 of ADR-45).
var ErrWritingAbove = fmt.Errorf("%w: a place above sets who writes here; only who manages it there sets another mode below it", ErrNotAllowed)

// WritingState is the mode of an object for the viewer: set here, the one that holds and where it is set, and whether
// the viewer may set it.
type WritingState struct {
	// Here is the mode set on the object itself, '' for none.
	Here string
	// Mode is the mode that holds: people, together or agents (together where none is set).
	Mode string
	// From is the object above it holds from, empty when it is set here or nowhere, or when the viewer does not see it.
	From, FromTitle string
	// MaySet tells that the viewer may set it here: who manages it, in the browser, where a mode can be set.
	MaySet bool
}

// writingSettable tells whether a mode can be set on an object: a collection, a space, a folder or a page.
func writingSettable(o Object) bool {
	return o.Kind == KindCollection || o.Kind == KindFolder || o.Kind == KindPage
}

// writingOf returns the mode that holds on an object and where it is set: the nearest on its way up, else that of a
// space that names its root as its files.
func writingOf(ctx context.Context, q execer, objectID string) (mode, place string, err error) {
	err = q.QueryRow(ctx, "SELECT (w).mode, (w).place FROM (SELECT object_writing($1) AS w) x", objectID).Scan(&mode, &place)
	if mode == WritingInherit {
		mode = WritingTogether
	}
	return mode, place, err
}

// WritingStateOf returns the mode of an object the viewer sees.
func (db *DB) WritingStateOf(ctx context.Context, objectID, viewer string) (WritingState, error) {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return WritingState{}, err
	}
	var s WritingState
	if err := db.pool.QueryRow(ctx, "SELECT writing FROM objects WHERE id = $1", o.ID).Scan(&s.Here); err != nil {
		return WritingState{}, err
	}
	if s.Mode, s.From, err = writingOf(ctx, db.pool, o.ID); err != nil {
		return WritingState{}, err
	}
	private, err := isPrivate(ctx, db.pool, o.ID)
	if err != nil {
		return WritingState{}, err
	}
	if private {
		return WritingState{Mode: WritingTogether}, nil
	}
	if s.From == o.ID {
		s.From = ""
	}
	// Only a place above the viewer sees is named.
	if s.From != "" {
		if above, err := db.Object(ctx, s.From, viewer); err == nil {
			s.FromTitle = above.Title
		} else {
			s.From = ""
		}
	}
	if u, ok := account.From(ctx); ok && u.AuthKind == account.AuthSession && !u.Agent() && writingSettable(o) {
		ok, err := db.May(ctx, o.ID, viewer, ActManage)
		s.MaySet = err == nil && ok
	}
	return s, nil
}

// WritingAbove returns the mode an object takes from above, as it would hold with nothing set on it: that of its parent,
// at the top that of a space naming it as its files; together where none is set.
func (db *DB) WritingAbove(ctx context.Context, objectID, viewer string) (string, error) {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return "", err
	}
	var mode string
	err = db.pool.QueryRow(ctx, `SELECT (w).mode FROM (SELECT CASE WHEN $2 = '' THEN linked_writing(ARRAY[$1])
		ELSE object_writing($2) END AS w) x`, o.ID, o.Parent).Scan(&mode)
	if mode == WritingInherit {
		mode = WritingTogether
	}
	return mode, err
}

// importWriting sets who writes the places an import made, parents first, as the export carried it (T-187): where the
// mode differs from the one the place comes in under, only if the importer manages where that one is set (F1 of
// ADR-45); else the place takes the mode from above, and a warning says so. A mode on what takes none, or an unknown
// one, is left out the same way.
func importWriting[T any](ctx context.Context, tx pgx.Tx, importer string, all []T, of func(T) (id, kind, mode, title string), warnings *[]string) error {
	for _, a := range all {
		id, kind, mode, title := of(a)
		if mode == WritingInherit {
			continue
		}
		if !slices.Contains([]string{WritingPeople, WritingTogether, WritingAgents}, mode) ||
			(kind != KindCollection && kind != KindFolder && kind != KindPage) {
			*warnings = append(*warnings, title+": it names who writes it as "+mode+", which it cannot take: it takes the mode from above")
			continue
		}
		var above, place string
		var manages bool
		if err := tx.QueryRow(ctx, `SELECT (w).mode, (w).place, (w).place <> '' AND object_may((w).place, $2, 'manage')
			FROM (SELECT CASE WHEN o.parent = '' THEN linked_writing(ARRAY[o.id]) ELSE object_writing(o.parent) END AS w
				FROM objects o WHERE o.id = $1) x`, id, importer).Scan(&above, &place, &manages); err != nil {
			return err
		}
		if above == WritingInherit {
			above = WritingTogether
		}
		if place != "" && above != mode && !manages {
			*warnings = append(*warnings, title+": it came with "+mode+" as who writes it, but the place it came into sets "+above+
				" and you do not manage it there: it takes "+above)
			continue
		}
		if _, err := tx.Exec(ctx, "UPDATE objects SET writing = $2 WHERE id = $1", id, mode); err != nil {
			return err
		}
	}
	return nil
}

// writingMayMove refuses a move that would carry a mode set below into a place whose mode differs, unless the mover
// manages where that mode is set (F1 of ADR-45): else a page's owner set together on their page where nothing is set,
// and moved it into a place of people only, leaving its rule as SetWriting refuses it. Moving to the top, or into a
// place where no mode is set, carries every mode along.
func (db *DB) writingMayMove(ctx context.Context, objectID, viewer, parent string) error {
	if parent == "" {
		return nil
	}
	var place string
	var deviates bool
	err := db.pool.QueryRow(ctx, `WITH RECURSIVE down AS (
			SELECT id, writing, 0 AS depth FROM objects WHERE id = $1
			UNION ALL SELECT c.id, c.writing, down.depth + 1 FROM objects c JOIN down ON c.parent = down.id WHERE down.depth < 1000
		), above AS (SELECT (w).mode, (w).place FROM (SELECT object_writing($2) AS w) x)
		SELECT above.place, EXISTS (SELECT 1 FROM down WHERE down.writing <> ''
			AND down.writing <> CASE WHEN above.mode = '' THEN 'together' ELSE above.mode END)
		FROM above`, objectID, parent).Scan(&place, &deviates)
	if err != nil || place == "" || !deviates {
		return err
	}
	ok, err := db.May(ctx, place, viewer, ActManage)
	if err != nil {
		return err
	}
	if !ok {
		return ErrWritingAbove
	}
	return nil
}

// SetWriting sets who writes an object: a mode, or none (WritingInherit) to take it from above. Only who manages it, in the browser, never
// an agent, a key or an app password, and not in private notes. A mode other than the one it would take from above also
// needs manage where that one is set (ErrWritingAbove). The switch applies nothing: the open hints of agents' changes and
// the proposals waiting there stay for people to check, take back, accept or drop, in every mode.
func (db *DB) SetWriting(ctx context.Context, objectID string, actor Actor, mode string) error {
	if !slices.Contains([]string{WritingInherit, WritingPeople, WritingTogether, WritingAgents}, mode) {
		return ErrWriting
	}
	if err := browserSession(ctx, actor.ID); err != nil {
		return err
	}
	o, err := db.forRights(ctx, objectID, actor)
	if err != nil {
		return err
	}
	if !writingSettable(o) {
		return ErrPlace
	}
	if err := db.mayDo(ctx, o, actor.ID, ActManage); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockWriting); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", o.ID); err != nil {
			return err
		}
		if mode != WritingInherit {
			// What it would take from above: its parent's mode, at the top that of a space naming it as its files.
			var above, place string
			if err := tx.QueryRow(ctx, `SELECT (w).mode, (w).place FROM (SELECT CASE WHEN $2 = '' THEN linked_writing(ARRAY[$1])
					ELSE object_writing($2) END AS w) x`, o.ID, o.Parent).Scan(&above, &place); err != nil {
				return err
			}
			if above == WritingInherit {
				above = WritingTogether
			}
			if place != "" && above != mode {
				var manages bool
				if err := tx.QueryRow(ctx, "SELECT object_may($1, $2, 'manage')", place, actor.ID).Scan(&manages); err != nil {
					return err
				}
				if !manages {
					return ErrWritingAbove
				}
			}
		}
		_, err := tx.Exec(ctx, "UPDATE objects SET writing = $2 WHERE id = $1", o.ID, mode)
		return err
	})
}
