// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"slices"
	"testing"
)

// trashOf reads the trash of a list as a person, by ID: whether an agent deleted it and nobody checked that.
func trashOf(t *testing.T, db *DB, listID string) (byAI map[string]bool, count int) {
	t.Helper()
	trash := must(db.ReadListTrash(asPerson(anna), listID, anna.ID, 0))
	byAI = map[string]bool{}
	for _, r := range trash.Rows {
		byAI[r.ID] = r.ByAI
	}
	for _, f := range trash.Fields {
		byAI[f.ID] = f.ByAI
	}
	return byAI, trash.ByAI
}

// TestAgentsMoveRowsAndFieldsToTheTrash (T-185): an agent reorders fields and moves rows and fields to the trash of a list
// it may change, each deletion with the hint Deleted by AI, which the trash, its count and the search filter show until
// a person checks it or takes it back by restoring. An agent neither reads, checks, restores nor empties the trash.
func TestAgentsMoveRowsAndFieldsToTheTrash(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	note := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Note", Type: FieldText}))
	price := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Price", Type: FieldText}))
	one := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Cable", note.ID, "Long")))
	two := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Plug")))
	three := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Lamp")))

	if err := db.MoveListField(agent, list.ID, price.ID, anna.ID, ""); err != nil {
		t.Fatalf("an agent moves a field: %v", err)
	}
	var order []string
	for _, f := range must(db.ListFields(person, list.ID, anna.ID)) {
		order = append(order, f.ID)
	}
	if !slices.Equal(order, []string{price.ID, item.ID, note.ID}) {
		t.Errorf("the order after an agent moved a field: %v", order)
	}
	if marks := must(db.ListFieldMarks(person, list.ID, anna.ID)); len(marks) != 0 {
		t.Errorf("an order carries no hint: %v", marks)
	}
	if err := db.DeleteListRow(agent, list.ID, one.ID, anna.ID); err != nil {
		t.Fatalf("an agent deletes a row: %v", err)
	}
	if err := db.DeleteListField(agent, list.ID, note.ID, anna.ID); err != nil {
		t.Fatalf("an agent deletes a field: %v", err)
	}
	if err := db.DeleteListRow(person, list.ID, two.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	byAI, n := trashOf(t, db, list.ID)
	if !byAI[one.ID] || !byAI[note.ID] || byAI[two.ID] || n != 2 {
		t.Errorf("the trash tells what an agent deleted: %v, %d", byAI, n)
	}
	if all, ai, err := db.CountListTrash(person, list.ID, anna.ID); all != 3 || ai != 2 || err != nil {
		t.Errorf("the count of the trash: %d, %d by AI, %v", all, ai, err)
	}
	if lists := must(db.PagesToCheck(person, anna.ID)); !slices.Contains(lists, list.ID) {
		t.Errorf("the search filter AI changes to check names a list an agent deleted from: %v", lists)
	}
	rows, _ := must2(db.ListRows(person, list.ID, anna.ID, firstRows))
	if len(rows) != 1 || rows[0].ID != three.ID {
		t.Errorf("what an agent deleted is not in the rows: %+v", rows)
	}

	// An agent does nothing else with the trash.
	if _, err := db.ReadListTrash(agent, list.ID, anna.ID, 0); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent reads the trash: %v", err)
	}
	for what, err := range map[string]error{
		"checks a row":      db.CheckListTrashRow(agent, list.ID, one.ID, anna.ID),
		"checks a field":    db.CheckListTrashField(agent, list.ID, note.ID, anna.ID),
		"restores a row":    db.RestoreListRow(agent, list.ID, one.ID, anna.ID),
		"restores a field":  db.RestoreListField(agent, list.ID, note.ID, anna.ID),
		"empties the trash": db.EmptyListTrash(agent, list.ID, anna.ID, must(db.Now(ctx))),
	} {
		if !errors.Is(err, ErrAgent) {
			t.Errorf("an agent %s: %v", what, err)
		}
	}
	// A reader neither checks nor takes back.
	if err := db.CheckListTrashRow(asPerson(bob), list.ID, one.ID, bob.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a reader checks: %v", err)
	}

	// Checked: the hint goes, the row stays in the trash; a deletion of a person has none to check.
	if err := db.CheckListTrashRow(person, list.ID, one.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckListTrashRow(person, list.ID, two.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("checking what a person deleted: %v", err)
	}
	if err := db.CheckListTrashRow(person, list.ID, one.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("checking twice: %v", err)
	}
	// Take back is the restore: the field comes back with its values, and with no hint of a deletion.
	if err := db.RestoreListField(person, list.ID, note.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	byAI, n = trashOf(t, db, list.ID)
	if _, there := byAI[one.ID]; !there || byAI[one.ID] || n != 0 {
		t.Errorf("after the check and the take back: %v, %d", byAI, n)
	}
	if lists := must(db.PagesToCheck(person, anna.ID)); slices.Contains(lists, list.ID) {
		t.Errorf("a list with nothing to check is named: %v", lists)
	}
	if err := db.DeleteListField(person, list.ID, note.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if byAI, _ := trashOf(t, db, list.ID); byAI[note.ID] {
		t.Error("a person's deletion after a take back is no deletion of AI")
	}
}

// TestWhereAgentsMayNotDeleteFromAList (T-185): deleting and moving are rights like any other: a deny on the group Agents
// on a folder above, a place of people only and a reviewed place keep an agent from them, and nothing moves.
func TestWhereAgentsMayNotDeleteFromAList(t *testing.T) {
	db, ctx := setup(t)
	space, _ := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	newOne := func(parent string) (Object, ListField, ListField, ListRow) {
		t.Helper()
		l := must(db.CreateObject(person, anna, KindList, "Stock", parent))
		a := must(db.AddListField(person, l.ID, anna.ID, ListField{Name: "A", Type: FieldText}))
		b := must(db.AddListField(person, l.ID, anna.ID, ListField{Name: "B", Type: FieldText}))
		return l, a, b, must(db.AddListRow(person, l.ID, anna.ID, raw(a.ID, "x")))
	}
	tryAll := func(what string, l Object, a, b ListField, r ListRow, want error) {
		t.Helper()
		for door, err := range map[string]error{
			"deletes a row":   db.DeleteListRow(agent, l.ID, r.ID, anna.ID),
			"deletes a field": db.DeleteListField(agent, l.ID, a.ID, anna.ID),
			"moves a field":   db.MoveListField(agent, l.ID, b.ID, anna.ID, ""),
		} {
			if !errors.Is(err, want) || !errors.Is(err, ErrNotAllowed) {
				t.Errorf("%s: an agent %s: want %v, got %v", what, door, want, err)
			}
		}
		if trash := must(db.ReadListTrash(person, l.ID, anna.ID, 0)); len(trash.Rows)+len(trash.Fields) != 0 {
			t.Errorf("%s: the trash holds %+v", what, trash)
		}
		if fields := must(db.ListFields(person, l.ID, anna.ID)); len(fields) != 2 || fields[0].ID != a.ID {
			t.Errorf("%s: the fields are as they were: %+v", what, fields)
		}
	}

	denied := must(db.CreateFolder(person, anna, "No agents", space.ID))
	if err := db.SetEntries(person, denied.ID, Actor{ID: anna.ID}, ToAgents, "", entries(ActWrite, Deny), true); err != nil {
		t.Fatal(err)
	}
	l, a, b, r := newOne(denied.ID)
	tryAll("a deny on Agents above", l, a, b, r, ErrNotAllowed)

	reviewed := must(db.CreateFolder(person, anna, "Reviewed", space.ID))
	l, a, b, r = newOne(reviewed.ID)
	if err := db.SetReviewed(person, reviewed.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	tryAll("a reviewed place", l, a, b, r, ErrReviewed)

	people := must(db.CreateFolder(person, anna, "People", space.ID))
	l, a, b, r = newOne(people.ID)
	if err := db.SetWriting(person, people.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	tryAll("people only", l, a, b, r, ErrPeopleOnly)

	// The control: where agents write, the same doors are open.
	l, a, b, r = newOne(space.ID)
	if err := db.MoveListField(agent, l.ID, b.ID, anna.ID, ""); err != nil {
		t.Errorf("the control: an agent moves a field: %v", err)
	}
	if err := db.DeleteListRow(agent, l.ID, r.ID, anna.ID); err != nil {
		t.Errorf("the control: an agent deletes a row: %v", err)
	}
	if err := db.DeleteListField(agent, l.ID, a.ID, anna.ID); err != nil {
		t.Errorf("the control: an agent deletes a field: %v", err)
	}
}

// TestPeopleTakeBackWhatAgentsDeleteWhereOnlyAgentsWrite (T-185 with T-187): where only agents write, an agent deletes,
// and a person reads the trash, checks and takes back what an agent deleted; what a person deleted there before stays,
// and a person neither deletes nor empties the trash.
func TestPeopleTakeBackWhatAgentsDeleteWhereOnlyAgentsWrite(t *testing.T) {
	db, ctx := setup(t)
	space, _ := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	bots := must(db.CreateFolder(person, anna, "Bots", space.ID))
	l := must(db.CreateObject(person, anna, KindList, "Bot stock", bots.ID))
	a := must(db.AddListField(person, l.ID, anna.ID, ListField{Name: "A", Type: FieldText}))
	early := must(db.AddListRow(person, l.ID, anna.ID, raw(a.ID, "by a person")))
	if err := db.DeleteListRow(person, l.ID, early.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(person, bots.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	one := must(db.AddListRow(agent, l.ID, anna.ID, raw(a.ID, "one")))
	two := must(db.AddListRow(agent, l.ID, anna.ID, raw(a.ID, "two")))
	for _, r := range []ListRow{one, two} {
		if err := db.DeleteListRow(agent, l.ID, r.ID, anna.ID); err != nil {
			t.Fatalf("an agent deletes where only agents write: %v", err)
		}
	}
	keep := must(db.AddListRow(agent, l.ID, anna.ID, raw(a.ID, "keep")))

	if all, ai, err := db.CountListTrash(person, l.ID, anna.ID); all != 3 || ai != 2 || err != nil {
		t.Errorf("a person who reviews sees the trash: %d, %d by AI, %v", all, ai, err)
	}
	if err := db.CheckListTrashRow(person, l.ID, one.ID, anna.ID); err != nil {
		t.Errorf("a person checks an agent's deletion where only agents write: %v", err)
	}
	if err := db.RestoreListRow(person, l.ID, two.ID, anna.ID); err != nil {
		t.Errorf("a person takes back an agent's deletion where only agents write: %v", err)
	}
	refusedBy(t, "a person restores what a person deleted, where only agents write", db.RestoreListRow(person, l.ID, early.ID, anna.ID), ErrAgentsOnly)
	refusedBy(t, "a person restores what they checked, where only agents write", db.RestoreListRow(person, l.ID, one.ID, anna.ID), ErrAgentsOnly)
	refusedBy(t, "a person deletes where only agents write", db.DeleteListRow(person, l.ID, keep.ID, anna.ID), ErrAgentsOnly)
	refusedBy(t, "a person empties the trash where only agents write", db.EmptyListTrash(person, l.ID, anna.ID, must(db.Now(ctx))), ErrAgentsOnly)
	byAI, _ := trashOf(t, db, l.ID)
	if _, there := byAI[early.ID]; !there || len(byAI) != 2 {
		t.Errorf("the trash after the refusals: %v", byAI)
	}
	rows, _ := must2(db.ListRows(person, l.ID, anna.ID, firstRows))
	if len(rows) != 2 {
		t.Errorf("the row taken back is there again, and the one kept: %+v", rows)
	}
}

// TestTakingBackWhatAnAgentMadeGoesToTheTrash (T-185): taking back a row or a field an agent added puts it into the trash
// of the list, as the person deleted it, with its hint; restoring brings it back as it was, the hint included.
func TestTakingBackWhatAnAgentMadeGoesToTheTrash(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	row := must(db.AddListRow(agent, list.ID, anna.ID, raw(item.ID, "Made by AI")))
	field := must(db.AddListField(agent, list.ID, anna.ID, ListField{Name: "Extra", Type: FieldText}))
	rowMarks, _ := must2(db.ListRowMarks(person, list.ID, anna.ID, []string{row.ID}))
	fieldMarks := must(db.ListFieldMarks(person, list.ID, anna.ID))
	if err := db.TakeBackListRow(person, list.ID, row.ID, anna.ID, rowMarks[row.ID].Head); err != nil {
		t.Fatal(err)
	}
	if err := db.TakeBackListField(person, list.ID, field.ID, anna.ID, fieldMarks[field.ID].Head); err != nil {
		t.Fatal(err)
	}
	trash := must(db.ReadListTrash(person, list.ID, anna.ID, 0))
	if len(trash.Rows) != 1 || trash.Rows[0].ID != row.ID || !trash.Rows[0].Marked || trash.Rows[0].ByAI {
		t.Errorf("a row an agent made and a person took back lies in the trash with its hint: %+v", trash.Rows)
	}
	if len(trash.Fields) != 1 || trash.Fields[0].ID != field.ID || !trash.Fields[0].Marked || trash.Fields[0].ByAI {
		t.Errorf("a field an agent made and a person took back lies in the trash with its hint: %+v", trash.Fields)
	}
	if err := db.RestoreListRow(person, list.ID, row.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.RestoreListField(person, list.ID, field.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	rows, _ := must2(db.ListRows(person, list.ID, anna.ID, firstRows))
	if len(rows) != 1 || rows[0].ID != row.ID {
		t.Errorf("the row is back: %+v", rows)
	}
	if marks, n, _ := db.ListRowMarks(person, list.ID, anna.ID, []string{row.ID}); n != 1 || marks[row.ID].Base != 0 {
		t.Errorf("the row is back as added by AI, not checked: %+v", marks)
	}
	if marks := must(db.ListFieldMarks(person, list.ID, anna.ID)); !marks[field.ID].Made {
		t.Errorf("the field is back as added by AI, not checked: %+v", marks)
	}
}
