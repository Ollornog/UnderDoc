// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// The trash of a list (T-184, docs/lists.md#the-trash-of-a-list): a row or a field that is deleted stays until it is
// restored, the trash is emptied, or its time is up. A row keeps its versions and its hint of AI. A field keeps its
// values, moved out of the data of the rows and of every version (migration 152), so nothing that reads a list shows
// them; restoring moves them back. Whoever may change the list deletes and restores, and only who may delete the list
// empties its trash. An agent deletes too (T-185), with the hint Deleted by AI until a person checks it or takes it back
// by restoring; an agent neither reads, restores nor empties the trash. People check and take back what agents deleted
// in every mode of a place, also where only agents write (T-187). Somebody who began to read the list after something
// was deleted neither sees nor restores it (T-67).

// DefaultListTrashDays is how long a deleted row or field stays unless the instance says otherwise.
const DefaultListTrashDays = 30

// SetListTrashDays sets how many days a deleted row or field of a list stays; call it before serving.
func (db *DB) SetListTrashDays(days int) { db.listTrashDays = days }

// ListTrashDays is how many days a deleted row or field of a list stays.
func (db *DB) ListTrashDays() int {
	if db.listTrashDays > 0 {
		return db.listTrashDays
	}
	return DefaultListTrashDays
}

// trashRow marks a row as deleted by viewer, and by an agent where the request is one. Its versions and its hint stay.
func trashRow(ctx context.Context, tx pgx.Tx, listID, rowID, viewer string) error {
	tag, err := tx.Exec(ctx, `UPDATE list_rows SET deleted_at = now(), deleted_by = $3, deleted_agent = request_agent()
		WHERE list = $1 AND id = $2 AND deleted_at IS NULL`,
		listID, rowID, viewer)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// trashField marks a field as deleted by viewer, and by an agent where the request is one, and moves its values out of
// the data of every row and version.
func trashField(ctx context.Context, tx pgx.Tx, listID, fieldID, viewer string) error {
	tag, err := tx.Exec(ctx, `UPDATE list_fields SET deleted_at = now(), deleted_by = $3, deleted_agent = request_agent()
		WHERE list = $1 AND id = $2 AND deleted_at IS NULL`,
		listID, fieldID, viewer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	for _, move := range []string{
		`UPDATE list_rows SET trashed = trashed || jsonb_build_object($2::text, data->$2::text), data = data - $2::text
			WHERE list = $1 AND data ? $2::text`,
		`UPDATE list_row_history SET trashed = trashed || jsonb_build_object($2::text, data->$2::text), data = data - $2::text
			WHERE list = $1 AND data ? $2::text`,
	} {
		if _, err := tx.Exec(ctx, move, listID, fieldID); err != nil {
			return err
		}
	}
	return nil
}

// TrashedRow is a row in the trash of its list.
type TrashedRow struct {
	ListRow
	DeletedBy string
	DeletedAt time.Time
	// Marked tells that it still has a hint of AI nobody checked; ByAI that an agent deleted it and nobody checked that.
	Marked, ByAI bool
}

// TrashedField is a field in the trash of its list.
type TrashedField struct {
	ListField
	DeletedBy string
	DeletedAt time.Time
	Marked    bool
	ByAI      bool
}

// ListTrash is the trash of a list as somebody sees it: a page of rows and the fields, the newest first.
type ListTrash struct {
	Rows   []TrashedRow
	Fields []TrashedField
	// RowCount is how many rows the trash holds that the reader sees, of which Rows is a page; ByAI how many rows and
	// fields of it an agent deleted and nobody checked.
	RowCount, ByAI int
	// Now is the moment of this reading, which emptying names, so nothing deleted after it goes unseen.
	Now time.Time
}

// listTrashReader checks who reads the trash: a person who may change the list, also as one who reviews where only
// agents write (T-187), and its horizon.
func (db *DB) listTrashReader(ctx context.Context, listID, viewer string) (time.Time, error) {
	o, err := db.listObject(ctx, listID, viewer)
	if err != nil {
		return time.Time{}, err
	}
	// Asked after the list is found: to a stranger's agent it is not there.
	if err := noAgent(ctx); err != nil {
		return time.Time{}, err
	}
	if err := db.mayDo(reviewing(ctx), o, viewer, ActWrite); err != nil {
		return time.Time{}, err
	}
	return db.Horizon(ctx, listID, viewer)
}

// listTrashRestorer checks who restores from the trash: a person who may change the list, or one who may only review
// it, where only agents write (T-187), who then takes back only what an agent deleted (onlyAI). It returns the context
// to change the list with.
func (db *DB) listTrashRestorer(ctx context.Context, listID, viewer string) (context.Context, time.Time, bool, error) {
	horizon, err := db.listTrashReader(ctx, listID, viewer)
	if err != nil {
		return ctx, horizon, false, err
	}
	o, err := db.listObject(ctx, listID, viewer)
	if err != nil {
		return ctx, horizon, false, err
	}
	if err := db.mayDo(ctx, o, viewer, ActWrite); err == nil {
		return ctx, horizon, false, nil
	} else if !errors.Is(err, ErrAgentsOnly) {
		return ctx, horizon, false, err
	}
	return reviewing(ctx), horizon, true, nil
}

// ReadListTrash returns the trash of a list, the rows from offset on, at most MaxListPage.
func (db *DB) ReadListTrash(ctx context.Context, listID, viewer string, offset int) (ListTrash, error) {
	var t ListTrash
	horizon, err := db.listTrashReader(ctx, listID, viewer)
	if err != nil {
		return t, err
	}
	if t.Now, err = db.Now(ctx); err != nil {
		return t, err
	}
	const seen = "list = $1 AND deleted_at IS NOT NULL AND deleted_at >= $2"
	if err := db.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM list_rows WHERE `+seen+`),
			(SELECT count(*) FROM list_rows WHERE `+seen+` AND deleted_agent) + (SELECT count(*) FROM list_fields WHERE `+seen+` AND deleted_agent)`,
		listID, horizon).Scan(&t.RowCount, &t.ByAI); err != nil {
		return t, err
	}
	rows, err := db.pool.Query(ctx, `SELECT r.id, r.version, r.data, r.created_by, r.created, r.changed_by, r.changed,
			coalesce(a.name, r.deleted_by), r.deleted_at,
			EXISTS (SELECT 1 FROM list_row_marks m WHERE m.list = r.list AND m.row_id = r.id), r.deleted_agent
		FROM list_rows r LEFT JOIN accounts a ON a.id = r.deleted_by
		WHERE r.list = $1 AND r.deleted_at IS NOT NULL AND r.deleted_at >= $2
		ORDER BY r.deleted_at DESC, r.position, r.id OFFSET $3 LIMIT $4`, listID, horizon, max(offset, 0), MaxListPage)
	if err != nil {
		return t, err
	}
	if t.Rows, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (TrashedRow, error) {
		var r TrashedRow
		err := row.Scan(&r.ID, &r.Version, &r.Data, &r.CreatedBy, &r.Created, &r.ChangedBy, &r.Changed, &r.DeletedBy, &r.DeletedAt, &r.Marked, &r.ByAI)
		return r, err
	}); err != nil {
		return t, err
	}
	fields, err := db.pool.Query(ctx, `SELECT f.id, f.name, f.type, f.choices, coalesce(a.name, f.deleted_by), f.deleted_at,
			EXISTS (SELECT 1 FROM list_field_marks m WHERE m.list = f.list AND m.field = f.id), f.deleted_agent
		FROM list_fields f LEFT JOIN accounts a ON a.id = f.deleted_by
		WHERE f.list = $1 AND f.deleted_at IS NOT NULL AND f.deleted_at >= $2
		ORDER BY f.deleted_at DESC, f.position, f.id LIMIT $3`, listID, horizon, MaxListPage)
	if err != nil {
		return t, err
	}
	t.Fields, err = pgx.CollectRows(fields, func(row pgx.CollectableRow) (TrashedField, error) {
		var f TrashedField
		err := row.Scan(&f.ID, &f.Name, &f.Type, &f.Choices, &f.DeletedBy, &f.DeletedAt, &f.Marked, &f.ByAI)
		return f, err
	})
	return t, err
}

// CountListTrash is how many rows and fields the trash of a list holds for a person who may change or review it, and how
// many of them an agent deleted and nobody checked (T-185); 0 for anyone else, who is shown no trash.
func (db *DB) CountListTrash(ctx context.Context, listID, viewer string) (n, byAI int, err error) {
	horizon, err := db.listTrashReader(ctx, listID, viewer)
	if errors.Is(err, ErrNotAllowed) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	err = db.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE deleted_agent) FROM (
			SELECT deleted_agent FROM list_rows WHERE list = $1 AND deleted_at >= $2
			UNION ALL SELECT deleted_agent FROM list_fields WHERE list = $1 AND deleted_at >= $2) x`, listID, horizon).Scan(&n, &byAI)
	return n, byAI, err
}

// RestoreListRow brings a row back from the trash, with all its versions and its hint of AI; for one an agent deleted it
// is Take back (T-185).
func (db *DB) RestoreListRow(ctx context.Context, listID, rowID, viewer string) error {
	ctx, horizon, onlyAI, err := db.listTrashRestorer(ctx, listID, viewer)
	if err != nil {
		return err
	}
	return db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		if err := deletedByAgent(ctx, tx, "list_rows", listID, rowID, horizon, onlyAI); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM list_rows WHERE list = $1 AND deleted_at IS NULL", listID).Scan(&count); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE list_rows SET deleted_at = NULL, deleted_by = '', deleted_agent = false WHERE list = $1 AND id = $2
			AND deleted_at IS NOT NULL AND deleted_at >= $3`, listID, rowID, horizon)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if count >= MaxListRows {
			return ErrTooMany
		}
		return touchList(ctx, tx, listID)
	})
}

// RestoreListField brings a field back from the trash, with its values in every row and version. A field of the same
// name made meanwhile has to be renamed first. For one an agent deleted it is Take back (T-185).
func (db *DB) RestoreListField(ctx context.Context, listID, fieldID, viewer string) error {
	ctx, horizon, onlyAI, err := db.listTrashRestorer(ctx, listID, viewer)
	if err != nil {
		return err
	}
	return db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		if err := deletedByAgent(ctx, tx, "list_fields", listID, fieldID, horizon, onlyAI); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM list_fields WHERE list = $1 AND deleted_at IS NULL", listID).Scan(&count); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE list_fields SET deleted_at = NULL, deleted_by = '', deleted_agent = false WHERE list = $1 AND id = $2
			AND deleted_at IS NOT NULL AND deleted_at >= $3`, listID, fieldID, horizon)
		if err != nil {
			return sameName(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if count >= MaxListFields {
			return ErrTooMany
		}
		for _, back := range []string{
			`UPDATE list_rows SET data = data || jsonb_build_object($2::text, trashed->$2::text), trashed = trashed - $2::text
				WHERE list = $1 AND trashed ? $2::text`,
			`UPDATE list_row_history SET data = data || jsonb_build_object($2::text, trashed->$2::text), trashed = trashed - $2::text
				WHERE list = $1 AND trashed ? $2::text`,
		} {
			if _, err := tx.Exec(ctx, back, listID, fieldID); err != nil {
				return err
			}
		}
		return touchList(ctx, tx, listID)
	})
}

// deletedByAgent holds a row or field of the trash (table) for a restore or a check, and refuses one an agent did not
// delete where onlyAI says the person only reviews there: what a person deleted stays where only agents write. One
// that is not in the trash the viewer sees is ErrNotFound.
func deletedByAgent(ctx context.Context, tx pgx.Tx, table, listID, itemID string, horizon time.Time, onlyAI bool) error {
	var byAI bool
	err := tx.QueryRow(ctx, "SELECT deleted_agent FROM "+table+` WHERE list = $1 AND id = $2
		AND deleted_at IS NOT NULL AND deleted_at >= $3 FOR UPDATE`, listID, itemID, horizon).Scan(&byAI)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err == nil && onlyAI && !byAI {
		err = ErrAgentsOnly
	}
	return err
}

// CheckListTrashRow marks the deletion of a row by an agent as checked: the hint goes, the row stays in the trash. Only a
// person in the browser who may change or review the list does this.
func (db *DB) CheckListTrashRow(ctx context.Context, listID, rowID, viewer string) error {
	return db.checkListTrash(ctx, "list_rows", listID, rowID, viewer)
}

// CheckListTrashField marks the deletion of a field by an agent as checked, as CheckListTrashRow does for a row.
func (db *DB) CheckListTrashField(ctx context.Context, listID, fieldID, viewer string) error {
	return db.checkListTrash(ctx, "list_fields", listID, fieldID, viewer)
}

func (db *DB) checkListTrash(ctx context.Context, table, listID, itemID, viewer string) error {
	horizon, err := db.listTrashReader(ctx, listID, viewer)
	if err != nil {
		return err
	}
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	return db.listChange(reviewing(ctx), listID, viewer, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE "+table+` SET deleted_agent = false WHERE list = $1 AND id = $2
			AND deleted_at IS NOT NULL AND deleted_at >= $3 AND deleted_agent`, listID, itemID, horizon)
		if err == nil && tag.RowsAffected() == 0 {
			err = ErrNotFound
		}
		return err
	})
}

// EmptyListTrash takes away for good what the person sees in the trash of a list and what was deleted at or before
// before, the moment of the reading they saw (ReadListTrash). Only a person signed in in the browser who may change and
// delete the list does this.
func (db *DB) EmptyListTrash(ctx context.Context, listID, viewer string, before time.Time) error {
	o, err := db.listObject(ctx, listID, viewer)
	if err != nil {
		return err
	}
	// Asked after the list is found: to a stranger's agent it is not there.
	if err := browserSession(ctx, viewer); err != nil {
		return err
	}
	if err := db.mayDo(ctx, o, viewer, ActDelete); err != nil {
		return err
	}
	if before.IsZero() {
		return ErrList
	}
	horizon, err := db.Horizon(ctx, listID, viewer)
	if err != nil {
		return err
	}
	return db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		return purgeListTrash(ctx, tx, listID, horizon, before)
	})
}

// purgeListTrash takes away for good the rows and fields of a list deleted from from to to, both included; the caller
// holds the lock on the list. The values of a field go out of the trashed values of every row and version.
func purgeListTrash(ctx context.Context, tx pgx.Tx, listID string, from, to time.Time) error {
	const gone = "list = $1 AND deleted_at IS NOT NULL AND deleted_at >= $2 AND deleted_at <= $3"
	if _, err := tx.Exec(ctx, "DELETE FROM list_rows WHERE "+gone, listID, from, to); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, "DELETE FROM list_fields WHERE "+gone+" RETURNING id", listID, from, to)
	if err != nil {
		return err
	}
	fields, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(fields) == 0 {
		return err
	}
	for _, strip := range []string{
		"UPDATE list_rows SET trashed = trashed - $2::text[] WHERE list = $1 AND trashed ?| $2::text[]",
		"UPDATE list_row_history SET trashed = trashed - $2::text[] WHERE list = $1 AND trashed ?| $2::text[]",
	} {
		if _, err := tx.Exec(ctx, strip, listID, fields); err != nil {
			return err
		}
	}
	return nil
}

// ExpireListTrash takes away for good what was deleted from the lists of the tenant of ctx before the given moment, one
// list at a time. The trash of a list in an archived space waits, as that of the space does (B-6), and so does that of a
// list which is in the trash of objects itself.
func (db *DB) ExpireListTrash(ctx context.Context, before time.Time) error {
	rows, err := db.pool.Query(ctx, `SELECT o.id FROM objects o WHERE o.deleted_at IS NULL AND NOT object_archived(o.id) AND (
			EXISTS (SELECT 1 FROM list_rows r WHERE r.list = o.id AND r.deleted_at <= $1)
			OR EXISTS (SELECT 1 FROM list_fields f WHERE f.list = o.id AND f.deleted_at <= $1))
		ORDER BY o.id`, before)
	if err != nil {
		return err
	}
	lists, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var failed error
	for _, listID := range lists {
		err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
			// Archived meanwhile, it waits; gone or in the trash meanwhile, too.
			if err := holdSpace(ctx, tx, listID); err != nil {
				return err
			}
			var deleted bool
			err := tx.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM objects WHERE id = $1 FOR NO KEY UPDATE", listID).Scan(&deleted)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && deleted {
				return nil
			}
			if err != nil {
				return err
			}
			return purgeListTrash(ctx, tx, listID, time.Time{}, before)
		})
		if errors.Is(err, ErrArchived) {
			continue
		}
		failed = errors.Join(failed, err)
	}
	return failed
}

// KeepListTrash empties, at once and then every so often until ctx ends, what lies in the trash of the lists of every
// tenant longer than ListTrashDays, where on says lists are on for it (nil: everywhere).
func (db *DB) KeepListTrash(ctx context.Context, every time.Duration, on func(context.Context) bool, onError func(error)) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := db.ForEachTenant(ctx, func(ctx context.Context) error {
			if on != nil && !on(ctx) {
				return nil
			}
			now, err := db.Now(ctx)
			if err != nil {
				return err
			}
			return db.ExpireListTrash(ctx, now.Add(-time.Duration(db.ListTrashDays())*24*time.Hour))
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
