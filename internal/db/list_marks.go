// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Changes by agents of lists are visible (T-129, ADR-33), as those of blocks are: every row and every field an agent
// added or changed carries the hint until a person who may change the list checks it or takes it back, one row or field
// at a time; a person's own change of it ends the hint as well. An agent never checks. Since the trash of a list (T-184)
// an agent also moves rows and fields to it (T-185), which a person takes back by restoring (lists_trash.go). The hint is
// on lists of every kind of place; in a reviewed place agents change no list at all (migration 117).

// ErrFieldHasValues is taking back a field an agent made while rows hold values in it: taking it back would take them
// out of every row and every version. Whoever may change the list deletes the field itself.
var ErrFieldHasValues = fmt.Errorf("%w: rows hold values in this field; delete the field yourself to take them out", ErrList)

// ListRowMark is the open change of agents of a row.
type ListRowMark struct {
	// Head is the latest version of agents, which a check names; Base the version before the first, 0 when an agent made
	// the row.
	Head, Base int
	// By is the name of whom the agent works for, At when it changed the row last.
	By string
	At time.Time
	// Wider tells that an agent wrote it after reading what fewer may read than may read here (T-38).
	Wider bool
	// Before are the values of the version Base, as the viewer may see them: nil when an agent made the row or when that
	// version is older than the horizon of the viewer (T-67).
	Before map[string]any
}

// ListFieldMark is the open change of agents of a field.
type ListFieldMark struct {
	// Head counts the changes of agents, which a check names. Made tells that an agent made the field; otherwise Name
	// and Choices are what it was before the first change.
	Head    int
	Made    bool
	Name    string
	Choices []string
	By      string
	At      time.Time
	Wider   bool
}

// noteRow keeps the hint of a change of a row that was just written as the version head: a change of an agent opens or
// extends it, base being the version before (nil when the agent made the row); a person's change ends it.
func noteRow(ctx context.Context, tx pgx.Tx, listID, rowID, viewer string, base *int, head int) error {
	if !requestAgent(ctx) {
		_, err := tx.Exec(ctx, "DELETE FROM list_row_marks WHERE list = $1 AND row_id = $2", listID, rowID)
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO list_row_marks (list, row_id, base, head, wider, author) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant, list, row_id) DO UPDATE SET head = EXCLUDED.head, author = EXCLUDED.author, at = now(),
			wider = list_row_marks.wider OR EXCLUDED.wider`, listID, rowID, base, head, requestWider(ctx), viewer)
	return err
}

// noteField keeps the hint of a change of a field that was just written: a change of an agent opens or extends it,
// before being the field as it was (nil when the agent made it); a person's change ends it.
func noteField(ctx context.Context, tx pgx.Tx, listID, fieldID, viewer string, before *ListField) error {
	if !requestAgent(ctx) {
		_, err := tx.Exec(ctx, "DELETE FROM list_field_marks WHERE list = $1 AND field = $2", listID, fieldID)
		return err
	}
	name, choices := "", []string{}
	if before != nil {
		name, choices = before.Name, before.Choices
	}
	_, err := tx.Exec(ctx, `INSERT INTO list_field_marks (list, field, made, name, choices, wider, author) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (tenant, list, field) DO UPDATE SET head = list_field_marks.head + 1, author = EXCLUDED.author, at = now(),
			wider = list_field_marks.wider OR EXCLUDED.wider`, listID, fieldID, before == nil, name, choices, requestWider(ctx), viewer)
	return err
}

// copyListMarks gives the copy of a list the hints of its original (copying is no check, T-110), each a row or field new
// in the copy, keeping for whom and when; a copy an agent makes is a write of an agent and marks every row and field
// (T-128).
func copyListMarks(ctx context.Context, tx pgx.Tx, from, to, viewer string) error {
	// Only of what the copy has: what lies in the trash of the original stays behind (T-184).
	if _, err := tx.Exec(ctx, `INSERT INTO list_row_marks (list, row_id, base, head, wider, author, at)
		SELECT $2, row_id, NULL, 1, wider, author, at FROM list_row_marks m WHERE list = $1
			AND EXISTS (SELECT 1 FROM list_rows r WHERE r.list = $2 AND r.id = m.row_id)`, from, to); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO list_field_marks (list, field, made, head, wider, author, at)
		SELECT $2, field, true, 1, wider, author, at FROM list_field_marks m WHERE list = $1
			AND EXISTS (SELECT 1 FROM list_fields f WHERE f.list = $2 AND f.id = m.field)`, from, to); err != nil {
		return err
	}
	if !requestAgent(ctx) {
		return nil
	}
	wider := requestWider(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO list_row_marks (list, row_id, base, head, wider, author)
		SELECT $1, id, NULL, version, $2, $3 FROM list_rows WHERE list = $1
		ON CONFLICT (tenant, list, row_id) DO UPDATE SET wider = list_row_marks.wider OR EXCLUDED.wider`, to, wider, viewer); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO list_field_marks (list, field, made, wider, author)
		SELECT $1, id, true, $2, $3 FROM list_fields WHERE list = $1
		ON CONFLICT (tenant, list, field) DO UPDATE SET wider = list_field_marks.wider OR EXCLUDED.wider`, to, wider, viewer)
	return err
}

// liveRowMark and liveFieldMark keep the hints (m) of what is not in the trash of its list (T-184).
const (
	liveRowMark   = `EXISTS (SELECT 1 FROM list_rows r WHERE r.list = m.list AND r.id = m.row_id AND r.deleted_at IS NULL)`
	liveFieldMark = `EXISTS (SELECT 1 FROM list_fields f WHERE f.list = m.list AND f.id = m.field AND f.deleted_at IS NULL)`
)

// ListRowMarks returns the open changes of agents of the named rows of a list the viewer reads, by row, and how many rows
// of the whole list have one.
func (db *DB) ListRowMarks(ctx context.Context, listID, viewer string, rowIDs []string) (map[string]ListRowMark, int, error) {
	if _, err := db.listObject(ctx, listID, viewer); err != nil {
		return nil, 0, err
	}
	horizon, err := db.Horizon(ctx, listID, viewer)
	if err != nil {
		return nil, 0, err
	}
	var total int
	// The hint of a row in the trash waits with it (T-184) and counts for none.
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM list_row_marks m WHERE list = $1 AND "+liveRowMark, listID).Scan(&total); err != nil {
		return nil, 0, err
	}
	marks := map[string]ListRowMark{}
	rows, err := db.pool.Query(ctx, `SELECT m.row_id, m.head, coalesce(m.base, 0), coalesce(a.name, m.author), m.at, m.wider,
			CASE WHEN h.at >= $3 THEN h.data END
		FROM list_row_marks m LEFT JOIN accounts a ON a.id = m.author
		LEFT JOIN list_row_history h ON h.list = m.list AND h.row_id = m.row_id AND h.version = m.base
		WHERE m.list = $1 AND m.row_id = ANY($2) AND `+liveRowMark, listID, nonNil(rowIDs), horizon)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var row string
		var m ListRowMark
		if err := rows.Scan(&row, &m.Head, &m.Base, &m.By, &m.At, &m.Wider, &m.Before); err != nil {
			rows.Close()
			return nil, 0, err
		}
		marks[row] = m
	}
	return marks, total, rows.Err()
}

// ListFieldMarks returns the open changes of agents of the fields of a list the viewer reads, by field.
func (db *DB) ListFieldMarks(ctx context.Context, listID, viewer string) (map[string]ListFieldMark, error) {
	if _, err := db.listObject(ctx, listID, viewer); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT m.field, m.head, m.made, m.name, m.choices, coalesce(a.name, m.author), m.at, m.wider
		FROM list_field_marks m LEFT JOIN accounts a ON a.id = m.author WHERE m.list = $1 AND `+liveFieldMark, listID)
	if err != nil {
		return nil, err
	}
	marks := map[string]ListFieldMark{}
	for rows.Next() {
		var field string
		var m ListFieldMark
		if err := rows.Scan(&field, &m.Head, &m.Made, &m.Name, &m.Choices, &m.By, &m.At, &m.Wider); err != nil {
			rows.Close()
			return nil, err
		}
		marks[field] = m
	}
	return marks, rows.Err()
}

// reviewList runs a check or a taking back of a person in the browser who may change the list, on the open change of
// agents that head names; any other is ErrStale, and none ErrNotFound, as is one of what lies in the trash (live).
func (db *DB) reviewList(ctx context.Context, listID, viewer, table, column, live, item string, head int, do func(tx pgx.Tx) error) error {
	// People check and take back in every mode of a place, also where only agents write (T-187); an agent's request
	// stays one, and is refused below.
	ctx = reviewing(ctx)
	return db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		// Asked after the list is found: to a stranger's agent it is not there.
		if err := browserSession(ctx, viewer); err != nil {
			return err
		}
		var open int
		err := tx.QueryRow(ctx, "SELECT head FROM "+table+" m WHERE list = $1 AND "+column+" = $2 AND "+live+" FOR UPDATE", listID, item).Scan(&open)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if open != head {
			return ErrStale
		}
		return do(tx)
	})
}

// CheckListRow marks the open change of agents of a row as checked: the hint goes. Where the change was marked as
// written after reading narrower content and the viewer's own agent wrote it, the window of what that agent read ends
// too, as with a block (CheckChange, T-38, T-153): the person saw what came of it.
func (db *DB) CheckListRow(ctx context.Context, listID, rowID, viewer string, head int) error {
	return db.reviewList(ctx, listID, viewer, "list_row_marks", "row_id", liveRowMark, rowID, head, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM agent_reads WHERE account = $1
			AND EXISTS (SELECT 1 FROM list_row_marks m JOIN list_row_history v ON v.list = m.list AND v.row_id = m.row_id
				AND v.version > coalesce(m.base, 0) AND v.version <= m.head AND v.agent AND v.author = $1
				WHERE m.list = $2 AND m.row_id = $3 AND m.wider)`, viewer, listID, rowID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM list_row_marks WHERE list = $1 AND row_id = $2", listID, rowID)
		return err
	})
}

// TakeBackListRow undoes the open change of agents of a row as the viewer: the values before come back as a new version,
// a row an agent made goes to the trash of the list, with its hint, as the viewer deleted it. It is the viewer's own change, so the hint goes; it never brings back values older than
// the horizon of the viewer (T-67).
func (db *DB) TakeBackListRow(ctx context.Context, listID, rowID, viewer string, head int) error {
	horizon, err := db.Horizon(ctx, listID, viewer)
	if err != nil {
		return err
	}
	return db.reviewList(ctx, listID, viewer, "list_row_marks", "row_id", liveRowMark, rowID, head, func(tx pgx.Tx) error {
		var base *int
		if err := tx.QueryRow(ctx, "SELECT base FROM list_row_marks WHERE list = $1 AND row_id = $2", listID, rowID).Scan(&base); err != nil {
			return err
		}
		if base == nil {
			// Into the trash, not for good: whatever is deleted stays a while (T-185).
			if err := trashRow(ctx, tx, listID, rowID, viewer); err != nil {
				return err
			}
			return touchList(ctx, tx, listID)
		}
		var data map[string]any
		var at time.Time
		if err := tx.QueryRow(ctx, "SELECT data, at FROM list_row_history WHERE list = $1 AND row_id = $2 AND version = $3", listID, rowID, *base).
			Scan(&data, &at); err != nil {
			return err
		}
		if at.Before(horizon) {
			return ErrOlderThanHorizon
		}
		var version int
		if err := tx.QueryRow(ctx, `UPDATE list_rows SET data = $3, version = version + 1, changed_by = $4, changed = now()
			WHERE list = $1 AND id = $2 RETURNING version`, listID, rowID, data, viewer).Scan(&version); err != nil {
			return err
		}
		if err := keepVersion(ctx, tx, listID, rowID); err != nil {
			return err
		}
		if err := noteRow(ctx, tx, listID, rowID, viewer, base, version); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
}

// CheckListField marks the open change of agents of a field as checked: the hint goes, and with it the window of what
// the viewer's own agent read, as for a row (CheckListRow); a field keeps no versions, so whom the agent worked for last
// stands for who wrote it.
func (db *DB) CheckListField(ctx context.Context, listID, fieldID, viewer string, head int) error {
	return db.reviewList(ctx, listID, viewer, "list_field_marks", "field", liveFieldMark, fieldID, head, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM agent_reads WHERE account = $1
			AND EXISTS (SELECT 1 FROM list_field_marks WHERE list = $2 AND field = $3 AND wider AND author = $1)`,
			viewer, listID, fieldID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM list_field_marks WHERE list = $1 AND field = $2", listID, fieldID)
		return err
	})
}

// TakeBackListField undoes the open change of agents of a field as the viewer: its name and choices before come back,
// a field an agent made goes to the trash of the list, with its hint, while no row holds a value in it
// (ErrFieldHasValues).
func (db *DB) TakeBackListField(ctx context.Context, listID, fieldID, viewer string, head int) error {
	return db.reviewList(ctx, listID, viewer, "list_field_marks", "field", liveFieldMark, fieldID, head, func(tx pgx.Tx) error {
		var made bool
		f := ListField{ID: fieldID}
		if err := tx.QueryRow(ctx, `SELECT m.made, m.name, m.choices, f.type FROM list_field_marks m
			JOIN list_fields f ON f.list = m.list AND f.id = m.field WHERE m.list = $1 AND m.field = $2`, listID, fieldID).
			Scan(&made, &f.Name, &f.Choices, &f.Type); err != nil {
			return err
		}
		if made {
			var held bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM list_rows WHERE list = $1 AND data ? $2::text)", listID, fieldID).Scan(&held); err != nil {
				return err
			}
			if held {
				return ErrFieldHasValues
			}
			// Into the trash with what older versions hold of it, not for good (T-185).
			if err := trashField(ctx, tx, listID, fieldID, viewer); err != nil {
				return err
			}
			return touchList(ctx, tx, listID)
		}
		if err := checkField(&f); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE list_fields SET name = $3, choices = $4 WHERE list = $1 AND id = $2", listID, fieldID, f.Name, f.Choices); err != nil {
			return sameName(err)
		}
		if err := noteField(ctx, tx, listID, fieldID, viewer, nil); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
}
