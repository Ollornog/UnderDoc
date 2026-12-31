// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// raw makes the values of a change from pairs of a field ID and a value.
func raw(pairs ...any) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for i := 0; i < len(pairs); i += 2 {
		b, _ := json.Marshal(pairs[i+1])
		out[pairs[i].(string)] = b
	}
	return out
}

// newList makes a list in a collection of anna that bob reads.
func newList(t *testing.T, db *DB, ctx context.Context) (space, list Object) {
	t.Helper()
	if err := AddKinds(KindList); err != nil {
		t.Fatal(err)
	}
	space = must(db.CreateCollection(ctx, anna, "Team", ""))
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	return space, must(db.CreateObject(ctx, anna, KindList, "Orders", space.ID))
}

// firstRows is the first page of rows, as the tests read it.
var firstRows = ListQuery{Limit: 10}

// TestLists: fields of every type, rows against them, one version of a row per change that changes something, the history
// per row, deletion of a field or a row with what the history held of it, and everything gone with the list.
func TestLists(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)

	field := func(name, kind string, choices ...string) ListField {
		t.Helper()
		f, err := db.AddListField(ctx, list.ID, anna.ID, ListField{Name: name, Type: kind, Choices: choices})
		if err != nil {
			t.Fatalf("field %s: %v", name, err)
		}
		return f
	}
	text := field("Name", FieldText)
	number := field("Count", FieldNumber)
	date := field("Due", FieldDate)
	box := field("Done", FieldCheckbox)
	rating := field("Stars", FieldRating)
	one := field("State", FieldSelect, "open", "closed")
	many := field("Tags", FieldMultiSelect, "red", "blue")
	who := field("Who", FieldPerson)

	for name, f := range map[string]ListField{
		"no name":                 {Type: FieldText},
		"the name twice":          {Name: "name", Type: FieldText},
		"an unknown type":         {Name: "x", Type: "formula"},
		"a select without choice": {Name: "x", Type: FieldSelect},
		"a choice twice":          {Name: "x", Type: FieldSelect, Choices: []string{"a", "a"}},
		"choices on a text":       {Name: "x", Type: FieldText, Choices: []string{"a"}},
	} {
		if _, err := db.AddListField(ctx, list.ID, anna.ID, f); !errors.Is(err, ErrList) {
			t.Errorf("%s: %v", name, err)
		}
	}

	row, err := db.AddListRow(ctx, list.ID, anna.ID, raw(text.ID, "Cable", number.ID, 2.5, date.ID, "2027-01-15", box.ID, true,
		rating.ID, 4, one.ID, "open", many.ID, []string{"red", "blue"}, who.ID, bob.ID))
	if err != nil || row.Version != 1 || len(row.Data) != 8 {
		t.Fatalf("a row: %+v %v", row, err)
	}
	for name, values := range map[string]map[string]json.RawMessage{
		"a text as number":        raw(number.ID, "2"),
		"a number as text":        raw(text.ID, 2),
		"no date":                 raw(date.ID, "15.01.2027"),
		"a checkbox as text":      raw(box.ID, "yes"),
		"a rating of a half":      raw(rating.ID, 2.5),
		"a rating too high":       raw(rating.ID, MaxListRating+1),
		"no choice of the field":  raw(one.ID, "later"),
		"no choice among many":    raw(many.ID, []string{"green"}),
		"a choice twice":          raw(many.ID, []string{"red", "red"}),
		"a person nobody is":      raw(who.ID, "u-nobody"),
		"a field that is not one": raw("nothing", 1),
	} {
		if _, err := db.ChangeListRow(ctx, list.ID, row.ID, anna.ID, 1, values); !errors.Is(err, ErrList) {
			t.Errorf("%s: %v", name, err)
		}
	}

	changed, err := db.ChangeListRow(ctx, list.ID, row.ID, anna.ID, 1, raw(number.ID, 3, box.ID, nil))
	if err != nil || changed.Version != 2 || changed.Data[number.ID] != 3.0 || changed.Data[text.ID] != "Cable" || len(changed.Data) != 7 {
		t.Fatalf("a change: %+v %v", changed, err)
	}
	if _, err := db.ChangeListRow(ctx, list.ID, row.ID, anna.ID, 1, raw(number.ID, 4)); !errors.Is(err, ErrRowChanged) {
		t.Errorf("a change against an old version: %v", err)
	}
	if same, err := db.ChangeListRow(ctx, list.ID, row.ID, anna.ID, 2, raw(number.ID, 3)); err != nil || same.Version != 2 {
		t.Errorf("a change of nothing: %+v %v", same, err)
	}
	history := must(db.ListRowHistory(ctx, list.ID, row.ID, anna.ID))
	if len(history) != 2 || history[0].Version != 2 || history[1].Data[number.ID] != 2.5 || history[1].Author != anna.ID {
		t.Errorf("the history of a row: %+v", history)
	}

	// Whoever begins to read now sees the row as it stands, not what it was before (T-67).
	if err := db.SetGrant(ctx, list.ID, Actor{ID: anna.ID}, ToPerson, dora.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if late := must(db.ListRowHistory(ctx, list.ID, row.ID, dora.ID)); len(late) != 1 || late[0].Version != 2 {
		t.Errorf("the history for who reads since now: %+v", late)
	}

	name := "Pieces"
	if f, err := db.ChangeListField(ctx, list.ID, number.ID, anna.ID, &name, nil); err != nil || f.Name != "Pieces" || f.Type != FieldNumber {
		t.Errorf("a field renamed: %+v %v", f, err)
	}
	if _, err := db.ChangeListField(ctx, list.ID, number.ID, anna.ID, nil, []string{"a"}); !errors.Is(err, ErrList) {
		t.Errorf("choices for a number: %v", err)
	}

	// A field deleted takes its values out of the rows and of their history.
	if err := db.DeleteListField(ctx, list.ID, number.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	for _, v := range must(db.ListRowHistory(ctx, list.ID, row.ID, anna.ID)) {
		if _, held := v.Data[number.ID]; held {
			t.Errorf("version %d still holds the deleted field: %v", v.Version, v.Data)
		}
	}
	rows, total, err := db.ListRows(ctx, list.ID, bob.ID, firstRows)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Data[number.ID] != nil || rows[0].Data[text.ID] != "Cable" {
		t.Errorf("bob, who reads, sees the rows: %+v %d %v", rows, total, err)
	}

	second := must(db.AddListRow(ctx, list.ID, anna.ID, raw(text.ID, "Plug")))
	count := func(table, where string, args ...any) (n int) {
		t.Helper()
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE "+where, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := db.DeleteListRow(ctx, list.ID, row.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	// The row waits in the trash of the list with its versions (T-184, lists_trash_test.go).
	if n := count("list_row_history", "row_id = $1", row.ID); n != 2 {
		t.Errorf("%d versions of a row in the trash are left, want 2", n)
	}
	if _, err := db.ListRowHistory(ctx, list.ID, row.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the history of a deleted row: %v", err)
	}
	if left, total, _ := db.ListRows(ctx, list.ID, anna.ID, firstRows); total != 1 || left[0].ID != second.ID {
		t.Errorf("the rows left: %+v", left)
	}

	// The trash hides the list, deleting for good takes fields, rows and history.
	if err := db.Delete(ctx, list.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.ListRows(ctx, list.ID, anna.ID, firstRows); !errors.Is(err, ErrNotFound) {
		t.Errorf("the rows of a list in the trash: %v", err)
	}
	if err := purgeAs(ctx, db, anna.ID, list.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"list_fields", "list_rows", "list_row_history"} {
		if n := count(table, "list = $1", list.ID); n != 0 {
			t.Errorf("%d rows left in %s after deleting the list for good", n, table)
		}
	}
}

// TestListRights: every door of a list for who may not pass it (ADR-36): a stranger, a reader at the doors that write,
// an agent at them although its person may write, and nobody at a list of another kind of object.
func TestListRights(t *testing.T) {
	db, ctx := setup(t)
	space, list := newList(t, db, ctx)
	field := must(db.AddListField(ctx, list.ID, anna.ID, ListField{Name: "Name", Type: FieldText}))
	row := must(db.AddListRow(ctx, list.ID, anna.ID, raw(field.ID, "Cable")))
	page := must(db.CreatePage(ctx, anna, "Page", space.ID))

	read := map[string]func(context.Context, string, string) error{
		"fields": func(ctx context.Context, id, who string) error { _, err := db.ListFields(ctx, id, who); return err },
		"rows": func(ctx context.Context, id, who string) error {
			_, _, err := db.ListRows(ctx, id, who, firstRows)
			return err
		},
		"history": func(ctx context.Context, id, who string) error {
			_, err := db.ListRowHistory(ctx, id, row.ID, who)
			return err
		},
	}
	name := "Other"
	write := map[string]func(context.Context, string, string) error{
		"add a field": func(ctx context.Context, id, who string) error {
			_, err := db.AddListField(ctx, id, who, ListField{Name: "New", Type: FieldText})
			return err
		},
		"change a field": func(ctx context.Context, id, who string) error {
			_, err := db.ChangeListField(ctx, id, field.ID, who, &name, nil)
			return err
		},
		"delete a field": func(ctx context.Context, id, who string) error { return db.DeleteListField(ctx, id, field.ID, who) },
		"add a row": func(ctx context.Context, id, who string) error {
			_, err := db.AddListRow(ctx, id, who, raw(field.ID, "x"))
			return err
		},
		"change a row": func(ctx context.Context, id, who string) error {
			_, err := db.ChangeListRow(ctx, id, row.ID, who, 1, raw(field.ID, "x"))
			return err
		},
		"delete a row": func(ctx context.Context, id, who string) error { return db.DeleteListRow(ctx, id, row.ID, who) },
	}
	// A person at work in the browser: without this a request counts as one of an agent.
	as := func(u account.User) context.Context {
		u.AuthKind = account.AuthSession
		return account.With(inMain(), u)
	}
	for door, call := range read {
		if err := call(as(carl), list.ID, carl.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("a stranger reads %s: %v", door, err)
		}
		if err := call(as(bob), list.ID, bob.ID); err != nil {
			t.Errorf("a reader reads %s: %v", door, err)
		}
		if err := call(asAgent(anna), list.ID, anna.ID); err != nil {
			t.Errorf("an agent of a writer reads %s: %v", door, err)
		}
		if err := call(as(anna), page.ID, anna.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s of a page: %v", door, err)
		}
	}
	for door, call := range write {
		if err := call(as(carl), list.ID, carl.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("a stranger may %s: %v", door, err)
		}
		if err := call(as(bob), list.ID, bob.ID); !errors.Is(err, ErrNotAllowed) || errors.Is(err, ErrAgent) {
			t.Errorf("a reader may %s: %v", door, err)
		}
		// An agent adds and changes with the hint of AI (TestAgentsEditListsWithTheHint), and deletes nothing (T-129).
		if strings.HasPrefix(door, "delete") {
			if err := call(asAgent(anna), list.ID, anna.ID); !errors.Is(err, ErrAgent) {
				t.Errorf("an agent may %s: %v", door, err)
			}
		}
		if err := call(as(anna), page.ID, anna.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s of a page: %v", door, err)
		}
	}
	if rows, total, err := db.ListRows(ctx, list.ID, anna.ID, firstRows); err != nil || total != 1 || rows[0].Version != 1 {
		t.Errorf("nothing changed by all of that: %+v %v", rows, err)
	}
	if fields := must(db.ListFields(ctx, list.ID, anna.ID)); len(fields) != 1 || fields[0].Name != "Name" {
		t.Errorf("the fields: %+v", fields)
	}
}

// TestListRowsAtOnce: many rows added and changed at once neither wait for each other for ever nor share a place.
func TestListRowsAtOnce(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	field := must(db.AddListField(ctx, list.ID, anna.ID, ListField{Name: "Name", Type: FieldText}))
	first := must(db.AddListRow(ctx, list.ID, anna.ID, nil))
	errs := make(chan error, 40)
	var wait sync.WaitGroup
	for range 20 {
		wait.Add(2)
		go func() {
			defer wait.Done()
			_, err := db.AddListRow(ctx, list.ID, anna.ID, raw(field.ID, "x"))
			errs <- err
		}()
		go func() {
			defer wait.Done()
			_, err := db.ChangeListRow(ctx, list.ID, first.ID, anna.ID, 1, raw(field.ID, "y"))
			if errors.Is(err, ErrRowChanged) {
				err = nil
			}
			errs <- err
		}()
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	var rows, places int
	if err := db.pool.QueryRow(ctx, "SELECT count(*), count(DISTINCT position) FROM list_rows WHERE list = $1", list.ID).Scan(&rows, &places); err != nil {
		t.Fatal(err)
	}
	if rows != 21 || places != 21 {
		t.Errorf("%d rows in %d places, want 21 in 21", rows, places)
	}
}

// TestListsAndTheStorageOfTheHoster: a tenant at its limit takes no new row and no change of one, and still deletes.
func TestListsAndTheStorageOfTheHoster(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	field := must(db.AddListField(ctx, list.ID, anna.ID, ListField{Name: "Name", Type: FieldText}))
	row := must(db.AddListRow(ctx, list.ID, anna.ID, raw(field.ID, "Cable")))
	var used int64
	if err := db.pool.QueryRow(ctx, "SELECT "+storageUsed).Scan(&used); err != nil || used == 0 {
		t.Fatalf("rows count: %d %v", used, err)
	}
	counted := func(step string) {
		t.Helper()
		var counter, summed int64
		if err := db.pool.QueryRow(ctx, "SELECT "+storageUsed+", "+storageSummed).Scan(&counter, &summed); err != nil || counter != summed {
			t.Errorf("%s: counter %d, counted the long way %d (%v)", step, counter, summed, err)
		}
	}
	counted("after adding")
	other := must(db.AddListField(ctx, list.ID, anna.ID, ListField{Name: "Other", Type: FieldText}))
	row = must(db.ChangeListRow(ctx, list.ID, row.ID, anna.ID, 1, raw(other.ID, "a longer value than before")))
	counted("after changing")
	if err := db.DeleteListField(ctx, list.ID, other.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	counted("after deleting a field")
	gone := must(db.AddListRow(ctx, list.ID, anna.ID, raw(field.ID, "Fuse")))
	if err := db.DeleteListRow(ctx, list.ID, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	counted("after deleting a row")
	if _, err := db.pool.Exec(ctx, "UPDATE tenants SET max_storage = 1 WHERE id = current_setting('underdoc.tenant', true)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddListRow(ctx, list.ID, anna.ID, raw(field.ID, "Plug")); !errors.Is(err, ErrQuota) {
		t.Errorf("a new row over the limit: %v", err)
	}
	if _, err := db.ChangeListRow(ctx, list.ID, row.ID, anna.ID, row.Version, raw(field.ID, "Plug")); !errors.Is(err, ErrQuota) {
		t.Errorf("a change over the limit: %v", err)
	}
	if err := db.DeleteListRow(ctx, list.ID, row.ID, anna.ID); err != nil {
		t.Errorf("deleting over the limit: %v", err)
	}
	if err := db.DeleteListField(ctx, list.ID, field.ID, anna.ID); err != nil {
		t.Errorf("deleting a field over the limit: %v", err)
	}
	if err := db.Delete(ctx, list.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := purgeAs(ctx, db, anna.ID, list.ID); err != nil {
		t.Fatal(err)
	}
	counted("after deleting the list for good")
}

// TestListFilterAndSort: rows filtered by the value of a field, sorted by a field of every kind of order, without a
// value last; a field that is none, and a number that is none, are refused.
func TestListFilterAndSort(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	add := func(name, kind string, choices ...string) string {
		return must(db.AddListField(ctx, list.ID, anna.ID, ListField{Name: name, Type: kind, Choices: choices})).ID
	}
	name, count, done := add("Name", FieldText), add("Count", FieldNumber), add("Done", FieldCheckbox)
	tags, who := add("Tags", FieldMultiSelect, "red", "blue"), add("Who", FieldPerson)
	must(db.AddListRow(ctx, list.ID, anna.ID, raw(name, "banana", count, 9, done, true, tags, []string{"red"}, who, carl.ID)))
	must(db.AddListRow(ctx, list.ID, anna.ID, raw(name, "Apple", count, 10, done, false, tags, []string{"blue", "red"}, who, bob.ID)))
	must(db.AddListRow(ctx, list.ID, anna.ID, raw(name, "cherry")))
	names := func(q ListQuery) string {
		t.Helper()
		q.Limit = 10
		rows, total, err := db.ListRows(ctx, list.ID, anna.ID, q)
		if err != nil || total != len(rows) {
			t.Fatalf("%+v: %d of %d, %v", q, len(rows), total, err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.Data[name].(string))
		}
		return strings.Join(out, " ")
	}
	by := func(field, value string) ListQuery {
		return ListQuery{Filters: []ListFilter{{Field: field, Value: value}}}
	}
	for _, c := range []struct {
		what string
		q    ListQuery
		want string
	}{
		{"their own order", ListQuery{}, "banana Apple cherry"},
		{"by text, whatever the case", ListQuery{Sort: name}, "Apple banana cherry"},
		{"by number, not as text", ListQuery{Sort: count}, "banana Apple cherry"},
		{"by number down, none last", ListQuery{Sort: count, Desc: true}, "Apple banana cherry"},
		{"by the name of a person", ListQuery{Sort: who}, "Apple banana cherry"},
		{"a part of a text", by(name, "AN"), "banana"},
		{"a number", by(count, "10.0"), "Apple"},
		{"a box not ticked, also one never touched", by(done, "false"), "Apple cherry"},
		{"by a box, never touched as not ticked", ListQuery{Sort: done}, "Apple cherry banana"},
		{"one of several choices", by(tags, "red"), "banana Apple"},
		{"a person", by(who, carl.ID), "banana"},
		{"two filters and an order", ListQuery{Sort: name, Filters: []ListFilter{{Field: tags, Value: "red"}, {Field: name, Value: "a"}}}, "Apple banana"},
		{"a value that is SQL", by(name, "' OR '1'='1"), ""},
	} {
		if got := names(c.q); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	if rows, total, err := db.ListRows(ctx, list.ID, anna.ID, ListQuery{Sort: name, Offset: 1, Limit: 1}); err != nil || total != 3 || len(rows) != 1 || rows[0].Data[name] != "banana" {
		t.Errorf("a page of an order: %+v %d %v", rows, total, err)
	}
	for what, q := range map[string]ListQuery{
		"sorted by no field":    {Sort: "nothing"},
		"filtered by no field":  by("nothing", "x"),
		"a number that is none": by(count, "ten"),
		"no number either":      by(count, "NaN"),
	} {
		if _, _, err := db.ListRows(ctx, list.ID, anna.ID, q); !errors.Is(err, ErrList) {
			t.Errorf("%s: %v", what, err)
		}
	}
}
