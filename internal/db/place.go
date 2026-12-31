// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// Kinds that only set entries apart: a line or a space between them.
const (
	KindLine  = "line"
	KindSpace = "space"
)

// ErrPlace is a move that would put an object where it cannot be: into itself, below itself, or at the top without being
// a collection.
var ErrPlace = errors.New("it cannot go there")

// IsDivider tells whether a kind only sets entries apart.
func IsDivider(kind string) bool { return kind == KindLine || kind == KindSpace }

// CreateDivider puts a line or a space into parent, after the entry named by after or first. Whoever may change the
// parent may add one (ADR-20).
func (db *DB) CreateDivider(ctx context.Context, owner account.User, kind, parent, after string) (Object, error) {
	if !IsDivider(kind) {
		return Object{}, ErrPlace
	}
	p, err := db.Object(ctx, parent, owner.ID)
	if err != nil {
		return Object{}, err
	}
	if err := db.mayDo(ctx, p, owner.ID, ActCreate); err != nil {
		return Object{}, err
	}
	var made Object
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		position, err := place(ctx, tx, parent, after)
		if err != nil {
			return err
		}
		made, err = insertObject(ctx, tx, Object{Kind: kind, Title: kind, Owner: owner.ID, Parent: parent})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE objects SET position = $2 WHERE id = $1", made.ID, position)
		made.Position = position
		return err
	})
	return made, err
}

// DeleteDivider takes a line or a space away. Other objects are not deleted this way.
func (db *DB) DeleteDivider(ctx context.Context, objectID, viewer string) error {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return err
	}
	if !IsDivider(o.Kind) {
		return ErrNotFound
	}
	if err := db.mayDo(ctx, o, viewer, ActDelete); err != nil {
		return err
	}
	_, err = db.pool.Exec(ctx, "DELETE FROM objects WHERE id = $1", objectID)
	return err
}

// place makes room in parent after the entry named by after, or first, and returns the position that is free now. The
// parent is locked, so two moves into it do not take the same place.
func place(ctx context.Context, tx pgx.Tx, parent, after string) (int, error) {
	if parent != "" {
		// FOR NO KEY UPDATE: places in one parent one after the other, and leaves holdSpace (FOR KEY SHARE) free (B-7).
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", parent); err != nil {
			return 0, err
		}
	}
	position := 0
	if after != "" {
		err := tx.QueryRow(ctx, "SELECT position + 1 FROM objects WHERE id = $1 AND parent IS NOT DISTINCT FROM nullif($2, '') AND deleted_at IS NULL", after, parent).Scan(&position)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrNotFound
		}
		if err != nil {
			return 0, err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE objects SET position = position + 1 WHERE parent IS NOT DISTINCT FROM nullif($1, '') AND position >= $2", parent, position)
	return position, err
}

// ErrMoveWidens is a move that would give the mover a right on the object they did not hold: to share it or to manage
// its rights, as the owner of where it goes.
var ErrMoveWidens = fmt.Errorf("%w: there it would be yours to share or to manage, which it is not here; ask whoever manages it to move it", ErrNotAllowed)

// ErrForeignBelow is a move into something private of an object with something of someone else below it: private
// stays private, so it would take that away from its owner (ADR-29).
var ErrForeignBelow = fmt.Errorf("%w: something in it belongs to someone else, and only what is all yours goes into something private", ErrNotAllowed)

// Move puts an object into parent, after the entry named by after or first. Within the parent it lies in, whoever may
// write the object and the parent reorders it; to another place it goes with delete on the object and create on where it
// goes (ADR-36), unless it would give the mover there a right to share or manage it that they do not hold here, since
// the owner of what is above manages it there (ADR-29, 2026-11-19). Only a collection stands at
// the top, private notes stay there, and nothing goes into itself or below itself. Only its owner takes an object into
// something private, and only when everything below it is theirs too; its grants and links end then, and the log keeps
// that.
//
// Everything is decided on the place the object lies in when its row is locked (B-8), and on the way up from where it
// goes as it is under the lock of moves of the spaces it touches (B-12, T-54): a move that finds either changed
// meanwhile by someone else decides again from there. A reordering that finds the object moved away answers ErrMovedElsewhere instead: done again, it would be a
// move back, which nobody asked for (B-12). A deadlock with someone writing below is ErrTryAgain.
func (db *DB) Move(ctx context.Context, objectID, viewer, parent, after string) (Object, error) {
	return db.move(ctx, objectID, viewer, nil, parent, after)
}

// MoveSeen is Move from the place the caller saw the object in, seen ("" for the top), as a browser shows it (B-15):
// when it lies elsewhere now, someone moved it meanwhile, and nothing changes (ErrMovedElsewhere). Without it, a
// reordering from a view that still showed the object where it was moved away from was a move back, which nobody asked
// for: the request names only where it goes.
func (db *DB) MoveSeen(ctx context.Context, objectID, viewer, seen, parent, after string) (Object, error) {
	return db.move(ctx, objectID, viewer, &moveSeen{parent: seen}, parent, after)
}

// moveSeen is what a move saw of its object: where it lay, and for a move an agent proposed into a reviewed place
// (T-124) the digest of everything below it (treeDigest), so a person never takes in what changed after it was
// proposed.
type moveSeen struct {
	parent, tree string
}

func (db *DB) move(ctx context.Context, objectID, viewer string, seen *moveSeen, parent, after string) (Object, error) {
	for attempt := 0; ; attempt++ {
		moved, err := db.moveOnce(ctx, objectID, viewer, seen, parent, after)
		if attempt == 0 && errors.Is(err, errReorderedAway) {
			return Object{}, ErrMovedElsewhere
		}
		if errors.Is(err, errMovedMeanwhile) {
			if attempt < 3 {
				continue
			}
			return Object{}, ErrTryAgain
		}
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "40P01" {
			return Object{}, ErrTryAgain
		}
		return moved, err
	}
}

// ErrTryAgain is a change that met another one at the same moment and gave way (B-8): nothing of it was kept, and doing
// it again works.
var ErrTryAgain = errors.New("someone changed the same at the same moment: nothing was changed, try again")

// ErrMovedElsewhere is a reordering of an object that someone moved to another place meanwhile (B-12): nothing was
// changed, and it is reordered where it lies now.
var ErrMovedElsewhere = errors.New("someone moved it to another place meanwhile: nothing was changed; reorder it where it lies now")

// errMovedMeanwhile is a move that found its object, or the way up from where it goes, in another place than the one it
// decided on.
var errMovedMeanwhile = errors.New("moved meanwhile")

// errReorderedAway is errMovedMeanwhile for a reordering within the parent the object lay in.
var errReorderedAway = fmt.Errorf("%w: it was to be reordered", errMovedMeanwhile)

func (db *DB) moveOnce(ctx context.Context, objectID, viewer string, seen *moveSeen, parent, after string) (Object, error) {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return Object{}, err
	}
	// Where the caller saw it is not where it lies: someone moved it meanwhile (B-15). Under the lock of its row the
	// place is read again, and a move that finds it changed reads the object again, so this holds to the end. Only to
	// whoever may reorder it (write): to a reader the answer would tell whether it lies in a place they may not read
	// (N15 of the team server's look at B-15).
	if seen != nil && seen.parent != o.Parent {
		if err := db.mayDo(ctx, o, viewer, ActWrite); err != nil {
			return Object{}, err
		}
		return Object{}, ErrMovedElsewhere
	}
	// Within its parent, write on the object reorders it; to another place it goes with delete where it is and create
	// where it goes (ADR-36), and only if the move gives the mover no right on it they did not hold (below).
	// In a reviewed place a move of human documentation by an agent waits as a proposal (T-35).
	if err := db.proposeMove(ctx, o, viewer, parent, after); err != nil {
		return Object{}, err
	}
	need := ActDelete
	if parent == o.Parent {
		need = ActWrite
	}
	if err := db.mayDo(ctx, o, viewer, need); err != nil {
		return Object{}, err
	}
	// An agent publishes nothing by moving it (B-5).
	if parent != o.Parent {
		if err := db.agentNoWider(ctx, []string{o.ID}, parent, true); err != nil {
			return Object{}, err
		}
		// Nor does anyone carry a mode of writing past the one of the place it goes to (F1 of ADR-45, T-187).
		if err := db.writingMayMove(ctx, o.ID, viewer, parent); err != nil {
			return Object{}, err
		}
	}
	widens := map[string]bool{}
	if parent != o.Parent {
		for _, a := range []string{ActShare, ActManage} {
			ok, err := db.May(ctx, o.ID, viewer, a)
			if err != nil {
				return Object{}, err
			}
			widens[a] = !ok
		}
	}
	if err := db.guardFile(ctx, o); err != nil {
		return Object{}, err
	}
	if parent == "" && o.Kind != KindCollection {
		return Object{}, ErrPlace
	}
	// A collection moved up to the top becomes a space (B-3).
	if parent == "" && o.Parent != "" {
		if err := maySpace(ctx, viewer); err != nil {
			return Object{}, err
		}
	}
	// The roots of the view Files stand at the top, and nothing else of that area does: a collection there without a
	// root would show nowhere.
	isRoot, err := isFileRoot(ctx, db.pool, objectID)
	if err != nil {
		return Object{}, err
	}
	if o.Area == AreaFiles && (parent == "") != isRoot {
		return Object{}, ErrPlace
	}
	// Private notes stand at the top: inside another collection they would be an odd private island in a shared tree.
	if o.Private && parent != "" {
		return Object{}, ErrPlace
	}
	wasPrivate, err := isPrivate(ctx, db.pool, objectID)
	if err != nil {
		return Object{}, err
	}
	intoPrivate := false
	// The way up from where it goes, as it was decided on: where it goes first, its top last.
	var chain []string
	if parent != "" {
		p, err := db.Object(ctx, parent, viewer)
		if err != nil {
			return Object{}, err
		}
		need := ActCreate
		if parent == o.Parent {
			need = ActWrite
		}
		if err := db.mayDo(ctx, p, viewer, need); err != nil {
			return Object{}, err
		}
		if holdsNothing(p.Kind) || p.Area != o.Area {
			return Object{}, ErrPlace
		}
		top := p
		for x := p; ; {
			if x.ID == objectID {
				return Object{}, ErrPlace
			}
			top = x
			chain = append(chain, x.ID)
			if x.Parent == "" {
				break
			}
			if x, err = db.Object(ctx, x.Parent, viewer); err != nil {
				return Object{}, err
			}
		}
		if top.Private && o.Owner != viewer {
			return Object{}, ErrNotAllowed
		}
		intoPrivate = top.Private && !wasPrivate
	}
	// The spaces of what moves and of where it goes (T-54): where it goes, the top of its way up; at the top, it is a
	// space of its own, which nothing else moves into yet.
	from, to := "", ""
	if parent != o.Parent {
		if from, err = spaceOf(ctx, db.pool, objectID); err != nil {
			return Object{}, err
		}
		if len(chain) > 0 {
			to = chain[len(chain)-1]
		}
	}
	var moved Object
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if after == objectID {
			return ErrPlace
		}
		// Moves to another place go one after the other within the spaces they touch (B-8, T-54): two moves with locks
		// on disjoint rows (A into C, D into something below A) each read the way up without the other's change and
		// together make a loop. Both take the space of A and the space of C, the one of what moves and the one of where
		// it goes: whatever changes the way up from where it goes moves something in its space.
		if parent != o.Parent {
			if err := lockSpaces(ctx, tx, from, to); err != nil {
				return err
			}
			// What moves may have gone into another space meanwhile, with something above it, before the lock was granted:
			// then it decides again with that space (where it goes is checked below, with its way up).
			now, err := spaceOf(ctx, tx, objectID)
			if err != nil {
				return err
			}
			if now != from {
				return errMovedMeanwhile
			}
		}
		// What moves and where it goes are locked in the order of their IDs, so two moves of each into the other wait
		// for each other, and the second finds the first (B-7).
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = ANY ($1::text[]) ORDER BY id FOR NO KEY UPDATE",
			[]string{objectID, parent}); err != nil {
			return err
		}
		// Everything above was decided on the place it lay in when it was read; with its row locked now, that place
		// holds until the end, or the move decides again (B-8).
		var now string
		if err := tx.QueryRow(ctx, "SELECT coalesce(parent, '') FROM objects WHERE id = $1", objectID).Scan(&now); err != nil {
			return err
		}
		if now != o.Parent {
			if parent == o.Parent {
				return errReorderedAway
			}
			return errMovedMeanwhile
		}
		// A proposed move into a reviewed place (T-124): what moves is the same as when the agent proposed it, read
		// with everything below it locked, so no change of it lands between this check and the move.
		if seen != nil && seen.tree != "" {
			if err := lockTree(ctx, tx, objectID); err != nil {
				return err
			}
			digest, err := treeDigest(ctx, tx, objectID)
			if err != nil {
				return err
			}
			if digest != seen.tree {
				return ErrProposalStale
			}
		}
		if parent != "" && parent != o.Parent {
			// Create where it goes, whether that is private, and who reads it there were decided on the way up from there
			// as it was read before; read it again (B-12). Under the lock of moves it holds until the end: every other
			// change of parent is a move, which waits for that lock, or the return of something deleted, whose way up is
			// deleted too, and nothing on this one may be. A deletion takes the lock of moves too: it went before, and the
			// way up shows it, or it waits until this move is done and then takes what it moved (follow-up of B-12).
			var up []string
			var gone bool
			if err := tx.QueryRow(ctx, `WITH RECURSIVE up AS (
					SELECT id, parent, deleted_at, 0 AS depth FROM objects WHERE id = $1
					UNION ALL SELECT p.id, p.parent, p.deleted_at, up.depth + 1 FROM objects p JOIN up ON p.id = up.parent WHERE up.depth < 200
				) SELECT coalesce(array_agg(id ORDER BY depth), '{}'), coalesce(bool_or(deleted_at IS NOT NULL), false) FROM up`,
				parent).Scan(&up, &gone); err != nil {
				return err
			}
			if slices.Contains(up, objectID) {
				return ErrPlace
			}
			if gone || !slices.Equal(up, chain) {
				return errMovedMeanwhile
			}
		}
		if intoPrivate {
			// The whole tree is locked, so nothing new lands anywhere in it and no owner changes while this is checked.
			if err := lockTree(ctx, tx, objectID); err != nil {
				return err
			}
			var foreign bool
			if err := tx.QueryRow(ctx, `WITH RECURSIVE down AS (
					SELECT id, owner FROM objects WHERE id = $1
					UNION ALL SELECT c.id, c.owner FROM objects c JOIN down ON c.parent = down.id
				) SELECT EXISTS (SELECT 1 FROM down WHERE owner <> $2)`, objectID, viewer).Scan(&foreign); err != nil {
				return err
			}
			if foreign {
				return ErrForeignBelow
			}
		}
		// To another place goes only what the mover may delete, everything below it included, as a deletion would
		// (ADR-36: moving is delete where it is and create where it goes).
		if parent != o.Parent {
			if err := mayTakeAll(ctx, tx, objectID, viewer, true); err != nil {
				return err
			}
		}
		// Into a library shared over Samba from somewhere else, nothing goes that holds a file breaking the inheritance:
		// Samba knows rights per folder only (ADR-29, ADR-30).
		if parent != o.Parent && o.Area == AreaFiles {
			shared, err := db.sharedRootOf(ctx, tx, parent)
			if err != nil {
				return err
			}
			if shared != "" {
				if err := perFolder(ctx, tx, objectID); err != nil {
					return err
				}
			}
		}
		// Into another root of the view Files, what moves must fit its quota (T-172): every version of every file below
		// it, the trash included, as an upload there counts them. The tenant uses no more by it.
		if parent != o.Parent && o.Area == AreaFiles && from != to {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
				return err
			}
			size, err := filesBelow(ctx, tx, objectID)
			if err != nil {
				return err
			}
			if err := db.checkRootRoom(ctx, tx, to, size); err != nil {
				return err
			}
		}
		position, err := place(ctx, tx, parent, after)
		if err != nil {
			return err
		}
		// Nothing moves out of a space or into one that is archived meanwhile (B-7).
		if err := holdSpace(ctx, tx, objectID, parent); err != nil {
			return err
		}
		update := func() error {
			var err error
			moved, err = scan(tx.QueryRow(ctx, `UPDATE objects SET parent = nullif($2, ''), position = $3, changed = now() WHERE id = $1 RETURNING `+columns,
				objectID, parent, position))
			return err
		}
		if parent == o.Parent {
			err = update()
		} else {
			// Another place may have more readers (T-67): they begin to read it now, or with the history where the mover
			// sees all of it; who read it before keeps the moment it began to, wherever that was kept. Everything below
			// counts, a break of the inheritance included, as a private level or an agents' ceiling above changes.
			var values func(string) (*time.Time, error)
			if values, err = historyValues(ctx, tx); err == nil {
				err = readersChange(ctx, tx, []string{objectID}, true, values, update)
			}
		}
		if err != nil {
			return err
		}
		// Whoever only deletes an object must not move it under something of their own and so come to share it or
		// manage its rights (the attack of ADR-29, 2026-11-19, under the actions of ADR-36).
		if !intoPrivate {
			for _, a := range []string{ActShare, ActManage} {
				if !widens[a] {
					continue
				}
				var now bool
				if err := tx.QueryRow(ctx, "SELECT object_may($1, $2, $3)", objectID, viewer, a).Scan(&now); err != nil {
					return err
				}
				if now {
					return ErrMoveWidens
				}
			}
			return nil
		}
		return endShares(ctx, tx, objectID, viewer)
	})
	return moved, err
}

// lockMoves makes every change of parent of a tenant wait until this transaction ends, and waits for every one under
// way: the lock of moves of the tenant, taken alone, as a repair of the trash takes it. It is taken before any lock of a
// row and held to the end of the transaction.
func lockMoves(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('underdoc moves ' || coalesce(current_setting('underdoc.tenant', true), '')))")
	return err
}

// lockSpaces makes the changes of parent in the given spaces (collections at the top, by ID) go one after the other,
// as lockGroups does for the nesting of groups (B-8, T-54): a move takes the space of what moves and the space it goes
// into, a deletion the space it deletes in. Each holds the lock of moves of the tenant shared, so lockMoves waits for
// all, and the lock of each space alone, in the order of their IDs, so two moves between the same spaces in opposite
// directions wait for each other instead of each holding one. It is taken before any lock of a row and held to the end
// of the transaction, so the check for a loop reads the way up as every earlier move in these spaces left it; whoever
// takes it checks afterwards that what it read the spaces from still lies in them (spaceOf), since a move that went
// meanwhile may have taken it into another.
//
// Before T-54 a move or a deletion held the lock of the whole tenant: while a space of 10,000 objects was deleted
// (13 s), every move of the tenant waited as long (docs/rights.md).
func lockSpaces(ctx context.Context, tx pgx.Tx, spaces ...string) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtext('underdoc moves ' || coalesce(current_setting('underdoc.tenant', true), '')))"); err != nil {
		return err
	}
	sorted := slices.Compact(slices.Sorted(slices.Values(spaces)))
	for _, space := range sorted {
		if space == "" {
			continue
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('underdoc moves ' || coalesce(current_setting('underdoc.tenant', true), '')), hashtext($1))", space); err != nil {
			return err
		}
	}
	return nil
}

// spaceOf returns the space an object lies in: the collection at the top above it, or itself at the top.
func spaceOf(ctx context.Context, q execer, objectID string) (string, error) {
	var space string
	err := q.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT id, parent, 0 AS depth FROM objects WHERE id = $1
			UNION ALL SELECT p.id, p.parent, up.depth + 1 FROM objects p JOIN up ON p.id = up.parent WHERE up.depth < 200
		) SELECT id FROM up WHERE parent IS NULL`, objectID).Scan(&space)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return space, err
}

// lockTree locks an object and everything below it, at every depth, for the rest of the transaction. Making something
// below a locked object, or moving something into it, waits for the lock (the key its parent refers to), and so does
// changing the owner of a locked object. What came in before the lock was granted shows in the next round, which locks it
// too; when a round finds nothing new, nothing can come in any more until the transaction ends.
//
// It stays FOR UPDATE (B-8): FOR NO KEY UPDATE would let a page made below at that moment in (its row holds its parent
// FOR KEY SHARE), and it would land in private notes (TestGoingPrivateWaitsForWhatComesInBelow). The price: moving a
// whole space into private notes while someone writes in it can end in a deadlock, which the database breaks by refusing
// one of the two; nothing is lost, the move answers ErrTryAgain (409) and is done again by whoever asked for it.
func lockTree(ctx context.Context, tx pgx.Tx, objectID string) error {
	return lockRounds(ctx, tx, objectID, `WITH locked AS (
			SELECT id FROM objects WHERE id IN (
				WITH RECURSIVE down AS (
					SELECT id FROM objects WHERE id = $1
					UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id
				) SELECT id FROM down)
			ORDER BY id FOR UPDATE
		) SELECT coalesce(array_agg(id ORDER BY id), '{}') FROM locked`)
}

// holdTree locks an object and everything alive below it FOR NO KEY UPDATE, round by round as lockTree does, for a
// deletion (follow-up of B-12): making something below waits for it too, since insertObject holds the parent FOR SHARE,
// and so does a move into it, which locks where it goes FOR NO KEY UPDATE; a write in it, which holds its space FOR KEY
// SHARE, does not (B-8). It locks from the top down, each level before the next: whatever locks a place and then
// something in it (an upload a file of the same name, a copy or a move the places beside it) waits for the deletion at
// the place, before it holds anything the deletion still waits for.
func holdTree(ctx context.Context, tx pgx.Tx, objectID string) error {
	return lockRounds(ctx, tx, objectID, `WITH RECURSIVE down AS (
			SELECT id, 0 AS depth FROM objects WHERE id = $1
			UNION ALL SELECT c.id, down.depth + 1 FROM objects c JOIN down ON c.parent = down.id WHERE c.deleted_at IS NULL
		), locked AS (
			SELECT o.id FROM objects o JOIN down ON down.id = o.id ORDER BY down.depth, o.id FOR NO KEY UPDATE OF o
		) SELECT coalesce(array_agg(id ORDER BY id), '{}') FROM locked`)
}

// lockRounds runs a query that locks an object and what lies below it and answers the IDs it locked, sorted, again and
// again until a round finds nothing new: what came in before the lock was granted shows in the next round, which locks
// it too.
func lockRounds(ctx context.Context, tx pgx.Tx, objectID, query string) error {
	var held []string
	for {
		var ids []string
		if err := tx.QueryRow(ctx, query, objectID).Scan(&ids); err != nil {
			return err
		}
		if slices.Equal(ids, held) {
			return nil
		}
		held = ids
	}
}

// endShares takes back every grant and revokes every link on an object and everything below it, as it goes into
// something private, and logs each (ADR-29). The log of something private shows to its owner alone.
func endShares(ctx context.Context, tx pgx.Tx, objectID, actor string) error {
	const down = `WITH RECURSIVE down AS (
			SELECT id FROM objects WHERE id = $1
			UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id
		) `
	if _, err := tx.Exec(ctx, down+`, gone AS (DELETE FROM grants WHERE object IN (SELECT id FROM down) RETURNING object, kind, who, action, value)
		INSERT INTO audit_log (actor, action, object, detail)
		SELECT $2, '`+LogGrant+`', object, btrim(kind || ' ' || who) || ' ' || action || ' ' || value || ' taken back: moved into something private' FROM gone`,
		objectID, actor); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, down+`, gone AS (DELETE FROM share_links WHERE object IN (SELECT id FROM down) RETURNING object, id, mode)
		INSERT INTO audit_log (actor, action, object, detail)
		SELECT $2, '`+LogLinkRevoked+`', object, id || ' ' || mode || ': moved into something private' FROM gone`, objectID, actor)
	return err
}
