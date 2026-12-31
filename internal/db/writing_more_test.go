// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestAModeIsNotCarriedPastTheOneAbove: a mode set below goes into a place whose mode differs only by the hand of who
// manages where that one is set (F1 of ADR-45): else an owner set together on a page where nothing is set and moved it
// into a place of people only. A copy carries no mode: it takes the one of where it lands.
func TestAModeIsNotCarriedPastTheOneAbove(t *testing.T) {
	db := open(t)
	p := newWritingPlaces(t, db)
	bobs := asPerson(bob)
	page := must(db.CreatePageOf(bobs, bob, "Bob's page", p.mixed.ID, "", pagekind.HowTo))
	if err := db.SetWriting(bobs, page.ID, Actor{ID: bob.ID}, WritingTogether); err != nil {
		t.Fatalf("where nothing is set above, the owner sets a mode: %v", err)
	}
	if _, err := db.Move(bobs, page.ID, bob.ID, p.humans.ID, ""); !errors.Is(err, ErrWritingAbove) {
		t.Errorf("a page carries its mode into people only: %v", err)
	}
	// So does a folder whose page below sets one.
	folder := must(db.CreateFolder(bobs, bob, "Bob's folder", p.mixed.ID))
	inner := must(db.CreatePageOf(bobs, bob, "Inner", folder.ID, "", pagekind.HowTo))
	if err := db.SetWriting(bobs, inner.ID, Actor{ID: bob.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(bobs, folder.ID, bob.ID, p.humans.ID, ""); !errors.Is(err, ErrWritingAbove) {
		t.Errorf("a folder carries a mode below it into people only: %v", err)
	}
	if s, _ := db.WritingStateOf(bobs, inner.ID, bob.ID); s.Mode != WritingAgents {
		t.Errorf("nothing moved: %+v", s)
	}
	// Who manages the folder of people only carries it there.
	if _, err := db.Move(asPerson(anna), page.ID, anna.ID, p.humans.ID, ""); err != nil {
		t.Errorf("who manages the place above moves a mode into it: %v", err)
	}
	// A copy takes the mode of where it lands.
	copied := must(db.Copy(bobs, inner.ID, bob.ID, p.humans.ID, ""))
	if s, _ := db.WritingStateOf(bobs, copied.ID, bob.ID); s.Here != "" || s.Mode != WritingPeople {
		t.Errorf("a copy carries no mode: %+v", s)
	}
}

// TestTheCheckAndTheGuardEachHold: the one check refuses the mode on its own (object_decide), and the guard of the
// database on its own refuses an agent's write to every table it holds, past any door.
func TestTheCheckAndTheGuardEachHold(t *testing.T) {
	db := open(t)
	p := newWritingPlaces(t, db)
	person, agent := asPerson(anna), asAgent(anna)
	via := func(ctx context.Context, obj, act string) string {
		t.Helper()
		var v string
		if err := db.pool.QueryRow(ctx, "SELECT (object_decide($1, $2, $3, request_agent(), true)).via", obj, anna.ID, act).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, act := range []string{ActComment, ActCreate, ActWrite, ActDelete} {
		if v := via(agent, p.humanPage.ID, act); v != ViaPeopleOnly {
			t.Errorf("an agent's %s in people only: %q", act, v)
		}
		if v := via(person, p.humanPage.ID, act); v == ViaPeopleOnly || v == ViaAgentsOnly {
			t.Errorf("a person's %s in people only: %q", act, v)
		}
		want := ViaAgentsOnly
		if act == ActComment {
			want = ""
		}
		if v := via(person, p.botPage.ID, act); (want == "" && v == ViaAgentsOnly) || (want != "" && v != want) {
			t.Errorf("a person's %s in agents only: %q", act, v)
		}
	}
	for _, act := range []string{ActRead, ActShare, ActManage} {
		if v := via(agent, p.humanPage.ID, act); v == ViaPeopleOnly {
			t.Errorf("the mode touches %s: %q", act, v)
		}
	}
	if db.MayEdit(agent, p.humanPage, anna.ID) || db.MayEdit(person, p.botPage, anna.ID) || !db.MayEdit(person, p.humanPage, anna.ID) {
		t.Error("whether one may edit follows the mode")
	}
	// The guard: what a person wrote there, an agent's connection changes in no table.
	field := must(db.AddListField(person, p.humanList.ID, anna.ID, ListField{Name: "Item", Type: "text"}))
	must(db.AddListRow(person, p.humanList.ID, anna.ID, map[string]json.RawMessage{field.ID: json.RawMessage(`"bolts"`)}))
	must(db.AddComment(person, p.humanPage.ID, anna.ID, "", "Anna remarks.", 0))
	for name, sql := range map[string]string{
		"objects":     "UPDATE objects SET title = 'Taken' WHERE id = $1",
		"blocks":      "UPDATE blocks SET body = 'Taken' WHERE page = $1",
		"comments":    "DELETE FROM comments WHERE page = $1",
		"list_fields": "UPDATE list_fields SET name = 'Taken' WHERE list = (SELECT id FROM objects WHERE parent = (SELECT parent FROM objects WHERE id = $1) AND kind = 'list')",
		"list_rows":   "DELETE FROM list_rows WHERE list = (SELECT id FROM objects WHERE parent = (SELECT parent FROM objects WHERE id = $1) AND kind = 'list')",
	} {
		tag, err := db.pool.Exec(agent, sql, p.humanPage.ID)
		if !errors.Is(Refusal(err), ErrPeopleOnly) {
			t.Errorf("the guard keeps %s from an agent: %v (%d rows)", name, err, tag.RowsAffected())
		}
	}
	// Beside it, together, the guard lets an agent's connection write.
	if _, err := db.pool.Exec(agent, "UPDATE blocks SET body = 'Agent words.' WHERE page = $1", p.mixedPage.ID); err != nil {
		t.Errorf("the guard lets an agent write together: %v", err)
	}
}

// TestMoreDoorsFollowTheMode: blocks moved between pages, both ends of them; lists changed and emptied; the share's
// own writes (Samba) for a person and a service account; an upload started before the switch and finished after; the
// trash and a move of a place above one of people only; and a reviewed place of people only, where an agent's change
// is refused, not proposed.
func TestMoreDoorsFollowTheMode(t *testing.T) {
	db, _ := setup(t)
	p := newWritingPlaces(t, db)
	person, agent := asPerson(anna), asAgent(anna)
	// Blocks moved between pages: out of people only, into it, and for a person in and out of agents only.
	_, err := db.MoveBlockTo(agent, p.humanPage.ID, p.humanBlock.ID, anna.ID, p.mixedPage.ID, "")
	refusedBy(t, "an agent moves a block out of people only", err, ErrPeopleOnly)
	_, err = db.MoveBlockTo(agent, p.mixedPage.ID, p.mixedBlock.ID, anna.ID, p.humanPage.ID, "")
	refusedBy(t, "an agent moves a block into people only", err, ErrPeopleOnly)
	_, err = db.MoveSectionTo(agent, p.mixedPage.ID, p.mixedBlock.ID, anna.ID, p.humanPage.ID, "")
	refusedBy(t, "an agent moves a section into people only", err, ErrPeopleOnly)
	_, err = db.MoveBlockTo(person, p.botPage.ID, p.botBlock.ID, anna.ID, p.mixedPage.ID, "")
	refusedBy(t, "a person moves a block out of agents only", err, ErrAgentsOnly)
	_, err = db.MoveBlockTo(person, p.mixedPage.ID, p.mixedBlock.ID, anna.ID, p.botPage.ID, "")
	refusedBy(t, "a person moves a block into agents only", err, ErrAgentsOnly)
	// Lists: a row changed and deleted.
	field := must(db.AddListField(person, p.humanList.ID, anna.ID, ListField{Name: "Item", Type: "text"}))
	row := must(db.AddListRow(person, p.humanList.ID, anna.ID, map[string]json.RawMessage{field.ID: json.RawMessage(`"bolts"`)}))
	_, err = db.ChangeListRow(agent, p.humanList.ID, row.ID, anna.ID, row.Version, map[string]json.RawMessage{field.ID: json.RawMessage(`"nuts"`)})
	refusedBy(t, "an agent changes a row in people only", err, ErrPeopleOnly)
	refusedBy(t, "an agent deletes a row in people only", db.DeleteListRow(agent, p.humanList.ID, row.ID, anna.ID), ErrPeopleOnly)
	botField := must(db.AddListField(agent, p.botList.ID, anna.ID, ListField{Name: "Item", Type: "text"}))
	botRow := must(db.AddListRow(agent, p.botList.ID, anna.ID, map[string]json.RawMessage{botField.ID: json.RawMessage(`"gears"`)}))
	_, err = db.ChangeListRow(person, p.botList.ID, botRow.ID, anna.ID, botRow.Version, map[string]json.RawMessage{botField.ID: json.RawMessage(`"cogs"`)})
	refusedBy(t, "a person changes a row in agents only", err, ErrAgentsOnly)
	refusedBy(t, "a person deletes a row in agents only", db.DeleteListRow(person, p.botList.ID, botRow.ID, anna.ID), ErrAgentsOnly)

	// The share writes as the account that wrote: a person into agents only, a service account into people only.
	library := must(db.createSharedFiles(inMain(), anna, "Library"))
	if err := db.SetGrant(person, library.ID, Actor{ID: anna.ID}, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	file := upload(t, db, anna.ID, UploadTarget{Parent: library.ID}, "offer.pdf", 10, sha(1)).File
	if err := db.SetWriting(person, library.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	_, err = db.ShareNewFile(db.AsWriter(inMain(), anna.ID), anna.ID, library.ID, "anna.pdf", sha(2), 10, "application/pdf")
	refusedBy(t, "a person's new file over the share in agents only", err, ErrAgentsOnly)
	_, err = db.ShareNewVersion(db.AsWriter(inMain(), anna.ID), anna.ID, file.ID, sha(2), 10, "application/pdf")
	refusedBy(t, "a person's new version over the share in agents only", err, ErrAgentsOnly)
	if err := db.SetWriting(person, library.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	svc := account.With(inMain(), account.User{ID: carl.ID, AuthKind: account.AuthAPIKey, Kind: account.KindService})
	_, err = db.ShareNewFile(svc, carl.ID, library.ID, "robot.pdf", sha(3), 10, "application/pdf")
	refusedBy(t, "a service account's new file over the share in people only", err, ErrPeopleOnly)

	// An upload started together and finished after the switch to people only lands nowhere.
	if err := db.SetWriting(person, library.ID, Actor{ID: anna.ID}, WritingInherit); err != nil {
		t.Fatal(err)
	}
	started := must(db.StartUpload(agent, anna.ID, UploadTarget{Parent: library.ID}, "late.pdf", 4))
	if err := db.Received(inMain(), started.ID, anna.ID, 0, 4); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(person, library.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	_, err = db.FinishUpload(agent, started.ID, anna.ID, sha(4), 4, "application/pdf", func() error { return nil })
	refusedBy(t, "an agent's upload finished after the switch to people only", err, ErrPeopleOnly)
	if err := db.SetWriting(person, library.ID, Actor{ID: anna.ID}, WritingInherit); err != nil {
		t.Fatal(err)
	}
	mine := must(db.StartUpload(person, anna.ID, UploadTarget{Parent: library.ID}, "mine.pdf", 4))
	if err := db.Received(inMain(), mine.ID, anna.ID, 0, 4); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(person, library.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	_, err = db.FinishUpload(person, mine.ID, anna.ID, sha(5), 4, "application/pdf", func() error { return nil })
	refusedBy(t, "a person's upload finished after the switch to agents only", err, ErrAgentsOnly)

	// A place above one of people only: an agent neither trashes it nor moves it, for what it would take along.
	outer := must(db.CreateFolder(person, anna, "Outer", p.mixed.ID))
	kept := must(db.CreatePageOf(person, anna, "Kept", outer.ID, "", pagekind.HowTo))
	if err := db.SetWriting(person, kept.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	// The tree is decided at once (T-68): what lies below and is closed to the agent does not go with it.
	if err := db.Delete(agent, outer.ID, anna.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent trashes a folder with a page of people only: %v", err)
	}
	if _, err := db.Move(agent, outer.ID, anna.ID, p.team.ID, ""); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent moves a folder with a page of people only: %v", err)
	}
	if o, err := db.Object(person, kept.ID, anna.ID); err != nil || o.Parent != outer.ID {
		t.Errorf("the page of people only stays where it was: %+v", o)
	}

	// Reviewed and of people only: an agent's change is refused, not kept as a proposal.
	if err := db.SetReviewed(person, p.humans.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	_, err = db.EditBlock(agent, p.humanPage.ID, p.humanBlock.ID, anna.ID, "Proposed?")
	var proposal *Proposed
	if errors.As(err, &proposal) {
		t.Errorf("people only keeps no proposal of an agent: %v", err)
	}
	refusedBy(t, "an agent's change in a reviewed place of people only", err, ErrPeopleOnly)
}

// TestProposalsAndASwitchOfTheMode: in a reviewed place of agents only, an agent's change waits as a proposal and a
// person accepts it; a switch of the mode applies nothing, so what waits stays for people to accept or drop. And a
// switch to people only that lands while an agent's write is open turns that write away when it commits.
func TestProposalsAndASwitchOfTheMode(t *testing.T) {
	db := open(t)
	p := newWritingPlaces(t, db)
	person, agent := asPerson(anna), asAgent(anna)
	if err := db.SetReviewed(person, p.bots.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	_, err := db.EditBlock(agent, p.botPage.ID, p.botBlock.ID, anna.ID, "An agent proposes.")
	first := proposed(t, err)[0]
	_, err = db.AddBlock(agent, p.botPage.ID, anna.ID, p.botBlock.ID, "An agent proposes more.")
	second := proposed(t, err)[0]
	if _, err := db.AcceptProposal(person, first, anna.ID, proposalOf(t, db, p.botPage.ID, anna.ID, first).Version, nil); err != nil {
		t.Errorf("a person accepts an agent's proposal in agents only: %v", err)
	}
	// The switch to people only leaves the other proposal waiting, and people decide it.
	if err := db.SetWriting(person, p.bots.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DropProposal(person, second, anna.ID); err != nil {
		t.Errorf("a person drops what waited before the switch: %v", err)
	}
	// An agent's write open across the switch: the guard decides it again when it commits.
	tx, err := db.pool.Begin(agent)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(agent) }()
	if _, err := tx.Exec(agent, "UPDATE blocks SET body = 'Late agent words.' WHERE page = $1", p.mixedPage.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(person, p.mixed.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatalf("the switch does not wait for an agent's open write: %v", err)
	}
	if err := tx.Commit(agent); !errors.Is(Refusal(err), ErrPeopleOnly) {
		t.Errorf("an agent's write open across the switch to people only lands: %v", err)
	}
	if got := pageText(t, db, p.mixedPage.ID, anna.ID); len(got) != 1 || got[0] != p.mixedBlock.ID+":First words of Mixed." {
		t.Errorf("the page is as it was: %v", got)
	}
}

// TestPeopleReviewFilesWhereOnlyAgentsWrite: in a library of agents only, a person checks an agent's version and its
// notes, and takes a version back by restoring the one before; a place of people only keeps an agent from restoring.
func TestPeopleReviewFilesWhereOnlyAgentsWrite(t *testing.T) {
	db := open(t)
	person, agent := asPerson(anna), asAgent(anna)
	library := must(db.createSharedFiles(inMain(), anna, "Library"))
	file := upload(t, db, anna.ID, UploadTarget{Parent: library.ID}, "offer.pdf", 10, sha(1)).File
	if err := db.SetWriting(person, library.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	u := must(db.StartUpload(agent, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 10))
	if err := db.Received(inMain(), u.ID, anna.ID, 0, 10); err != nil {
		t.Fatal(err)
	}
	done := must(db.FinishUpload(agent, u.ID, anna.ID, sha(2), 10, "application/pdf", func() error { return nil }))
	if _, err := db.pool.Exec(inMain(), "UPDATE file_versions SET wider = true WHERE file = $1 AND number = $2", file.ID, done.Version); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckFileVersion(person, file.ID, anna.ID, done.Version); err != nil {
		t.Errorf("a person checks an agent's version in agents only: %v", err)
	}
	summary := "An offer."
	must(db.SetFileNotes(agent, file.ID, anna.ID, NotesChange{Summary: &summary, Agent: true}))
	if _, err := db.pool.Exec(inMain(), "UPDATE file_notes SET summary_wider = true WHERE file = $1", file.ID); err != nil {
		t.Fatal(err)
	}
	notes := must(db.FileNotes(person, file.ID, anna.ID))
	if !notes.CanReview || notes.CanEdit {
		t.Errorf("a person reviews the notes, and does not edit them: %+v", notes)
	}
	if err := db.CheckFileNotes(person, file.ID, anna.ID, notes.Changed); err != nil {
		t.Errorf("a person checks an agent's notes in agents only: %v", err)
	}
	if _, err := db.RestoreVersion(person, file.ID, anna.ID, 1); err != nil {
		t.Errorf("a person takes an agent's version back in agents only: %v", err)
	}
	if err := db.SetWriting(person, library.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	_, err := db.RestoreVersion(agent, file.ID, anna.ID, 2)
	refusedBy(t, "an agent restores a version in people only", err, ErrPeopleOnly)
}
