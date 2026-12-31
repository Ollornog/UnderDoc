// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// must0 stops the test where a step of its setup fails.
func must0(err error) {
	if err != nil {
		panic(err)
	}
}

// dump is everything the parts of a test see of something, to look for a marker in.
func dump(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// exported is the content of a list as an export reads it.
func exported(t *testing.T, db *DB, ctx context.Context, listID string) string {
	t.Helper()
	shared, private, err := db.Everything(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range private {
		shared = append(shared, p.Node)
	}
	var find func(nodes []*Node) *Node
	find = func(nodes []*Node) *Node {
		for _, n := range nodes {
			if n.ID == listID {
				return n
			}
			if found := find(n.Kids); found != nil {
				return found
			}
		}
		return nil
	}
	n := find(shared)
	if n == nil || n.List == nil {
		t.Fatalf("the list %s is not in the export", listID)
	}
	return dump(t, n.List)
}

// TestARowInTheTrashComesBack: a deleted row is nowhere a reader of the list looks, and restoring brings it back with
// every version and its hint of AI, which is checked and taken back as before (T-184).
func TestARowInTheTrashComesBack(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	row := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Goneword one")))
	kept := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Stays")))
	row = must(db.ChangeListRow(person, list.ID, row.ID, anna.ID, row.Version, raw(item.ID, "Goneword two")))
	row = must(db.ChangeListRow(agent, list.ID, row.ID, anna.ID, row.Version, raw(item.ID, "Goneword three")))

	if err := db.DeleteListRow(agent, list.ID, row.ID, anna.ID); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent deletes a row: %v", err)
	}
	if err := db.DeleteListRow(person, list.ID, row.ID, anna.ID); err != nil {
		t.Fatal(err)
	}

	// Nowhere.
	rows, total, err := db.ListRows(person, list.ID, anna.ID, firstRows)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != kept.ID {
		t.Errorf("the rows after deleting: %+v %d %v", rows, total, err)
	}
	marks, marked, err := db.ListRowMarks(person, list.ID, anna.ID, []string{row.ID})
	if err != nil || marked != 0 || len(marks) != 0 {
		t.Errorf("the hint of a row in the trash: %+v %d %v", marks, marked, err)
	}
	if pages := must(db.PagesToCheck(person, anna.ID)); slices.Contains(pages, list.ID) {
		t.Error("a list whose only hint is in the trash is still to check")
	}
	if seen := exported(t, db, ctx, list.ID); strings.Contains(seen, "Goneword") {
		t.Errorf("an export holds a row of the trash: %s", seen)
	}
	copied := must(db.Copy(person, list.ID, anna.ID, list.Parent, ""))
	if got, n, err := db.ListRows(person, copied.ID, anna.ID, firstRows); err != nil || n != 1 || strings.Contains(dump(t, got), "Goneword") {
		t.Errorf("a copy holds a row of the trash: %+v %d %v", got, n, err)
	}
	for who, call := range map[string]error{
		"a change": func() error {
			_, err := db.ChangeListRow(person, list.ID, row.ID, anna.ID, row.Version, raw(item.ID, "x"))
			return err
		}(),
		"the history":   func() error { _, err := db.ListRowHistory(person, list.ID, row.ID, anna.ID); return err }(),
		"a check":       db.CheckListRow(person, list.ID, row.ID, anna.ID, row.Version),
		"a taking back": db.TakeBackListRow(person, list.ID, row.ID, anna.ID, row.Version),
		"deleted twice": db.DeleteListRow(person, list.ID, row.ID, anna.ID),
	} {
		if !errors.Is(call, ErrNotFound) {
			t.Errorf("%s of a row in the trash: %v", who, call)
		}
	}

	trash, err := db.ReadListTrash(person, list.ID, anna.ID, 0)
	if err != nil || trash.RowCount != 1 || len(trash.Rows) != 1 || trash.Rows[0].ID != row.ID || !trash.Rows[0].Marked ||
		trash.Rows[0].DeletedBy != "Anna Berg" || trash.Rows[0].Data[item.ID] != "Goneword three" || len(trash.Fields) != 0 {
		t.Fatalf("the trash: %+v %v", trash, err)
	}
	if n := must(db.CountListTrash(person, list.ID, anna.ID)); n != 1 {
		t.Errorf("counted %d", n)
	}

	if err := db.RestoreListRow(person, list.ID, row.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if history := must(db.ListRowHistory(person, list.ID, row.ID, anna.ID)); len(history) != 3 || history[2].Data[item.ID] != "Goneword one" || !history[0].Agent {
		t.Errorf("the versions after restoring: %+v", history)
	}
	marks, marked, err = db.ListRowMarks(person, list.ID, anna.ID, []string{row.ID})
	if err != nil || marked != 1 || marks[row.ID].Head != row.Version || marks[row.ID].Before[item.ID] != "Goneword two" {
		t.Fatalf("the hint after restoring: %+v %d %v", marks, marked, err)
	}
	if err := db.TakeBackListRow(person, list.ID, row.ID, anna.ID, row.Version); err != nil {
		t.Fatal(err)
	}
	if got, _, err := db.ListRows(person, list.ID, anna.ID, firstRows); err != nil || len(got) != 2 || got[0].Data[item.ID] != "Goneword two" {
		t.Errorf("after taking back: %+v %v", got, err)
	}
	if err := db.RestoreListRow(person, list.ID, row.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("restoring a row that is not in the trash: %v", err)
	}
}

// TestAFieldInTheTrashComesBack: a deleted field takes its values out of everything a reader of the list sees, and
// restoring brings them back in every row and version, also in the versions made meanwhile (T-184).
func TestAFieldInTheTrashComesBack(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	note := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Note", Type: FieldText}))
	one := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Cable", note.ID, "Goneword old")))
	one = must(db.ChangeListRow(person, list.ID, one.ID, anna.ID, one.Version, raw(note.ID, "Goneword new")))
	two := must(db.AddListRow(agent, list.ID, anna.ID, raw(item.ID, "Plug", note.ID, "Goneword two")))
	renamed := "Remark"
	must(db.ChangeListField(agent, list.ID, note.ID, anna.ID, &renamed, nil))

	if err := db.DeleteListField(agent, list.ID, note.ID, anna.ID); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent deletes a field: %v", err)
	}
	if err := db.DeleteListField(person, list.ID, note.ID, anna.ID); err != nil {
		t.Fatal(err)
	}

	// A row is changed while the field is away, in the form that knows the field no more.
	one = must(db.ChangeListRow(person, list.ID, one.ID, anna.ID, one.Version, raw(item.ID, "Cable 3 m")))
	rows, _, err := db.ListRows(person, list.ID, anna.ID, firstRows)
	if err != nil {
		t.Fatal(err)
	}
	marks, marked, err := db.ListRowMarks(person, list.ID, anna.ID, []string{one.ID, two.ID})
	if err != nil || marked != 1 {
		t.Fatalf("hints: %+v %d %v", marks, marked, err)
	}
	for what, seen := range map[string]string{
		"the rows":           dump(t, rows),
		"the change":         dump(t, one),
		"the history":        dump(t, must(db.ListRowHistory(person, list.ID, one.ID, anna.ID))),
		"the hints":          dump(t, marks),
		"the fields":         dump(t, must(db.ListFields(person, list.ID, anna.ID))),
		"the export":         exported(t, db, ctx, list.ID),
		"the field hints":    dump(t, must(db.ListFieldMarks(person, list.ID, anna.ID))),
		"the rows of a copy": dump(t, must(db.Copy(person, list.ID, anna.ID, list.Parent, ""))),
	} {
		if strings.Contains(seen, "Goneword") || strings.Contains(seen, "Remark") {
			t.Errorf("%s holds the field in the trash: %s", what, seen)
		}
	}
	if _, err := db.ChangeListRow(person, list.ID, one.ID, anna.ID, one.Version, raw(note.ID, "x")); !errors.Is(err, ErrList) {
		t.Errorf("a value of a field in the trash is written: %v", err)
	}
	if err := db.MoveListField(person, list.ID, note.ID, anna.ID, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("a field in the trash is moved: %v", err)
	}

	// A new field may take its name; restoring the old one waits until the names differ.
	other := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Remark", Type: FieldText}))
	if err := db.RestoreListField(person, list.ID, note.ID, anna.ID); !errors.Is(err, ErrList) {
		t.Errorf("restoring a field whose name is taken: %v", err)
	}
	gone := "Other"
	must(db.ChangeListField(person, list.ID, other.ID, anna.ID, &gone, nil))
	if err := db.RestoreListField(person, list.ID, note.ID, anna.ID); err != nil {
		t.Fatal(err)
	}

	rows, _, err = db.ListRows(person, list.ID, anna.ID, firstRows)
	if err != nil || rows[0].Data[note.ID] != "Goneword new" || rows[1].Data[note.ID] != "Goneword two" || rows[0].Data[item.ID] != "Cable 3 m" {
		t.Errorf("the values after restoring: %+v %v", rows, err)
	}
	history := must(db.ListRowHistory(person, list.ID, one.ID, anna.ID))
	if len(history) != 3 || history[0].Data[note.ID] != "Goneword new" || history[1].Data[note.ID] != "Goneword new" || history[2].Data[note.ID] != "Goneword old" {
		t.Errorf("the values of the versions after restoring: %+v", history)
	}
	fieldMarks := must(db.ListFieldMarks(person, list.ID, anna.ID))
	if m, ok := fieldMarks[note.ID]; !ok || m.Name != "Note" {
		t.Errorf("the hint of the field after restoring: %+v", fieldMarks)
	}
	if err := db.TakeBackListField(person, list.ID, note.ID, anna.ID, fieldMarks[note.ID].Head); err != nil {
		t.Errorf("taking back after restoring: %v", err)
	}
}

// deletedDaysAgo sets back the moment a row or a field went into the trash.
func deletedDaysAgo(t *testing.T, db *DB, ctx context.Context, table, id string, days int) {
	t.Helper()
	tag, err := db.pool.Exec(ctx, "UPDATE "+table+" SET deleted_at = now() - make_interval(days => $2) WHERE id = $1", id, days)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("set back: %v %v", tag, err)
	}
}

// inTrash counts what lies in the trash of a list, in the database, and how often a value of a field is still held
// anywhere.
func inTrash(t *testing.T, db *DB, ctx context.Context, listID, fieldID string) (rows, fields, held int) {
	t.Helper()
	if err := db.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM list_rows WHERE list = $1 AND deleted_at IS NOT NULL),
		(SELECT count(*) FROM list_fields WHERE list = $1 AND deleted_at IS NOT NULL),
		(SELECT count(*) FROM list_rows WHERE list = $1 AND (data ? $2 OR trashed ? $2)) +
		(SELECT count(*) FROM list_row_history WHERE list = $1 AND (data ? $2 OR trashed ? $2))`,
		listID, fieldID).Scan(&rows, &fields, &held); err != nil {
		t.Fatal(err)
	}
	return rows, fields, held
}

// TestTheTrashOfAListEmptiesItself: what lies there longer than the days of the instance goes, with the values of a
// field; younger stays. The trash of a list in an archived space waits, and the time archived counts for nothing; so does
// that of a list which is in the trash itself (T-184).
func TestTheTrashOfAListEmptiesItself(t *testing.T) {
	db, ctx := setup(t)
	space, list := newList(t, db, ctx)
	person := asPerson(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	note := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Note", Type: FieldText}))
	old := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Old", note.ID, "n1")))
	young := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Young", note.ID, "n2")))
	must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Stays", note.ID, "n3")))
	must0(db.DeleteListRow(person, list.ID, old.ID, anna.ID))
	must0(db.DeleteListRow(person, list.ID, young.ID, anna.ID))
	must0(db.DeleteListField(person, list.ID, note.ID, anna.ID))
	deletedDaysAgo(t, db, ctx, "list_rows", old.ID, 31)
	deletedDaysAgo(t, db, ctx, "list_rows", young.ID, 29)
	deletedDaysAgo(t, db, ctx, "list_fields", note.ID, 29)
	before := func() time.Time { return time.Now().Add(-30 * 24 * time.Hour) }
	expire := func() {
		t.Helper()
		if err := db.ExpireListTrash(ctx, before()); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string, rows, fields, held int) {
		t.Helper()
		r, f, h := inTrash(t, db, ctx, list.ID, note.ID)
		if r != rows || f != fields || h != held {
			t.Errorf("%s: %d rows, %d fields, the field held %d times; want %d %d %d", when, r, f, h, rows, fields, held)
		}
	}

	// Archived, the space keeps everything, however old.
	if err := db.SetArchived(person, space.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	expire()
	// Three rows with their one version each, before anything expires.
	check("archived", 2, 1, 6)
	// Archived for ten days: the row deleted 31 days ago is 21 days old again after restoring the space.
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET archived = now() - interval '10 days' WHERE id = $1", space.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetArchived(person, space.ID, Actor{ID: anna.ID}, false); err != nil {
		t.Fatal(err)
	}
	expire()
	check("restored after ten days", 2, 1, 6)
	deletedDaysAgo(t, db, ctx, "list_rows", old.ID, 31)

	// In the trash itself, the list keeps its own trash.
	if err := db.Delete(person, list.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	expire()
	check("the list in the trash", 2, 1, 6)
	if _, err := db.Restore(person, list.ID, anna.ID); err != nil {
		t.Fatal(err)
	}

	expire()
	check("the old row", 1, 1, 4)
	deletedDaysAgo(t, db, ctx, "list_fields", note.ID, 31)
	expire()
	check("the field", 1, 0, 0)
	if rows, total, err := db.ListRows(person, list.ID, anna.ID, firstRows); err != nil || total != 1 || rows[0].Data[item.ID] != "Stays" {
		t.Errorf("what stands: %+v %d %v", rows, total, err)
	}
}

// TestWhoEmptiesAndRestoresTheTrashOfAList: whoever may change the list restores, a reader and an agent do not; emptying
// needs a person in the browser who may also delete the list, takes only what was deleted until the moment named, and
// never what lies before the horizon of the person, which they also neither see nor restore (T-184, T-67).
func TestWhoEmptiesAndRestoresTheTrashOfAList(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person := asPerson(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	spare := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Spare", Type: FieldText}))
	early := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Early")))
	late := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Late")))
	must0(db.DeleteListRow(person, list.ID, early.ID, anna.ID))
	must0(db.DeleteListField(person, list.ID, spare.ID, anna.ID))

	// Dora reads since now and may write the list, not delete it.
	if err := db.SetEntries(ctx, list.ID, Actor{ID: anna.ID}, ToPerson, dora.ID, entries(ActRead, Allow, ActWrite, Allow, ActDelete, Deny), true); err != nil {
		t.Fatal(err)
	}
	writer := asPerson(dora)
	trash, err := db.ReadListTrash(writer, list.ID, dora.ID, 0)
	if err != nil || trash.RowCount != 0 || len(trash.Rows) != 0 || len(trash.Fields) != 0 {
		t.Errorf("what was deleted before she read the list: %+v %v", trash, err)
	}
	for who, call := range map[string]error{
		"a row":   db.RestoreListRow(writer, list.ID, early.ID, dora.ID),
		"a field": db.RestoreListField(writer, list.ID, spare.ID, dora.ID),
	} {
		if !errors.Is(call, ErrNotFound) {
			t.Errorf("%s from before her horizon: %v", who, call)
		}
	}
	must0(db.DeleteListRow(writer, list.ID, late.ID, dora.ID))
	trash = must(db.ReadListTrash(writer, list.ID, dora.ID, 0))
	if trash.RowCount != 1 || trash.Rows[0].ID != late.ID {
		t.Fatalf("what she sees: %+v", trash)
	}

	now := must(db.Now(ctx))
	for who, c := range map[string]struct {
		err  error
		want error
	}{
		"a reader reads":            {func() error { _, err := db.ReadListTrash(asPerson(bob), list.ID, bob.ID, 0); return err }(), ErrNotAllowed},
		"a reader restores":         {db.RestoreListRow(asPerson(bob), list.ID, early.ID, bob.ID), ErrNotAllowed},
		"a reader empties":          {db.EmptyListTrash(asPerson(bob), list.ID, bob.ID, now), ErrNotAllowed},
		"a stranger reads":          {func() error { _, err := db.ReadListTrash(asPerson(carl), list.ID, carl.ID, 0); return err }(), ErrNotFound},
		"a stranger's agent":        {db.EmptyListTrash(asAgent(carl), list.ID, carl.ID, now), ErrNotFound},
		"an agent reads":            {func() error { _, err := db.ReadListTrash(asAgent(anna), list.ID, anna.ID, 0); return err }(), ErrAgent},
		"an agent restores":         {db.RestoreListRow(asAgent(anna), list.ID, early.ID, anna.ID), ErrAgent},
		"an agent restores a field": {db.RestoreListField(asAgent(anna), list.ID, spare.ID, anna.ID), ErrAgent},
		"an agent empties":          {db.EmptyListTrash(asAgent(anna), list.ID, anna.ID, now), ErrAgent},
		"no delete right":           {db.EmptyListTrash(writer, list.ID, dora.ID, now), ErrNotAllowed},
		"no moment":                 {db.EmptyListTrash(person, list.ID, anna.ID, time.Time{}), ErrList},
	} {
		if !errors.Is(c.err, c.want) {
			t.Errorf("%s: %v, want %v", who, c.err, c.want)
		}
	}
	if n := must(db.CountListTrash(asPerson(bob), list.ID, bob.ID)); n != 0 {
		t.Errorf("a reader is told of %d in the trash", n)
	}
	if rows, fields, _ := inTrash(t, db, ctx, list.ID, spare.ID); rows != 2 || fields != 1 {
		t.Fatalf("refused calls took something: %d %d", rows, fields)
	}

	// Emptying takes what was there at the moment the person saw, not what went in after.
	seen := must(db.ReadListTrash(person, list.ID, anna.ID, 0))
	after := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "After")))
	must0(db.DeleteListRow(person, list.ID, after.ID, anna.ID))
	if err := db.EmptyListTrash(person, list.ID, anna.ID, seen.Now); err != nil {
		t.Fatal(err)
	}
	left := must(db.ReadListTrash(person, list.ID, anna.ID, 0))
	if left.RowCount != 1 || left.Rows[0].ID != after.ID || len(left.Fields) != 0 {
		t.Errorf("after emptying: %+v", left)
	}
}

// TestExpiringTheTrashOfAListWaitsForAChange: emptying takes the lock of the list that a change holds, so a change that
// writes a row from what it read does not bring back what is taken away (T-184).
func TestExpiringTheTrashOfAListWaitsForAChange(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person := asPerson(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	row := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "x")))
	must0(db.DeleteListRow(person, list.ID, row.ID, anna.ID))

	held := begin(t, db)
	if _, err := held.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", list.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- db.ExpireListTrash(ctx, time.Now().Add(time.Hour)) }()
	select {
	case err := <-done:
		t.Fatalf("emptied while a change held the list: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := held.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("emptying did not go on")
	}
	if rows, _, _ := inTrash(t, db, ctx, list.ID, item.ID); rows != 0 {
		t.Errorf("%d rows left", rows)
	}
}
