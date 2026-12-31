// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestAgentsEditListsWithTheHint: an agent adds and changes rows and fields of a list (T-129); each carries the hint of
// AI with whom it worked for, until a person in the browser who may change the list checks it or takes it back. Taking
// back brings the values or the name before as the person's own change, and removes what the agent made; a person's own
// change ends the hint; a change that changes nothing leaves it.
func TestAgentsEditListsWithTheHint(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	row := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Cable")))
	rowMark := func(rowID string) *ListRowMark {
		t.Helper()
		marks, _, err := db.ListRowMarks(ctx, list.ID, anna.ID, []string{rowID})
		if err != nil {
			t.Fatal(err)
		}
		if m, ok := marks[rowID]; ok {
			return &m
		}
		return nil
	}
	fieldMark := func(fieldID string) *ListFieldMark {
		t.Helper()
		marks, err := db.ListFieldMarks(ctx, list.ID, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		if m, ok := marks[fieldID]; ok {
			return &m
		}
		return nil
	}
	if rowMark(row.ID) != nil || fieldMark(item.ID) != nil {
		t.Fatal("what a person wrote carries a hint")
	}

	// The agent changes the row twice: the hint keeps the version before the first and names the latest.
	once := must(db.ChangeListRow(agent, list.ID, row.ID, anna.ID, 1, raw(item.ID, "Cable 3 m")))
	twice := must(db.ChangeListRow(agent, list.ID, row.ID, anna.ID, once.Version, raw(item.ID, "Cable 5 m")))
	m := rowMark(row.ID)
	if m == nil || m.Head != twice.Version || m.Base != 1 || m.By != "Anna Berg" || m.Wider || m.Before[item.ID] != "Cable" {
		t.Fatalf("the hint of the agent's change: %+v", m)
	}
	history := must(db.ListRowHistory(ctx, list.ID, row.ID, anna.ID))
	if len(history) != 3 || !history[0].Agent || !history[1].Agent || history[2].Agent {
		t.Errorf("the history knows who wrote which version: %+v", history)
	}
	made := must(db.AddListRow(agent, list.ID, anna.ID, raw(item.ID, "Plug")))
	if m := rowMark(made.ID); m == nil || m.Base != 0 || m.Before != nil {
		t.Errorf("a row the agent made: %+v", m)
	}
	count := must(db.AddListField(agent, list.ID, anna.ID, ListField{Name: "Count", Type: FieldNumber}))
	article := "Article"
	if _, err := db.ChangeListField(agent, list.ID, item.ID, anna.ID, &article, nil); err != nil {
		t.Fatal(err)
	}
	if f := fieldMark(count.ID); f == nil || !f.Made || f.Head != 1 {
		t.Errorf("a field the agent made: %+v", f)
	}
	if f := fieldMark(item.ID); f == nil || f.Made || f.Name != "Item" || f.By != "Anna Berg" {
		t.Errorf("a field the agent renamed: %+v", f)
	}

	// Nobody but a person in the browser who may change the list checks or takes back, and only what they saw.
	for who, call := range map[string]error{
		"the agent":          db.CheckListRow(agent, list.ID, row.ID, anna.ID, m.Head),
		"a reader":           db.CheckListRow(asPerson(bob), list.ID, row.ID, bob.ID, m.Head),
		"a stranger":         db.TakeBackListRow(asPerson(carl), list.ID, row.ID, carl.ID, m.Head),
		"an older change":    db.TakeBackListRow(person, list.ID, row.ID, anna.ID, once.Version),
		"a row with no hint": db.CheckListRow(person, list.ID, "x", anna.ID, 1),
		"the agent's field":  db.TakeBackListField(agent, list.ID, count.ID, anna.ID, 1),
	} {
		want := map[string]error{"the agent": ErrAgent, "a reader": ErrNotAllowed, "a stranger": ErrNotFound, "an older change": ErrStale,
			"a row with no hint": ErrNotFound, "the agent's field": ErrAgent}[who]
		if !errors.Is(call, want) {
			t.Errorf("%s: %v, want %v", who, call, want)
		}
	}
	if rowMark(row.ID) == nil {
		t.Fatal("a refused check took the hint")
	}

	// Taking back the row brings the values before as a new version of the person.
	if err := db.TakeBackListRow(person, list.ID, row.ID, anna.ID, m.Head); err != nil {
		t.Fatalf("taking back the row: %v", err)
	}
	rows, _ := must2(db.ListRows(ctx, list.ID, anna.ID, firstRows))
	if len(rows) != 2 || rows[0].Data[item.ID] != "Cable" || rows[0].Version != twice.Version+1 || rowMark(row.ID) != nil {
		t.Errorf("the row after taking back: %+v", rows)
	}
	if h := must(db.ListRowHistory(ctx, list.ID, row.ID, anna.ID)); len(h) != 4 || h[0].Agent || h[0].Author != anna.ID {
		t.Errorf("taking back is a version of the person: %+v", h)
	}
	if err := db.TakeBackListRow(person, list.ID, made.ID, anna.ID, rowMark(made.ID).Head); err != nil {
		t.Fatalf("taking back a row the agent made: %v", err)
	}
	if rows, total := must2(db.ListRows(ctx, list.ID, anna.ID, firstRows)); total != 1 || rows[0].ID != row.ID {
		t.Errorf("a row the agent made stays after taking it back: %+v", rows)
	}

	// A field the agent made goes only while no row holds a value in it; a renamed field gets its name back.
	held := must(db.ChangeListRow(person, list.ID, row.ID, anna.ID, rows[0].Version, raw(count.ID, 3)))
	if err := db.TakeBackListField(person, list.ID, count.ID, anna.ID, 1); !errors.Is(err, ErrFieldHasValues) {
		t.Errorf("taking back a field that holds values: %v", err)
	}
	if _, err := db.ChangeListRow(person, list.ID, row.ID, anna.ID, held.Version, raw(count.ID, nil)); err != nil {
		t.Fatal(err)
	}
	if err := db.TakeBackListField(person, list.ID, count.ID, anna.ID, 1); err != nil {
		t.Errorf("taking back an empty field the agent made: %v", err)
	}
	if err := db.TakeBackListField(person, list.ID, item.ID, anna.ID, fieldMark(item.ID).Head); err != nil {
		t.Fatalf("taking back the new name: %v", err)
	}
	fields := must(db.ListFields(ctx, list.ID, anna.ID))
	if len(fields) != 1 || fields[0].Name != "Item" || fieldMark(item.ID) != nil {
		t.Errorf("the fields after taking back: %+v", fields)
	}

	// A check ends the hint and keeps the values; a person's own change ends it; one that changes nothing leaves it.
	row1, _ := must2(db.ListRows(ctx, list.ID, anna.ID, firstRows))
	again := must(db.ChangeListRow(agent, list.ID, row.ID, anna.ID, row1[0].Version, raw(item.ID, "Cable 7 m")))
	if err := db.CheckListRow(person, list.ID, row.ID, anna.ID, again.Version); err != nil || rowMark(row.ID) != nil {
		t.Errorf("a check: %v", err)
	}
	later := must(db.ChangeListRow(agent, list.ID, row.ID, anna.ID, again.Version, raw(item.ID, "Cable 9 m")))
	if _, err := db.ChangeListRow(person, list.ID, row.ID, anna.ID, later.Version, raw(item.ID, "Cable 9 m")); err != nil || rowMark(row.ID) == nil {
		t.Errorf("a change that changes nothing took the hint: %v", err)
	}
	if _, err := db.ChangeListRow(person, list.ID, row.ID, anna.ID, later.Version, raw(item.ID, "Cable 10 m")); err != nil || rowMark(row.ID) != nil {
		t.Errorf("a person's own change left the hint: %v", err)
	}
	same := "Item"
	if _, err := db.ChangeListField(agent, list.ID, item.ID, anna.ID, &same, nil); err != nil || fieldMark(item.ID) != nil {
		t.Errorf("an agent's change that changes nothing marked the field: %v", err)
	}
}

// TestTakingBackAListRowKeepsTheHorizon: the values before are not shown to, nor brought back by, a person who did not
// read the list when they stood there (T-67).
func TestTakingBackAListRowKeepsTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	own := must(db.CreateCollection(ctx, anna, "Own", ""))
	if err := AddKinds(KindList); err != nil {
		t.Fatal(err)
	}
	list := must(db.CreateObject(ctx, anna, KindList, "Prices", own.ID))
	price := must(db.AddListField(asPerson(anna), list.ID, anna.ID, ListField{Name: "Price", Type: FieldText}))
	row := must(db.AddListRow(asPerson(anna), list.ID, anna.ID, raw(price.ID, "7000")))
	changed := must(db.ChangeListRow(asAgent(anna), list.ID, row.ID, anna.ID, 1, raw(price.ID, "on request")))
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, list.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	marks, _, err := db.ListRowMarks(ctx, list.ID, carl.ID, []string{row.ID})
	if err != nil || marks[row.ID].Head != changed.Version || marks[row.ID].Before != nil {
		t.Errorf("carl sees the values before: %+v %v", marks, err)
	}
	if err := db.TakeBackListRow(asPerson(carl), list.ID, row.ID, carl.ID, changed.Version); !errors.Is(err, ErrOlderThanHorizon) {
		t.Errorf("carl takes back what he does not see: %v", err)
	}
	if err := db.TakeBackListRow(asPerson(anna), list.ID, row.ID, anna.ID, changed.Version); err != nil {
		t.Errorf("anna, who read it: %v", err)
	}
}

// TestNoAgentChangesAListInAReviewedPlace: in a reviewed place an agent changes no list (T-129, T-35), at the doors and,
// for a copy, at commit; a person does.
func TestNoAgentChangesAListInAReviewedPlace(t *testing.T) {
	db, ctx := setup(t)
	space, list := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	row := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Cable")))
	if err := db.SetReviewed(person, space.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	name := "Article"
	for door, err := range map[string]error{
		"add a row": func() error { _, err := db.AddListRow(agent, list.ID, anna.ID, raw(item.ID, "x")); return err }(),
		"change a row": func() error {
			_, err := db.ChangeListRow(agent, list.ID, row.ID, anna.ID, 1, raw(item.ID, "x"))
			return err
		}(),
		"add a field": func() error {
			_, err := db.AddListField(agent, list.ID, anna.ID, ListField{Name: "New", Type: FieldText})
			return err
		}(),
		"change a field": func() error { _, err := db.ChangeListField(agent, list.ID, item.ID, anna.ID, &name, nil); return err }(),
		"copy a list in": func() error { _, err := db.Copy(agent, list.ID, anna.ID, space.ID, ""); return Refusal(err) }(),
	} {
		if !errors.Is(err, ErrReviewed) {
			t.Errorf("an agent may %s in a reviewed place: %v", door, err)
		}
	}
	if _, err := db.ChangeListRow(person, list.ID, row.ID, anna.ID, 1, raw(item.ID, "Cable 3 m")); err != nil {
		t.Errorf("a person in a reviewed place: %v", err)
	}
	if kids := must(db.Children(ctx, space.ID, anna.ID)); len(kids) != 1 {
		t.Errorf("the refused copy stayed: %+v", kids)
	}
}

// TestCopiesOfListsCarryTheHint: copying is no check (T-110), so a person's copy keeps the hints of the original, each
// row and field new in the copy; a copy an agent makes is a write of an agent and marks every row and field (T-128).
func TestCopiesOfListsCarryTheHint(t *testing.T) {
	db, ctx := setup(t)
	space, list := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	plain := must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, "Cable")))
	marked := must(db.AddListRow(agent, list.ID, anna.ID, raw(item.ID, "Plug")))
	count := func(listID string) (rows, fields int) {
		t.Helper()
		if err := db.pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM list_row_marks WHERE list = $1), (SELECT count(*) FROM list_field_marks WHERE list = $1)",
			listID).Scan(&rows, &fields); err != nil {
			t.Fatal(err)
		}
		return rows, fields
	}
	byPerson := must(db.Copy(person, list.ID, anna.ID, space.ID, ""))
	marks, total, err := db.ListRowMarks(ctx, byPerson.ID, anna.ID, []string{plain.ID, marked.ID})
	if err != nil || total != 1 || marks[marked.ID].Base != 0 || marks[marked.ID].By != "Anna Berg" {
		t.Errorf("a person's copy: %+v %d %v", marks, total, err)
	}
	if rows, fields := count(byPerson.ID); rows != 1 || fields != 0 {
		t.Errorf("a person's copy marks %d rows and %d fields", rows, fields)
	}
	byAgent := must(db.Copy(agent, list.ID, anna.ID, space.ID, ""))
	if rows, fields := count(byAgent.ID); rows != 2 || fields != 1 {
		t.Errorf("an agent's copy marks %d rows and %d fields", rows, fields)
	}
}

// must2 is must for two values.
func must2[T, U any](a T, b U, err error) (T, U) {
	if err != nil {
		panic(err)
	}
	return a, b
}

// TestMovingTheFieldsOfAList: a person puts a field after another or first (T-140), and the order holds for the fields
// and the copy; a reader moves none, and a move ends no hint of AI; an agent moves too, with no hint (T-185).
func TestMovingTheFieldsOfAList(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person := asPerson(anna)
	field := func(name string) string {
		return must(db.AddListField(person, list.ID, anna.ID, ListField{Name: name, Type: FieldText})).ID
	}
	a, b, c := field("A"), field("B"), field("C")
	if _, err := db.ChangeListField(asAgent(anna), list.ID, b, anna.ID, ptr("B2"), nil); err != nil {
		t.Fatal(err)
	}
	order := func() string {
		t.Helper()
		var names []string
		for _, f := range must(db.ListFields(ctx, list.ID, anna.ID)) {
			names = append(names, f.Name)
		}
		return strings.Join(names, ",")
	}
	if err := db.MoveListField(person, list.ID, c, anna.ID, ""); err != nil || order() != "C,A,B2" {
		t.Fatalf("first: %s %v", order(), err)
	}
	if err := db.MoveListField(person, list.ID, c, anna.ID, b); err != nil || order() != "A,B2,C" {
		t.Fatalf("last: %s %v", order(), err)
	}
	if err := db.MoveListField(person, list.ID, a, anna.ID, b); err != nil || order() != "B2,A,C" {
		t.Fatalf("after another: %s %v", order(), err)
	}
	if marks := must(db.ListFieldMarks(ctx, list.ID, anna.ID)); len(marks) != 1 || marks[b].Name != "B" {
		t.Errorf("a person's move ends a hint: %+v", marks)
	}
	for name, err := range map[string]error{
		"a field not there":   db.MoveListField(person, list.ID, "nofield", anna.ID, ""),
		"after one not there": db.MoveListField(person, list.ID, a, anna.ID, "nofield"),
		"after itself":        db.MoveListField(person, list.ID, a, anna.ID, a),
		"a reader":            db.MoveListField(asPerson(bob), list.ID, a, bob.ID, ""),
	} {
		if err == nil {
			t.Errorf("%s moves a field", name)
		}
	}
	if order() != "B2,A,C" {
		t.Errorf("a refused move changed the order: %s", order())
	}
	if err := db.MoveListField(asAgent(anna), list.ID, c, anna.ID, ""); err != nil || order() != "C,B2,A" {
		t.Errorf("an agent moves a field: %s %v", order(), err)
	}
	if marks := must(db.ListFieldMarks(ctx, list.ID, anna.ID)); len(marks) != 1 || marks[b].Name != "B" {
		t.Errorf("an agent's move opens no hint: %+v", marks)
	}
}

// TestCheckingAListEndsTheWindowOfReads: a person who checks a change of a row or field of a list that her own agent
// wrote after reading narrower content ends the window of what that agent read, as with a block (T-38, T-153). A change
// without the mark, or one another person's agent wrote, leaves it.
func TestCheckingAListEndsTheWindowOfReads(t *testing.T) {
	db, ctx := setup(t)
	space, list := newList(t, db, ctx)
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	person, wider, plain, bobs := asPerson(anna), WithWider(asAgent(anna)), asAgent(anna), WithWider(asAgent(bob))
	item := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	rows := map[string]ListRow{}
	for _, name := range []string{"marked", "plain", "bobs"} {
		rows[name] = must(db.AddListRow(person, list.ID, anna.ID, raw(item.ID, name)))
	}
	must(db.ChangeListRow(wider, list.ID, rows["marked"].ID, anna.ID, 1, raw(item.ID, "marked by AI")))
	must(db.ChangeListRow(plain, list.ID, rows["plain"].ID, anna.ID, 1, raw(item.ID, "plain by AI")))
	must(db.ChangeListRow(bobs, list.ID, rows["bobs"].ID, bob.ID, 1, raw(item.ID, "by bob's agent")))
	markedField := must(db.AddListField(wider, list.ID, anna.ID, ListField{Name: "Marked", Type: FieldText}))
	plainField := must(db.AddListField(plain, list.ID, anna.ID, ListField{Name: "Plain", Type: FieldText}))
	bobsField := must(db.AddListField(bobs, list.ID, bob.ID, ListField{Name: "Bobs", Type: FieldText}))

	reads := func(account string) int {
		t.Helper()
		var n int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM agent_reads WHERE account = $1", account).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	read := func() {
		t.Helper()
		for _, who := range []string{anna.ID, bob.ID} {
			if err := db.NoteAgentRead(ctx, who, list.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	checkRow := func(name string) {
		t.Helper()
		marks, _, err := db.ListRowMarks(ctx, list.ID, anna.ID, []string{rows[name].ID})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.CheckListRow(person, list.ID, rows[name].ID, anna.ID, marks[rows[name].ID].Head); err != nil {
			t.Fatalf("check %s: %v", name, err)
		}
	}
	checkField := func(id string) {
		t.Helper()
		marks, err := db.ListFieldMarks(ctx, list.ID, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.CheckListField(person, list.ID, id, anna.ID, marks[id].Head); err != nil {
			t.Fatalf("check field %s: %v", id, err)
		}
	}
	read()
	checkRow("plain")
	checkRow("bobs")
	checkField(plainField.ID)
	checkField(bobsField.ID)
	if reads(anna.ID) != 1 || reads(bob.ID) != 1 {
		t.Fatalf("checks without the mark or of another's agent ended a window: anna %d, bob %d", reads(anna.ID), reads(bob.ID))
	}
	checkRow("marked")
	if reads(anna.ID) != 0 || reads(bob.ID) != 1 {
		t.Errorf("the check of a marked row: anna %d, bob %d", reads(anna.ID), reads(bob.ID))
	}
	read()
	checkField(markedField.ID)
	if reads(anna.ID) != 0 || reads(bob.ID) != 1 {
		t.Errorf("the check of a marked field: anna %d, bob %d", reads(anna.ID), reads(bob.ID))
	}
}
