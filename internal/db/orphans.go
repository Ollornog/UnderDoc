// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// A deletion at the same moment as making or moving something below it left that alive below something in the trash,
// before the follow-up of B-12 (B-13): no tree shows it there, and it holds what lies above it in the trash, which can
// then never go (ExpireTrash tells it). RepairOrphans puts each such object into the trash after its place (T-52).

// LogOrphan is an object alive below something in the trash that a repair put into the trash (T-52), each kept.
const LogOrphan = "into the trash after its place"

// Orphan is an object alive below something in the trash.
type Orphan struct {
	ID, Title string
	// Parent and ParentTitle name what it lies in, which is in the trash.
	Parent, ParentTitle string
	// DeletedBy is the account that deleted its place, and the one a repair names as having deleted it; DeletedByName its
	// name.
	DeletedBy, DeletedByName string
	// Objects is how many objects alive a repair put into the trash with it, itself included; 0 in a list.
	Objects int64
}

// orphans selects every object alive whose parent is in the trash, with whoever deleted that parent (its owner where a
// deletion named nobody), in the order of their IDs.
const orphans = `SELECT c.id, c.title, p.id, p.title, coalesce(p.deleted_by, c.owner),
		coalesce((SELECT a.name FROM accounts a WHERE a.id = coalesce(p.deleted_by, c.owner)), coalesce(p.deleted_by, c.owner))
	FROM objects c JOIN objects p ON p.id = c.parent
	WHERE c.deleted_at IS NULL AND p.deleted_at IS NOT NULL ORDER BY c.id`

func scanOrphans(rows pgx.Rows) ([]Orphan, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Orphan, error) {
		var o Orphan
		err := row.Scan(&o.ID, &o.Title, &o.Parent, &o.ParentTitle, &o.DeletedBy, &o.DeletedByName)
		return o, err
	})
}

// Orphans lists the objects alive below something in the trash, of the tenant of ctx. It is for whoever runs the
// instance and for its administrators, who see every title of the tenant anyway; the caller checks that.
func (db *DB) Orphans(ctx context.Context) ([]Orphan, error) {
	rows, err := db.pool.Query(ctx, orphans)
	if err != nil {
		return nil, err
	}
	return scanOrphans(rows)
}

// RepairOrphans puts every object alive below something in the trash into the trash, with everything alive below it, as
// deleted by whoever deleted its place and at this moment: not at the moment of its place, whose 30 days may be over
// before its owner ever saw it in the trash (T-52). It shows in the trash of that person and of its owner, as something
// deleted on its own, comes back where it lay once its place is back, and keeps its place from going for good until its
// own time is over. Each is logged, with actor as the one who repaired it ("" for the command line). It returns what it
// put into the trash; the tenant is that of ctx.
//
// It goes as a deletion goes: under the lock of moves, its place held so it cannot come back meanwhile, and its tree
// held round by round, so nothing made or moved below it at that moment stays alive below it.
func (db *DB) RepairOrphans(ctx context.Context, actor string) ([]Orphan, error) {
	var repaired []Orphan
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := lockMoves(ctx, tx); err != nil {
			return err
		}
		// Its place is held FOR SHARE: a restore of it waits, and one that came first leaves it no orphan any more.
		rows, err := tx.Query(ctx, orphans+` FOR NO KEY UPDATE OF c FOR SHARE OF p`)
		if err != nil {
			return err
		}
		found, err := scanOrphans(rows)
		if err != nil {
			return err
		}
		repaired = nil
		for _, o := range found {
			if err := holdTree(ctx, tx, o.ID); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `WITH RECURSIVE down AS (
					SELECT id FROM objects WHERE id = $1 AND deleted_at IS NULL
					UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE c.deleted_at IS NULL
				) UPDATE objects SET deleted_at = now(), deleted_by = $2 WHERE id IN (SELECT id FROM down)`, o.ID, o.DeletedBy)
			if err != nil {
				return err
			}
			o.Objects = tag.RowsAffected()
			detail := fmt.Sprintf("lay alive in %q (%s), which %s deleted; %d objects into the trash", o.ParentTitle, o.Parent, o.DeletedByName, o.Objects)
			if len([]rune(detail)) > 1000 {
				detail = string([]rune(detail)[:1000])
			}
			if _, err := tx.Exec(ctx, "INSERT INTO audit_log (actor, action, object, detail) VALUES ($1, $2, $3, $4)",
				actor, LogOrphan, o.ID, detail); err != nil {
				return err
			}
			repaired = append(repaired, o)
		}
		return nil
	})
	// A deadlock with a change at the same moment kept nothing: it goes again.
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "40P01" {
		return nil, ErrTryAgain
	}
	if err != nil {
		return nil, err
	}
	return repaired, nil
}
