// SPDX-License-Identifier: MIT

package db

import (
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// The inbox lists the lists with a change of an agent to check (T-169): one entry each, for whoever may change the list,
// none once the hint is checked, lies in the trash of the list, or the module of lists is off for the person.
func TestTheInboxListsLists(t *testing.T) {
	db, ctx := setup(t)
	_, list := newList(t, db, ctx)
	person, agent := asPerson(anna), asAgent(anna)
	field := must(db.AddListField(person, list.ID, anna.ID, ListField{Name: "Item", Type: FieldText}))
	row := must(db.AddListRow(person, list.ID, anna.ID, raw(field.ID, "Cable")))

	entries := func(who account.User, off ...string) []InboxChange {
		t.Helper()
		in := must(db.InboxOf(asPerson(who), who.ID, off...))
		if in.Counts.ToCheck != len(in.ToCheck) {
			t.Errorf("%s: %d counted, %d listed", who.ID, in.Counts.ToCheck, len(in.ToCheck))
		}
		return in.ToCheck
	}
	if got := entries(anna); len(got) != 0 {
		t.Fatalf("a list only people wrote: %+v", got)
	}
	must(db.ChangeListRow(agent, list.ID, row.ID, anna.ID, row.Version, raw(field.ID, "Fuse")))
	added := must(db.AddListRow(agent, list.ID, anna.ID, raw(field.ID, "Plug")))
	got := entries(anna)
	if len(got) != 1 || got[0].Page != list.ID || got[0].Title != "Orders" || got[0].Block != "" || got[0].By != "Anna Berg" ||
		got[0].At.IsZero() || got[0].Wider || got[0].Deleted {
		t.Fatalf("one entry for the list, however many hints: %+v", got)
	}
	// Bob only reads the list, so he has nothing to check.
	if got := entries(bob); len(got) != 0 {
		t.Errorf("a reader: %+v", got)
	}
	if got := entries(anna, KindList); len(got) != 0 {
		t.Errorf("lists off for the person: %+v", got)
	}

	// The mark of narrower reading comes along.
	must(db.AddListRow(WithWider(agent), list.ID, anna.ID, raw(field.ID, "Lamp")))
	if got := entries(anna); len(got) != 1 || !got[0].Wider {
		t.Errorf("written after reading narrower content: %+v", got)
	}

	// Checked and deleted hints are gone; the rest keeps the entry.
	if err := db.CheckListRow(person, list.ID, added.ID, anna.ID, added.Version); err != nil {
		t.Fatal(err)
	}
	if got := entries(anna); len(got) != 1 {
		t.Errorf("one hint checked, others open: %+v", got)
	}
	// A hint on a field alone lists the list; every row with one goes into the trash.
	made := must(db.AddListField(agent, list.ID, anna.ID, ListField{Name: "Count", Type: FieldNumber}))
	all, _, err := db.ListRows(person, list.ID, anna.ID, firstRows)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range all {
		if err := db.DeleteListRow(person, list.ID, r.ID, anna.ID); err != nil {
			t.Fatal(err)
		}
	}
	if got := entries(anna); len(got) != 1 {
		t.Errorf("the hint of a field alone: %+v", got)
	}
	if err := db.DeleteListField(person, list.ID, made.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := entries(anna); len(got) != 0 {
		t.Errorf("every hint lies in the trash of the list: %+v", got)
	}
}
