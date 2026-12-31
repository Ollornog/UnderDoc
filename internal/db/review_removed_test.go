// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// Text of an agent that nobody checked keeps its hint through "deleted everywhere" (T-170, ADR-33): restored or kept as a
// copy, it asks to be checked again; what people wrote comes back without a hint.
func TestWhatWasDeletedEverywhereKeepsItsHint(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	person, agent := asPerson(anna), asAgent(anna)
	pages := 0
	page := func(title string) Object {
		t.Helper()
		pages++
		return must(db.CreatePageOf(person, anna, title, team.ID, "", pagekind.HowTo))
	}
	// gone writes a block, embeds it elsewhere and deletes it everywhere as by; it returns both pages and what was removed.
	gone := func(written, by context.Context, body string) (src, use Object, block string, removed int64) {
		t.Helper()
		src, use = page("Source"), page("Use")
		block = must(db.AddBlock(written, src.ID, anna.ID, "", body)).ID
		must(db.AddBlock(person, use.ID, anna.ID, "", `::embed{ref="`+src.ID+`#`+block+`"}`))
		if err := db.DeleteBlockWays(by, src.ID, block, anna.ID, map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
			t.Fatal(err)
		}
		if err := db.pool.QueryRow(ctx, "SELECT id FROM removed WHERE page = $1", src.ID).Scan(&removed); err != nil {
			t.Fatal(err)
		}
		return src, use, block, removed
	}
	changes := func(o Object) []AIChange {
		t.Helper()
		return must(db.AIChanges(person, o.ID, anna.ID))
	}

	// A person deletes what an agent wrote: their change ends the hint, and restoring opens it again.
	src, _, block, id := gone(agent, person, "Written by an agent.")
	if got := changes(src); len(got) != 0 {
		t.Fatalf("after the person deleted: %+v", got)
	}
	if err := db.RestoreRemoved(person, id, anna.ID); err != nil {
		t.Fatal(err)
	}
	got := changes(src)
	if len(got) != 1 || got[0].Block != block || got[0].Base != 0 || got[0].Deleted || got[0].By != "Anna Berg" || got[0].At.IsZero() {
		t.Errorf("restored: %+v", got)
	} else {
		// It is a hint as any other: taking it back takes the block out again.
		if err := db.TakeBack(person, src.ID, block, anna.ID, got[0].Head, map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
			t.Fatal(err)
		}
		if b := must(db.Blocks(person, src.ID, anna.ID)); len(b) != 0 || len(changes(src)) != 0 {
			t.Errorf("taken back: %+v %+v", b, changes(src))
		}
	}

	// An agent changed what a person wrote: restored, taking back brings the person's text, not nothing.
	src, use := page("Changed"), page("Use of changed")
	changed := must(db.AddBlock(person, src.ID, anna.ID, "", "What a person wrote."))
	must(db.EditBlock(agent, src.ID, changed.ID, anna.ID, "What an agent made of it."))
	must(db.AddBlock(person, use.ID, anna.ID, "", `::embed{ref="`+src.ID+`#`+changed.ID+`"}`))
	if err := db.DeleteBlockWays(person, src.ID, changed.ID, anna.ID, map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
		t.Fatal(err)
	}
	if err := db.pool.QueryRow(ctx, "SELECT id FROM removed WHERE page = $1", src.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := db.RestoreRemoved(person, id, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got = changes(src); len(got) != 1 || got[0].Base == 0 {
		t.Errorf("restored after an agent's change: %+v", got)
	} else {
		if err := db.TakeBack(person, src.ID, changed.ID, anna.ID, got[0].Head, map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
			t.Fatal(err)
		}
		if b := must(db.Blocks(person, src.ID, anna.ID)); len(b) != 1 || b[0].Body != "What a person wrote." {
			t.Errorf("taken back: %+v", b)
		}
	}

	// A part of an agent's text taken out everywhere comes back into its block with the hint, and taking back takes only
	// the part out again.
	src, use = page("Parts"), page("Use of parts")
	whole := must(db.AddBlock(agent, src.ID, anna.ID, "", "The <!-- part t1 -->figure<!-- /part t1 --> of an agent."))
	must(db.AddBlock(person, use.ID, anna.ID, "", `Now :embed{ref="`+src.ID+`#`+whole.ID+`.t1"}.`))
	must(db.EditBlockWays(person, src.ID, whole.ID, anna.ID, "Nothing left.", map[string]Way{"*": {Way: WayEverywhere}}))
	if err := db.pool.QueryRow(ctx, "SELECT id FROM removed WHERE page = $1", src.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := db.RestoreRemoved(person, id, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got = changes(src); len(got) != 1 || got[0].Base == 0 {
		t.Errorf("a part restored: %+v", got)
	} else {
		if err := db.TakeBack(person, src.ID, whole.ID, anna.ID, got[0].Head, map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
			t.Fatal(err)
		}
		if b := must(db.Blocks(person, src.ID, anna.ID)); len(b) != 1 || b[0].Body != "Nothing left." {
			t.Errorf("the part taken back: %+v", b)
		}
	}

	// Keeping a copy takes the hint into the block of the use.
	_, use, _, id = gone(agent, person, "Also by an agent.")
	if err := db.KeepCopy(person, id, use.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if b := must(db.Blocks(person, use.ID, anna.ID)); len(b) != 1 || b[0].Body != "Also by an agent." {
		t.Fatalf("the copy: %+v", b)
	}
	if got := changes(use); len(got) != 1 || got[0].By != "Anna Berg" {
		t.Errorf("the hint of the copy: %+v", got)
	}

	// What people wrote stays plain both ways.
	src, _, _, id = gone(person, person, "By a person.")
	if err := db.RestoreRemoved(person, id, anna.ID); err != nil {
		t.Fatal(err)
	}
	_, use, _, kept := gone(person, person, "Also by a person.")
	if err := db.KeepCopy(person, kept, use.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if len(changes(src)) != 0 || len(changes(use)) != 0 {
		t.Errorf("people's text: %+v %+v", changes(src), changes(use))
	}

	// An agent deletes what people wrote, a person brings it back: nothing is left to check.
	src, _, _, id = gone(person, agent, "Deleted by an agent.")
	if len(changes(src)) != 1 {
		t.Fatalf("the deletion of the agent is to check: %+v", changes(src))
	}
	if err := db.RestoreRemoved(person, id, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := changes(src); len(got) != 0 {
		t.Errorf("brought back after an agent's deletion: %+v", got)
	}

	// Restored by an agent, it is a write of an agent as any other.
	src, _, _, id = gone(person, person, "Brought back by an agent.")
	if err := db.RestoreRemoved(agent, id, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := changes(src); len(got) != 1 {
		t.Errorf("an agent restores: %+v", got)
	}
}
