// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// Deleting puts an object into the trash with everything below it, so a slip of the hand costs nothing (2026-11-09).
// Restore puts it back where it lay; Purge takes it away for good.

// ErrParentDeleted is a restore of something whose place is in the trash itself: that has to come back first.
var ErrParentDeleted = fmt.Errorf("%w: what it lay in is in the trash, restore that first", ErrPlace)

// Trashed is an object in the trash, as its list shows it.
type Trashed struct {
	Object
	DeletedAt time.Time
	// DeletedBy is the name of whoever deleted it.
	DeletedBy string
	// Place names the collections and folders it lay in, from the top.
	Place string
	// PlaceDeleted tells that what it lay in is in the trash too, so it cannot be restored before that.
	PlaceDeleted bool
}

// Delete puts an object and everything below it into the trash, marked with the same moment. Whoever may change the
// object and everything below it may delete it (ADR-29), a collection at the top only its owner, since it holds what
// others made; something below that breaks the inheritance and shuts the viewer out stops the deletion. Private notes
// are never deleted, also not with something they were moved into. A line or a space has nothing to restore, so it goes
// for good, as DeleteDivider does.
func (db *DB) Delete(ctx context.Context, objectID, viewer string) error {
	// What other pages embed goes without a way chosen here, and their owners are told (T-223).
	return db.deleteObject(ctx, objectID, viewer, func(tx pgx.Tx) error {
		return tellTrashed(ctx, tx, objectID, viewer, nil)
	})
}

// deleteObject is Delete, with a step before the trash in the same transaction. A deletion whose object went into
// another space before it held the lock of its space goes again, from there (T-54).
func (db *DB) deleteObject(ctx context.Context, objectID, viewer string, before func(pgx.Tx) error) error {
	for attempt := 0; attempt < 3; attempt++ {
		if err := db.deleteOnce(ctx, objectID, viewer, before); !errors.Is(err, errMovedMeanwhile) {
			return err
		}
	}
	return ErrTryAgain
}

func (db *DB) deleteOnce(ctx context.Context, objectID, viewer string, before func(pgx.Tx) error) error {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return err
	}
	if IsDivider(o.Kind) {
		return db.DeleteDivider(ctx, objectID, viewer)
	}
	// In a reviewed place an agent's trash of human documentation waits as a proposal (T-35).
	if err := db.proposeOr(ctx, o, viewer, ProposeTrash, struct{}{}, false); err != nil {
		return err
	}
	if err := refuseHolder(ctx, db.pool, o.ID, o.ID); err != nil {
		return err
	}
	if err := db.mayDo(ctx, o, viewer, ActDelete); err != nil {
		return err
	}
	if err := db.guardFile(ctx, o); err != nil {
		return err
	}
	if o.Parent == "" && o.Owner != viewer {
		return ErrNotAllowed
	}
	// A space goes to the trash only by a person (B-5): an agent moves pages, never a whole space.
	if o.Parent == "" && requestAgent(ctx) {
		return ErrAgent
	}
	// The folder of the tenant and of each user stay: they are where files land (ADR-28).
	if fixed, err := isFixedRoot(ctx, db.pool, objectID); err != nil || fixed {
		if err == nil {
			err = ErrNotAllowed
		}
		return err
	}
	space, err := spaceOf(ctx, db.pool, objectID)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// A deletion and a move go one after the other, as two moves do: a move into the tree commits before the deletion
		// reads it, or finds its place deleted; and a move inside the tree, which locks what moves before where it goes,
		// no longer waits for the deletion while it waits for the move (a deadlock, follow-up of B-12). It takes the lock
		// of moves of its space only (T-54): moves elsewhere in the tenant go on meanwhile. What went into another space
		// with something above it before the lock was granted is deleted again from there.
		if err := lockSpaces(ctx, tx, space); err != nil {
			return err
		}
		if now, err := spaceOf(ctx, tx, objectID); err != nil {
			return err
		} else if now != space {
			return errMovedMeanwhile
		}
		// FOR NO KEY UPDATE, as every change but archiving (B-8): a write in a space holds the space FOR KEY SHARE after
		// its page, and a space locked FOR UPDATE here waited for that page while the write waited for the space.
		var deleted bool
		if err := tx.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM objects WHERE id = $1 FOR NO KEY UPDATE", objectID).Scan(&deleted); err != nil {
			return err
		}
		if deleted {
			return ErrNotFound
		}
		if err := holdSpace(ctx, tx, objectID); err != nil {
			return err
		}
		// Everything alive below is locked, round by round, before anything below is read: a page made below at this
		// moment is waited for and goes with it, one made later finds its place deleted (follow-up of B-12). Read at the
		// start of one statement, it stayed alive below something in the trash.
		if err := holdTree(ctx, tx, objectID); err != nil {
			return err
		}
		var private bool
		if err := tx.QueryRow(ctx, `WITH RECURSIVE down AS (
				SELECT id, private FROM objects WHERE id = $1
				UNION ALL SELECT c.id, c.private FROM objects c JOIN down ON c.parent = down.id WHERE c.deleted_at IS NULL
			) SELECT coalesce(bool_or(private), false) FROM down`, objectID).Scan(&private); err != nil {
			return err
		}
		if private {
			return ErrNotAllowed
		}
		if err := mayTakeAll(ctx, tx, objectID, viewer, true); err != nil {
			return err
		}
		if before != nil {
			if err := before(tx); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `WITH RECURSIVE down AS (
				SELECT id FROM objects WHERE id = $1
				UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE c.deleted_at IS NULL
			) UPDATE objects SET deleted_at = now(), deleted_by = $2 WHERE id IN (SELECT id FROM down)`, objectID, viewer)
		return err
	})
	// A deadlock with a change in the tree at the same moment kept nothing of the deletion: it goes again.
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "40P01" {
		return ErrTryAgain
	}
	return err
}

// trashed is a condition on o: it lies in the trash and the viewer deleted it or owns it, and it is the top of what was
// deleted at that moment, not something that went with what lay above it.
const trashed = `o.deleted_at IS NOT NULL AND (o.owner = $1 OR o.deleted_by = $1)`

const trashColumns = columns + `, o.deleted_at, coalesce((SELECT a.name FROM accounts a WHERE a.id = o.deleted_by), o.deleted_by),
	coalesce((WITH RECURSIVE up AS (
		SELECT parent AS id, 1 AS depth FROM objects WHERE id = o.id
		UNION ALL SELECT p.parent, up.depth + 1 FROM objects p JOIN up ON p.id = up.id WHERE up.depth < 50
	) SELECT string_agg(p.title, ' › ' ORDER BY up.depth DESC) FROM up JOIN objects p ON p.id = up.id), ''),
	coalesce((SELECT p.deleted_at IS NOT NULL FROM objects p WHERE p.id = o.parent), false)`

func scanTrashed(row pgx.Row) (Trashed, error) {
	var t Trashed
	o := &t.Object
	err := row.Scan(append(fields(o), &t.DeletedAt, &t.DeletedBy, &t.Place, &t.PlaceDeleted)...)
	return t, err
}

// Trash lists what the viewer deleted or owns and was deleted, newest first: each deletion once, by the object it began
// with, and where that lay.
func (db *DB) Trash(ctx context.Context, viewer string) ([]Trashed, error) {
	rows, err := db.pool.Query(ctx, `SELECT `+trashColumns+` FROM objects o
		WHERE `+trashed+` AND `+visible+`
			AND NOT EXISTS (SELECT 1 FROM objects p WHERE p.id = o.parent AND p.deleted_at = o.deleted_at)
		ORDER BY o.deleted_at DESC, o.position`, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Trashed, error) { return scanTrashed(row) })
}

// inTrash returns an object of the trash that the viewer may restore or purge: one they deleted or own.
func (db *DB) inTrash(ctx context.Context, objectID, viewer string) (Trashed, error) {
	t, err := scanTrashed(db.pool.QueryRow(ctx, `SELECT `+trashColumns+` FROM objects o
		WHERE o.id = $2 AND `+trashed+` AND `+visible, viewer, objectID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Trashed{}, ErrNotFound
	}
	return t, err
}

// Restore puts an object back where it lay, at the end, with everything that was deleted with it; what was deleted on
// its own before stays in the trash. Its place must be there and open for the viewer to change (ADR-20). It comes back
// only to that place (T-40): when the place went into the trash later, on its own, its owner gets it back narrow, into
// their private notes, where its grants and links end as for any move into something private, if all of it is theirs;
// anyone else, and whatever went into the trash with its place, waits for the place. An agent brings nothing back where more may read it now than when it was deleted: a place
// widened since (its readers, or those of a place above it, may have grown) refuses it (ErrPublish).
func (db *DB) Restore(ctx context.Context, objectID, viewer string) (Object, error) {
	t, err := db.inTrash(ctx, objectID, viewer)
	if err != nil {
		return Object{}, err
	}
	notes := ""
	// What holds human documentation comes back into a reviewed place through a person (T-35): an agent proposes it
	// (T-124), unless its place is in the trash too.
	holder := refuseHolder(ctx, db.pool, objectID, t.Parent)
	if holder != nil && (!errors.Is(holder, ErrReviewed) || t.PlaceDeleted) {
		return Object{}, holder
	}
	if t.Parent != "" {
		if requestAgent(ctx) {
			var grew bool
			if err := db.pool.QueryRow(ctx, "SELECT coalesce(object_widened($1) > $2, false)", t.Parent, t.DeletedAt).Scan(&grew); err != nil {
				return Object{}, err
			}
			if grew {
				return Object{}, ErrPublish
			}
		}
		if holder != nil {
			return Object{}, db.proposeRestore(ctx, t, viewer)
		}
		if t.PlaceDeleted {
			// What went with its place comes back with it.
			var wentWith bool
			if err := db.pool.QueryRow(ctx, "SELECT coalesce(deleted_at = $2, false) FROM objects WHERE id = $1", t.Parent, t.DeletedAt).Scan(&wentWith); err != nil {
				return Object{}, err
			}
			// Whose it is not all of comes into nobody's private notes: checked below, under the lock of its tree.
			if wentWith || t.Area != AreaDocs {
				return Object{}, ErrParentDeleted
			}
			err := db.pool.QueryRow(ctx, `SELECT id FROM objects WHERE parent IS NULL AND private AND owner = $1 AND kind = 'collection'
				AND deleted_at IS NULL ORDER BY created, id LIMIT 1`, viewer).Scan(&notes)
			if errors.Is(err, pgx.ErrNoRows) {
				return Object{}, ErrParentDeleted
			}
			if err != nil {
				return Object{}, err
			}
		} else {
			p, err := db.Object(ctx, t.Parent, viewer)
			if err != nil {
				return Object{}, err
			}
			if err := db.mayDo(ctx, p, viewer, ActCreate); err != nil {
				return Object{}, err
			}
		}
	}
	var back Object
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		place := t.Parent
		if notes != "" {
			place = notes
		}
		if place != "" {
			// The place is locked, so it cannot go into the trash while this comes back into it. FOR NO KEY UPDATE, the level
			// a deletion takes too (B-8): FOR UPDATE would wait for a write in the place, which holds it FOR KEY SHARE, and
			// deadlock with it (review of T-40 by the team server).
			var gone bool
			if err := tx.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM objects WHERE id = $1 FOR NO KEY UPDATE", place).Scan(&gone); err != nil {
				return err
			}
			if gone {
				return ErrParentDeleted
			}
		}
		tag, err := tx.Exec(ctx, `WITH RECURSIVE down AS (
				SELECT id FROM objects WHERE id = $1 AND deleted_at = $2
				UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE c.deleted_at = $2
			) UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id IN (SELECT id FROM down)`, objectID, t.DeletedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if notes != "" {
			// Into the owner's private notes: only what is all theirs, and its grants and links end (ADR-29).
			if err := lockTree(ctx, tx, objectID); err != nil {
				return err
			}
			var foreign bool
			if err := tx.QueryRow(ctx, `WITH RECURSIVE down AS (
					SELECT id, owner FROM objects WHERE id = $1
					UNION ALL SELECT c.id, c.owner FROM objects c JOIN down ON c.parent = down.id WHERE c.deleted_at IS NULL
				) SELECT EXISTS (SELECT 1 FROM down WHERE owner <> $2)`, objectID, viewer).Scan(&foreign); err != nil {
				return err
			}
			if foreign {
				return ErrParentDeleted
			}
			// Another place: settled as a move is (T-67), without the history; into private notes nobody but the owner
			// reads it, so it settles nothing unless that ever changes.
			values, err := historyValues(WithHistory(ctx, ""), tx)
			if err != nil {
				return err
			}
			if err := readersChange(ctx, tx, []string{objectID}, true, values, func() error {
				_, err := tx.Exec(ctx, "UPDATE objects SET parent = $2 WHERE id = $1", objectID, notes)
				return err
			}); err != nil {
				return err
			}
			if err := endShares(ctx, tx, objectID, viewer); err != nil {
				return err
			}
		}
		back, err = scan(tx.QueryRow(ctx, `UPDATE objects SET position = (SELECT coalesce(max(position) + 1, 0) FROM objects
				WHERE parent IS NOT DISTINCT FROM nullif($2, '') AND deleted_at IS NULL AND id <> $1)
			WHERE id = $1 RETURNING `+columns, objectID, place))
		return err
	})
	return back, err
}

// ErrHeldBelow is a deletion of something with an object below it on which the viewer may not edit: one that breaks the
// inheritance and shuts them out. It stays where it is; the deletion does not happen (ADR-29, 2026-11-19).
var ErrHeldBelow = fmt.Errorf("%w: something below it is not open to you, so it cannot go with it; its owner moves it out first", ErrNotAllowed)

// mayTakeAll tells whether the viewer may delete the object and everything below it (with alive, only what is not in the
// trash below it), so a deletion takes nothing they could not delete on its own. object_tree_denied decides the whole
// tree at once (T-68), as object_may would for each object.
func mayTakeAll(ctx context.Context, q execer, objectID, viewer string, alive bool) error {
	var shut bool
	if err := q.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM object_tree_denied($1, $2, 'delete', $3))", objectID, viewer, alive).Scan(&shut); err != nil {
		return err
	}
	if shut {
		return ErrHeldBelow
	}
	return nil
}

// mayPurgeAll is mayTakeAll for deleting for good, of everything below whether in the trash or not, and nothing below
// may be alive: something alive below something in the trash, as a deletion at the same moment as making or moving
// something into it left it before (follow-up of B-12), does not go for good with it unseen. It answers AliveInTrash.
func mayPurgeAll(ctx context.Context, q execer, objectID, viewer string) error {
	if err := mayTakeAll(ctx, q, objectID, viewer, false); err != nil {
		return err
	}
	var alive []string
	if err := q.QueryRow(ctx, `WITH RECURSIVE down AS (
			SELECT id, deleted_at, false AS below_trash FROM objects WHERE id = $1
			UNION ALL SELECT c.id, c.deleted_at, down.deleted_at IS NOT NULL FROM objects c JOIN down ON c.parent = down.id
		) SELECT coalesce(array_agg(id ORDER BY id) FILTER (WHERE deleted_at IS NULL AND below_trash), '{}') FROM down`, objectID).Scan(&alive); err != nil {
		return err
	}
	if len(alive) > 0 {
		return &AliveInTrash{IDs: alive}
	}
	return nil
}

// Errors of deleting for good (B-3).
var (
	// ErrPurger is deleting for good by someone who neither owns it nor administers the tenant.
	ErrPurger = fmt.Errorf("%w: only its owner or an administrator deletes it for good", ErrNotAllowed)
	// ErrConfirmName is deleting for good without typing the name of what goes.
	ErrConfirmName = errors.New("type its name exactly to delete it for good")
)

// TrashName is the name to type to empty the whole trash.
const TrashName = "Trash"

// Actions of the app that a signed one-time approval of the gate confirms (ADR-35, T-33). The type the gate signs is
// the id of the app in the gate followed by the action, such as underdoc.object.purge: the operator registers both.
const (
	// ApprovePurge is deleting one object of the trash for good, with what lies below it; the approval names the object.
	ApprovePurge = "object.purge"
	// ApproveEmptyTrash is emptying the trash: one approval for all that goes (B-5), bound to a cutoff, so that only
	// what lay in the trash at that moment goes (B-6).
	ApproveEmptyTrash = "trash.empty"
)

// ErrApproval is an action that waits for a signed one-time approval of the gate: everything else allowed it, so the
// caller asks the gate and carries the action out again with the confirmation (T-33).
var ErrApproval = errors.New("this waits for a confirmation in the gate")

// Approver confirms a dangerous action with a signed one-time approval of the gate, its jti used once (ADR-35, T-33).
// Approve checks the confirmation, with the calls to the gate it needs (its keys), outside any transaction (T-40, the
// rule of B-6), after every check of the action that can be made before; it uses nothing up, but answers what the action
// spends, in its own transaction, right before it goes (spend): a confirmation is used up exactly when the action
// commits (B-4 finding 8, B-6, B-7 finding 13). subject is what the approval is bound to: the object for ApprovePurge,
// the cutoff in Unix seconds for ApproveEmptyTrash. The gate's VerifyApproval is behind it where UNDERDOC_APPROVALS is on
// (T-33); without it there is none, and such actions stay with owners and administrators in the browser. It answers
// ErrApproval when the request carries no confirmation yet.
type Approver interface {
	Approve(ctx context.Context, action, subject string) (Spent, error)
}

// SetApprover makes deleting for good wait for an approval of the gate; nil (the default) asks for none. Set once
// before the first request.
func (db *DB) SetApprover(a Approver) { db.approver = a }

// Purge takes an object of the trash away for good, with everything below it, its blocks and their versions. Only its
// owner or an administrator does, in a browser session, never an agent or a key (ADR-35, B-3), with its name typed as
// confirm, and with the approval of the gate once there is one (SetApprover). It must lie in their trash (they deleted
// it or own it), and they must be allowed to delete everything that goes with it.
func (db *DB) Purge(ctx context.Context, objectID string, actor Actor, confirm string) error {
	t, err := db.forPurge(ctx, objectID, actor)
	if err != nil {
		return err
	}
	if strings.TrimSpace(confirm) != t.Title {
		return ErrConfirmName
	}
	return db.purge(ctx, objectID, actor)
}

// forPurge returns an object of the trash the actor may delete for good, as far as that can be told before the name.
func (db *DB) forPurge(ctx context.Context, objectID string, actor Actor) (Trashed, error) {
	// Agents never delete for good (ADR-36), and neither does anything but a person in the browser (ADR-35).
	if err := browserSession(ctx, actor.ID); err != nil {
		return Trashed{}, err
	}
	t, err := db.inTrash(ctx, objectID, actor.ID)
	if err != nil {
		return Trashed{}, err
	}
	if t.Owner != actor.ID && !actor.Admin {
		return Trashed{}, ErrPurger
	}
	return t, nil
}

// purge deletes for good: it checks, has the confirmation of the gate checked outside any transaction, then locks what
// goes, checks again and deletes, spending the confirmation in that transaction (B-5, B-6, T-40): an approval is used up
// only by a purge that goes, never by one the check refuses or one that fails.
func (db *DB) purge(ctx context.Context, objectID string, actor Actor) error {
	var spent Spent
	if db.approver != nil {
		// Checked before the gate is asked: a purge the check refuses asks for nothing.
		if err := mayPurgeAll(ctx, db.pool, objectID, actor.ID); err != nil {
			return err
		}
		var err error
		if spent, err = db.approver.Approve(ctx, ApprovePurge, objectID); err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, "SELECT id FROM objects WHERE id = $1 AND deleted_at IS NOT NULL FOR UPDATE", objectID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := mayPurgeAll(ctx, tx, objectID, actor.ID); err != nil {
			return err
		}
		if err := spend(ctx, tx, spent); err != nil {
			return err
		}
		// One statement takes the whole tree, so the parent of each is gone in the same moment as it is.
		tag, err := tx.Exec(ctx, `WITH RECURSIVE down AS (
				SELECT id FROM objects WHERE id = $1 AND deleted_at IS NOT NULL
				UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id
			) DELETE FROM objects WHERE id IN (SELECT id FROM down)`, objectID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// TrashDays is how long something stays in the trash before it goes for good by itself (2026-11-09).
const TrashDays = 30

// EmptyTrash takes away for good everything in the trash the actor may purge: what they own, and for an administrator
// what they deleted too. The rules of Purge hold, with TrashName typed as confirm. What someone deleted but does not own
// stays for its owner until it goes by itself. It returns how many deletions went.
func (db *DB) EmptyTrash(ctx context.Context, actor Actor, confirm string) (int, error) {
	// The moment from the clock of the database, which keeps the moments of the deletions too (B-7).
	now, err := db.Now(ctx)
	if err != nil {
		return 0, err
	}
	return db.EmptyTrashBefore(ctx, actor, confirm, now)
}

// Now is the time of the database, in microseconds as it keeps times: the clock deleted_at and every other moment of it
// come from, so a cutoff and a deletion are compared on one clock (B-7).
func (db *DB) Now(ctx context.Context) (time.Time, error) {
	var now time.Time
	err := db.pool.QueryRow(ctx, "SELECT now()").Scan(&now)
	return now, err
}

// ErrSignedItems is emptying the trash when more would go than the confirmation of the gate names (B-7), or others (B-8).
var ErrSignedItems = fmt.Errorf("%w: more or other lies in the trash than the confirmation names; empty it again", ErrApproval)

// EmptyTrashBefore empties the trash as EmptyTrash does, of what was deleted at or before cutoff only: the moment an
// approval of the gate was asked for, so that nothing deleted after it goes with it (B-6). Everything is checked and
// locked first, then the gate's approval is asked for once, bound to the cutoff, and then it all goes in one statement.
func (db *DB) EmptyTrashBefore(ctx context.Context, actor Actor, confirm string, cutoff time.Time) (int, error) {
	return db.EmptyTrashSigned(ctx, actor, confirm, cutoff, -1, "")
}

// TrashHash is the hash of what emptying the trash takes (B-8): of the IDs, sorted, as the confirmation of the gate names
// them besides their number, in hex.
func TrashHash(ids []string) string {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	sum := sha256.Sum256([]byte(strings.Join(sorted, "\n")))
	return hex.EncodeToString(sum[:])
}

// EmptyTrashSigned is EmptyTrashBefore with the number of items the confirmation of the gate names and the hash of their
// IDs (TrashHash): when more would go (B-7) or others than those (B-8), nothing goes. A negative number and an empty hash
// name none.
func (db *DB) EmptyTrashSigned(ctx context.Context, actor Actor, confirm string, cutoff time.Time, signed int, hash string) (int, error) {
	// The candidates whatever their moment; the lock below takes only those deleted at or before the cutoff.
	purgeable, err := db.purgeableTrash(ctx, actor, confirm, nil)
	if err != nil || len(purgeable) == 0 {
		return 0, err
	}
	// One approval of the gate covers emptying the trash, never one per item (B-5), checked outside any transaction
	// (T-40) and only when something would go: what goes is told before, as far as it can be without a lock.
	var spent Spent
	if db.approver != nil {
		some, err := db.someToTake(ctx, purgeable, actor.ID, cutoff)
		if err != nil || !some {
			return 0, err
		}
		if spent, err = db.approver.Approve(ctx, ApproveEmptyTrash, strconv.FormatInt(cutoff.Unix(), 10)); err != nil {
			return 0, err
		}
	}
	gone := 0
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// What goes is locked, so nothing comes below it and nothing of it is taken out before it goes.
		rows, err := tx.Query(ctx, `SELECT id FROM objects WHERE id = ANY ($1::text[]) AND deleted_at IS NOT NULL AND deleted_at <= $2
			ORDER BY id FOR UPDATE`, purgeable, cutoff)
		if err != nil {
			return err
		}
		locked, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		var take []string
		for _, id := range locked {
			// Something below that is not open to the actor keeps its top in the trash for its owner, and so does something
			// alive below.
			if err := mayPurgeAll(ctx, tx, id, actor.ID); errors.Is(err, ErrHeldBelow) || errors.Is(err, ErrAliveInTrash) {
				continue
			} else if err != nil {
				return err
			}
			take = append(take, id)
		}
		if len(take) == 0 {
			return nil
		}
		if signed >= 0 && len(take) > signed || hash != "" && TrashHash(take) != hash {
			return ErrSignedItems
		}
		// The confirmation is spent here, with the deletion: nothing but the deletion follows.
		if err := spend(ctx, tx, spent); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `WITH RECURSIVE down AS (
				SELECT id FROM objects WHERE id = ANY ($1::text[]) AND deleted_at IS NOT NULL
				UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id
			) DELETE FROM objects WHERE id IN (SELECT id FROM down)`, take); err != nil {
			return err
		}
		gone = len(take)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return gone, nil
}

// someToTake tells, without a lock, whether emptying the trash would take anything of the candidates: deleted at or
// before the cutoff, and nothing below that the actor may not delete.
func (db *DB) someToTake(ctx context.Context, candidates []string, actor string, cutoff time.Time) (bool, error) {
	rows, err := db.pool.Query(ctx, `SELECT id FROM objects WHERE id = ANY ($1::text[]) AND deleted_at IS NOT NULL AND deleted_at <= $2`,
		candidates, cutoff)
	if err != nil {
		return false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		if err := mayPurgeAll(ctx, db.pool, id, actor); err == nil {
			return true, nil
		} else if !errors.Is(err, ErrHeldBelow) && !errors.Is(err, ErrAliveInTrash) {
			return false, err
		}
	}
	return false, nil
}

// PurgeableTrash returns what emptying the trash would take for the actor, as far as can be told before anything is
// locked: the objects at the top of the trash deleted at or before cutoff that they may delete for good, with TrashName
// typed as confirm.
func (db *DB) PurgeableTrash(ctx context.Context, actor Actor, confirm string, cutoff time.Time) ([]string, error) {
	return db.purgeableTrash(ctx, actor, confirm, &cutoff)
}

func (db *DB) purgeableTrash(ctx context.Context, actor Actor, confirm string, cutoff *time.Time) ([]string, error) {
	if err := browserSession(ctx, actor.ID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(confirm) != TrashName {
		return nil, ErrConfirmName
	}
	list, err := db.Trash(ctx, actor.ID)
	if err != nil {
		return nil, err
	}
	var purgeable []string
	for _, t := range list {
		if cutoff != nil && t.DeletedAt.After(*cutoff) {
			continue
		}
		if _, err := db.forPurge(ctx, t.ID, actor); errors.Is(err, ErrPurger) || errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		purgeable = append(purgeable, t.ID)
	}
	return purgeable, nil
}

// ErrAliveInTrash is something alive below something in the trash: what holds it there cannot go before it.
var ErrAliveInTrash = errors.New("something alive lies below something in the trash")

// AliveInTrash tells the objects alive below something in the trash that a run of ExpireTrash left there, with what
// holds them; everything else went.
type AliveInTrash struct {
	// Tenant is the tenant they lie in, where a run for every tenant tells them (KeepTrash).
	Tenant string
	// IDs are the objects alive whose parent is in the trash, sorted.
	IDs []string
}

func (a *AliveInTrash) Error() string {
	return fmt.Sprintf("%v, so what lies above it stays there: %s", ErrAliveInTrash, strings.Join(a.IDs, ", "))
}

func (a *AliveInTrash) Unwrap() error { return ErrAliveInTrash }

// ExpireTrash takes away for good what was deleted before the given moment, for every account of the tenant of ctx.
// Something deleted on its own before what lay above it is older still, so it goes in the same statement, and nothing
// is left without its parent.
//
// The trash of an archived space waits: nothing of it can be restored while the space is archived, so its time does not
// run, and restoring the space moves the moment of its deletion on by as long as the space was archived (B-6).
//
// What has something below it that stays (alive below something in the trash, as a deletion at the same moment as
// making or moving something into it left it before the follow-up of B-12) stays too, with everything above it in the
// trash: its parent is ON DELETE RESTRICT, and one such object stopped the whole run before. The rest goes, and the run
// answers AliveInTrash with the objects alive there, for whoever runs the instance to look at; nothing alive goes.
func (db *DB) ExpireTrash(ctx context.Context, before time.Time) (int64, error) {
	var gone int64
	var alive []string
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `WITH RECURSIVE goes AS MATERIALIZED (
				SELECT id, parent FROM objects WHERE deleted_at IS NOT NULL AND deleted_at < $1 AND NOT object_archived(id)
			), stays AS (
				SELECT g.id, g.parent FROM goes g
					WHERE EXISTS (SELECT 1 FROM objects c WHERE c.parent = g.id AND NOT EXISTS (SELECT 1 FROM goes x WHERE x.id = c.id))
				UNION SELECT g.id, g.parent FROM goes g JOIN stays s ON g.id = s.parent
			) DELETE FROM objects WHERE id IN (SELECT id FROM goes) AND id NOT IN (SELECT id FROM stays)`, before)
		if err != nil {
			return err
		}
		gone = tag.RowsAffected()
		rows, err := tx.Query(ctx, `SELECT c.id FROM objects c JOIN objects p ON p.id = c.parent
			WHERE c.deleted_at IS NULL AND p.deleted_at < $1 ORDER BY c.id`, before)
		if err != nil {
			return err
		}
		alive, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		return 0, err
	}
	if len(alive) > 0 {
		return gone, &AliveInTrash{IDs: alive}
	}
	return gone, nil
}

// ExpireAllTrash runs ExpireTrash for every tenant, each as itself, where on says the trash is on for that tenant (nil:
// everywhere). An archived tenant keeps its trash as it is, and so does one with Documents switched off (ADR-25). It
// returns how many objects went in all.
func (db *DB) ExpireAllTrash(ctx context.Context, before time.Time, on func(context.Context) bool) (int64, error) {
	return db.expireAllTrash(ctx, before, on, func(t string, alive *AliveInTrash) error {
		// Something alive in the trash is told with the tenant it lies in, to look at there.
		if alive == nil {
			return nil
		}
		return fmt.Errorf("tenant %s: %w", t, alive)
	})
}

// expireAllTrash is ExpireAllTrash, which hands what each tenant has alive in its trash to alive (nil where it has
// none), and fails with what that answers.
func (db *DB) expireAllTrash(ctx context.Context, before time.Time, on func(context.Context) bool, alive func(string, *AliveInTrash) error) (int64, error) {
	var gone int64
	err := db.ForEachTenant(ctx, func(ctx context.Context) error {
		if on != nil && !on(ctx) {
			return nil
		}
		n, err := db.ExpireTrash(ctx, before)
		gone += n
		t, _ := tenant.From(ctx)
		var held *AliveInTrash
		if errors.As(err, &held) {
			held.Tenant = t
			return alive(t, held)
		}
		if err != nil {
			return err
		}
		return alive(t, nil)
	})
	return gone, err
}

// aliveTold keeps, per tenant, what KeepTrash told last was alive in its trash, so that it tells a set once and again
// only when it changed (T-53): every hour the same objects were an error before.
type aliveTold map[string]string

// tell hands alive to onError when it is not what was told last for the tenant, and forgets the tenant once nothing
// alive is there any more, so that it is told again when it comes back.
func (told aliveTold) tell(t string, alive *AliveInTrash, onError func(error)) error {
	if alive == nil {
		delete(told, t)
		return nil
	}
	if key := strings.Join(alive.IDs, ","); told[t] != key {
		told[t] = key
		onError(alive)
	}
	return nil
}

// KeepTrash empties the trash of every tenant where on says it is on (nil: everywhere) of what lies there longer than
// TrashDays, deletes the entries of the log of every tenant older than it keeps them (ExpireLog), settles the sign-ins
// made beside a change of rights (SettleSignIns, T-85) and deletes the reads of agents after their window
// (ExpireAgentReads), at once and then every so often, until ctx ends. What fails is told to onError
// and tried again next time. Something alive in the trash is told as an *AliveInTrash with its tenant, once per tenant
// and set of objects (T-53): it is no failure of the run, and an administrator repairs it (RepairOrphans).
func (db *DB) KeepTrash(ctx context.Context, every time.Duration, on func(context.Context) bool, onError func(error)) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	told := aliveTold{}
	for {
		if _, err := db.expireAllTrash(ctx, time.Now().Add(-TrashDays*24*time.Hour), on, func(t string, alive *AliveInTrash) error {
			return told.tell(t, alive, onError)
		}); err != nil && ctx.Err() == nil {
			onError(err)
		}
		// Each tenant on its own, and each job of it: one that fails does not keep the others from running.
		if err := db.ForEachTenant(ctx, func(ctx context.Context) error {
			_, expired := db.ExpireLog(ctx)
			_, settled := db.SettleSignIns(ctx)
			return errors.Join(expired, settled, db.ExpireAgentReads(ctx))
		}); err != nil && ctx.Err() == nil {
			onError(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
