// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/search"
)

// recordText is the text of all records of an object.
func recordText(t *testing.T, db *DB, ctx context.Context, id string) (string, []search.Doc) {
	t.Helper()
	docs, err := db.SearchSource().Docs(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, d := range docs {
		b.WriteString(d.Body + "\n")
	}
	return b.String(), docs
}

// TestTheRowsOfAListAreRecordsOfTheSearch: the values of the rows of a list are found, a person by name and neither a
// checkbox, a rating nor a password reference; each change of a row or a field, its trash and restore included, queues
// the list and shows in its records; a list in the trash has none (T-206).
func TestTheRowsOfAListAreRecordsOfTheSearch(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	field := func(name, kind string, choices ...string) ListField {
		t.Helper()
		return must(db.AddListField(ctx, list.ID, anna.ID, ListField{Name: name, Type: kind, Choices: choices}))
	}
	text, number, date := field("Item", FieldText), field("Count", FieldNumber), field("Due", FieldDate)
	box, rating := field("Done", FieldCheckbox), field("Stars", FieldRating)
	one, many := field("State", FieldSelect, "ordered", "arrived"), field("Marks", FieldMultiSelect, "urgent", "spare")
	who := field("Who", FieldPerson)

	row := must(db.AddListRow(ctx, list.ID, anna.ID, raw(text.ID, `Cable ::secret{id="7k2m9q4x1c"}`, number.ID, 1234567.5, date.ID, "2027-03-04",
		box.ID, true, rating.ID, 7, one.ID, "ordered", many.ID, []string{"urgent", "spare"}, who.ID, bob.ID)))

	body, docs := recordText(t, db, ctx, list.ID)
	for _, want := range []string{"Cable", "1234567.5", "2027-03-04", "ordered", "urgent", "spare", "Bob"} {
		if !strings.Contains(body, want) {
			t.Errorf("%q is not found: %q", want, body)
		}
	}
	for _, never := range []string{"7k2m9q4x1c", "secret", "true", bob.ID} {
		if strings.Contains(body, never) {
			t.Errorf("%q is in the index: %q", never, body)
		}
	}
	if slices.Contains(strings.Fields(body), "7") {
		t.Errorf("a rating is no word: %q", body)
	}
	for _, d := range docs {
		if d.Object != list.ID || d.Type != KindList || d.Title != "Orders" || d.Anchor != "" {
			t.Errorf("a record of the rows is one of the list and opens it: %+v", d)
		}
	}

	claimAll(t, db)
	step := func(what string, do func() error, has, lacks string) {
		t.Helper()
		if err := do(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got := claimAll(t, db); !slices.Contains(got, list.ID) {
			t.Errorf("%s does not queue the list: %v", what, got)
		}
		body, _ := recordText(t, db, ctx, list.ID)
		if has != "" && !strings.Contains(body, has) {
			t.Errorf("%s: %q is not found: %q", what, has, body)
		}
		if lacks != "" && strings.Contains(body, lacks) {
			t.Errorf("%s: %q is still found: %q", what, lacks, body)
		}
	}
	var second ListRow
	step("a new row", func() (err error) {
		second, err = db.AddListRow(ctx, list.ID, anna.ID, raw(text.ID, "Socket"))
		return err
	}, "Socket", "")
	step("a changed row", func() error {
		_, err := db.ChangeListRow(ctx, list.ID, row.ID, anna.ID, row.Version, raw(text.ID, "Hose"))
		return err
	}, "Hose", "Cable")
	step("a deleted row", func() error { return db.DeleteListRow(ctx, list.ID, second.ID, anna.ID) }, "Hose", "Socket")
	step("a restored row", func() error { return db.RestoreListRow(ctx, list.ID, second.ID, anna.ID) }, "Socket", "")
	step("a deleted field", func() error { return db.DeleteListField(ctx, list.ID, text.ID, anna.ID) }, "urgent", "Socket")
	step("a restored field", func() error { return db.RestoreListField(ctx, list.ID, text.ID, anna.ID) }, "Socket", "")
	step("an added choice", func() error {
		_, err := db.ChangeListField(ctx, list.ID, one.ID, anna.ID, nil, []string{"ordered", "arrived", "lost"})
		return err
	}, "ordered", "")
	step("a renamed person", func() error {
		_, err := db.pool.Exec(ctx, "UPDATE accounts SET name = 'Robert Quill' WHERE id = $1", bob.ID)
		return err
	}, "Robert Quill", "")

	if err := db.Delete(ctx, list.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := claimAll(t, db); !slices.Contains(got, list.ID) {
		t.Errorf("the trash does not queue the list: %v", got)
	}
	if body, docs := recordText(t, db, ctx, list.ID); len(docs) != 0 {
		t.Errorf("a list in the trash has records: %q", body)
	}
}

// TestTheRecordsOfTheRowsOfAListCarryItsRights: every record of the rows says who reads as the list does, and that no
// agent reads where the place denies agents (T-206).
func TestTheRecordsOfTheRowsOfAListCarryItsRights(t *testing.T) {
	db, ctx := setup(t)
	space, list := newList(t, db, ctx)
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToTenant, "", RoleNone); err != nil {
		t.Fatal(err)
	}
	text := must(db.AddListField(ctx, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	// More words than one record holds, in one row: every record of it carries the rights.
	long := strings.Repeat("word ", search.MaxSectionWords)
	for range 2 {
		must(db.AddListRow(ctx, list.ID, anna.ID, raw(text.ID, long[:min(len(long), MaxListText)])))
	}
	for range 4 {
		must(db.AddListRow(ctx, list.ID, anna.ID, raw(text.ID, strings.Repeat("ab ", MaxListText/3))))
	}
	check := func(noAgents bool) {
		t.Helper()
		_, docs := recordText(t, db, ctx, list.ID)
		if len(docs) < 2 {
			t.Fatalf("the rows fill several records: %d", len(docs))
		}
		for i, d := range docs {
			if got, want := docReaders(d), []string{search.ReaderAccount(anna.ID), search.ReaderAccount(bob.ID)}; !slices.Equal(got, want) || d.NoAgents != noAgents {
				t.Errorf("record %d: readers %v, no agents %v", i, got, d.NoAgents)
			}
		}
	}
	check(false)
	if err := db.SetEntries(ctx, space.ID, Actor{ID: anna.ID}, ToAgents, "", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	check(true)
}

// TestTheRowsOfAHugeListStopAtTheLimit: a list gives the index at most files.MaxText bytes of values, the first rows
// first, as the text of a file does.
func TestTheRowsOfAHugeListStopAtTheLimit(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	text := must(db.AddListField(ctx, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	n := files.MaxText/MaxListText + 5
	if _, err := db.pool.Exec(ctx, `INSERT INTO list_rows (list, id, position, data, created_by, changed_by)
		SELECT $1, 'r' || i, i, jsonb_build_object($2::text, 'row' || i || ' ' || repeat('x', $3)), $4, $4 FROM generate_series(1, $5) i`,
		list.ID, text.ID, MaxListText-20, anna.ID, n); err != nil {
		t.Fatal(err)
	}
	body, _ := recordText(t, db, ctx, list.ID)
	if !strings.Contains(body, "row1 ") || strings.Contains(body, "row"+strconv.Itoa(n)+" ") || len(body) > files.MaxText+1000 {
		t.Errorf("%d bytes, the first row %v", len(body), strings.Contains(body, "row1 "))
	}
}

// TestAnIndexOfAnEarlierVersionIsBuiltAgainForTheRows: an index built before the rows of lists were records is filled
// again at the next start (T-206).
func TestAnIndexOfAnEarlierVersionIsBuiltAgainForTheRows(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	claimAll(t, db)
	ix := search.NewIndexer(&keptEngine{}, db, "main", slog.New(slog.DiscardHandler), db.SearchSource())
	if err := db.SetVersion(ctx, "kept/main", "1+object-11"); err != nil {
		t.Fatal(err)
	}
	if err := ix.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	if got := claimAll(t, db); !slices.Contains(got, list.ID) {
		t.Errorf("the index is not built again: %v", got)
	}
}

// keptEngine is an engine that keeps its index and its mark.
type keptEngine struct {
	search.Engine
	mark string
}

func (*keptEngine) Name() string                                  { return "kept" }
func (*keptEngine) Prepare(context.Context, string) (bool, error) { return false, nil }
func (e *keptEngine) Mark(context.Context, string) (string, error) {
	return e.mark, nil
}
func (e *keptEngine) SetMark(_ context.Context, _, mark string) error {
	e.mark = mark
	return nil
}
