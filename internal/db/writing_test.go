// SPDX-License-Identifier: MIT

package db

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// writingPlaces is a shared collection of Anna that Bob edits, with three folders: one of people only, one of agents
// only and one that writes together, each with a page of two blocks, and a list in each of the first two.
type writingPlaces struct {
	team, humans, bots, mixed        Object
	humanPage, botPage, mixedPage    Object
	humanBlock, botBlock, mixedBlock Block
	humanList, botList               Object
}

func newWritingPlaces(t *testing.T, db *DB) writingPlaces {
	t.Helper()
	person := asPerson(anna)
	if err := AddKinds(KindList); err != nil {
		t.Fatal(err)
	}
	var p writingPlaces
	p.team = must(db.createShared(inMain(), anna, "Team"))
	if err := db.SetGrant(person, p.team.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	folder := func(title, mode string) (Object, Object, Block) {
		t.Helper()
		f := must(db.CreateFolder(person, anna, title, p.team.ID))
		page := must(db.CreatePageOf(person, anna, title+" page", f.ID, "", pagekind.HowTo))
		b := must(db.AddBlock(person, page.ID, anna.ID, "", "First words of "+title+"."))
		if mode != WritingInherit {
			if err := db.SetWriting(person, f.ID, Actor{ID: anna.ID}, mode); err != nil {
				t.Fatalf("set %s on %s: %v", mode, title, err)
			}
		}
		return f, page, b
	}
	p.humans, p.humanPage, p.humanBlock = folder("Humans", WritingPeople)
	p.mixed, p.mixedPage, p.mixedBlock = folder("Mixed", WritingInherit)
	// The lists are made before the mode of their folders is set, as content that was there already.
	p.bots = must(db.CreateFolder(person, anna, "Bots", p.team.ID))
	p.botPage = must(db.CreatePageOf(person, anna, "Bots page", p.bots.ID, "", pagekind.HowTo))
	p.botBlock = must(db.AddBlock(person, p.botPage.ID, anna.ID, "", "First words of Bots."))
	p.botList = must(db.CreateObject(person, anna, KindList, "Bot orders", p.bots.ID))
	if err := db.SetWriting(person, p.bots.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(person, p.humans.ID, Actor{ID: anna.ID}, WritingInherit); err != nil {
		t.Fatal(err)
	}
	p.humanList = must(db.CreateObject(person, anna, KindList, "Human orders", p.humans.ID))
	if err := db.SetWriting(person, p.humans.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	return p
}

// privateNotes is the collection of Anna's private notes.
func privateNotes(t *testing.T, db *DB) Object {
	t.Helper()
	for _, c := range must(db.Collections(inMain(), anna.ID)) {
		if c.Private {
			return c
		}
	}
	t.Fatal("anna has no notes")
	return Object{}
}

// refusedBy tells that a write was refused by the mode of its place, and by nothing else.
func refusedBy(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) || !errors.Is(err, ErrNotAllowed) {
		t.Errorf("%s: refused by the mode (%v), got %v", what, want, err)
	}
}

// TestWritingModeIsSetByWhoManages: the mode of a collection, folder or page is set by who manages it, in the browser,
// never by an agent, a key or an app password, nor in private notes; below a place that sets one, another mode needs
// manage there too (F1 of ADR-45); the state says where the mode holds from.
func TestWritingModeIsSetByWhoManages(t *testing.T) {
	db := open(t)
	p := newWritingPlaces(t, db)
	if s, err := db.WritingStateOf(asPerson(anna), p.humanPage.ID, anna.ID); err != nil || s.Here != "" || s.Mode != WritingPeople || s.From != p.humans.ID || !s.MaySet {
		t.Errorf("the page holds people only from its folder: %+v %v", s, err)
	}
	if s, err := db.WritingStateOf(asPerson(anna), p.mixedPage.ID, anna.ID); err != nil || s.Mode != WritingTogether || s.From != "" {
		t.Errorf("where nothing is set, people and agents write together: %+v %v", s, err)
	}
	if s, _ := db.WritingStateOf(asAgent(anna), p.bots.ID, anna.ID); s.MaySet {
		t.Error("an agent is never offered the switch")
	}
	if err := db.SetWriting(asAgent(anna), p.bots.ID, Actor{ID: anna.ID}, WritingPeople); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent never switches it: %v", err)
	}
	for _, kind := range []string{account.AuthAppPassword, "key"} {
		u := anna
		u.AuthKind = kind
		if err := db.SetWriting(account.With(inMain(), u), p.bots.ID, Actor{ID: anna.ID}, WritingPeople); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s never switches it: %v", kind, err)
		}
	}
	if err := db.SetWriting(asPerson(bob), p.mixed.ID, Actor{ID: bob.ID}, WritingAgents); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("who only edits does not switch it: %v", err)
	}
	if err := db.SetWriting(asPerson(anna), p.mixed.ID, Actor{ID: anna.ID}, "robots"); !errors.Is(err, ErrWriting) {
		t.Errorf("no such mode: %v", err)
	}
	// Bob owns a page of his own in the folder of people only: he manages it, but does not leave the rule of the folder.
	own := must(db.CreatePageOf(asPerson(bob), bob, "Bob's notes", p.humans.ID, "", pagekind.HowTo))
	if err := db.SetWriting(asPerson(bob), own.ID, Actor{ID: bob.ID}, WritingTogether); !errors.Is(err, ErrWritingAbove) {
		t.Errorf("an owner does not evade the mode of the folder: %v", err)
	}
	if err := db.SetWriting(asPerson(bob), own.ID, Actor{ID: bob.ID}, WritingPeople); err != nil {
		t.Errorf("the mode that holds anyway may be set: %v", err)
	}
	if err := db.SetWriting(asPerson(anna), own.ID, Actor{ID: anna.ID}, WritingTogether); err != nil {
		t.Errorf("who manages the folder sets another mode below it: %v", err)
	}
	if s, _ := db.WritingStateOf(asPerson(bob), own.ID, bob.ID); s.Here != WritingTogether || s.Mode != WritingTogether {
		t.Errorf("the page writes together now: %+v", s)
	}
	// Private notes have no mode: only their owner writes them.
	notes := privateNotes(t, db)
	if err := db.SetWriting(asPerson(anna), notes.ID, Actor{ID: anna.ID}, WritingAgents); !errors.Is(err, ErrPrivate) {
		t.Errorf("private notes take no mode: %v", err)
	}
	if s, err := db.WritingStateOf(asPerson(anna), notes.ID, anna.ID); err != nil || s.MaySet || s.Mode != WritingTogether {
		t.Errorf("private notes are not offered a mode: %+v %v", s, err)
	}
	// Nothing changes the column behind the application's back through an agent's connection.
	if _, err := db.pool.Exec(asAgent(anna), "UPDATE objects SET writing = 'together' WHERE id = $1", p.humans.ID); !errors.Is(Refusal(err), ErrPeopleOnly) {
		t.Errorf("the guard of the database keeps the mode from agents: %v", err)
	}
}

// TestPeopleOnlyKeepsAgentsOut: in a place of people only, an agent reads, but no door writes: the editor, comments,
// pages and folders, renaming, tags, the trash, moving in and out, copying in, uploads and lists. People write as
// before, and an agent writes beside it, where people and agents write together.
func TestPeopleOnlyKeepsAgentsOut(t *testing.T) {
	db := open(t)
	p := newWritingPlaces(t, db)
	agent := asAgent(anna)
	if _, err := db.Blocks(agent, p.humanPage.ID, anna.ID); err != nil {
		t.Errorf("an agent reads a place of people only: %v", err)
	}
	_, err := db.AddBlock(agent, p.humanPage.ID, anna.ID, p.humanBlock.ID, "An agent adds.")
	refusedBy(t, "add a block", err, ErrPeopleOnly)
	_, err = db.EditBlock(agent, p.humanPage.ID, p.humanBlock.ID, anna.ID, "An agent changes.")
	refusedBy(t, "edit a block", err, ErrPeopleOnly)
	refusedBy(t, "delete a block", db.DeleteBlock(agent, p.humanPage.ID, p.humanBlock.ID, anna.ID), ErrPeopleOnly)
	_, err = db.AddComment(agent, p.humanPage.ID, anna.ID, "", "An agent remarks.", 0)
	refusedBy(t, "comment", err, ErrPeopleOnly)
	_, err = db.CreatePageOf(agent, anna, "Agent page", p.humans.ID, "", pagekind.HowTo)
	refusedBy(t, "create a page", err, ErrPeopleOnly)
	_, err = db.CreateFolder(agent, anna, "Agent folder", p.humans.ID)
	refusedBy(t, "create a folder", err, ErrPeopleOnly)
	_, err = db.Rename(agent, p.humanPage.ID, anna.ID, "Renamed by an agent")
	refusedBy(t, "rename", err, ErrPeopleOnly)
	_, err = db.SetTags(agent, p.humanPage.ID, anna.ID, []string{"agent"})
	refusedBy(t, "tags", err, ErrPeopleOnly)
	refusedBy(t, "trash", db.Delete(agent, p.humanPage.ID, anna.ID), ErrPeopleOnly)
	// Moving checks both ends: out of people only, and from together into people only.
	_, err = db.Move(agent, p.humanPage.ID, anna.ID, p.mixed.ID, "")
	refusedBy(t, "move out of people only", err, ErrPeopleOnly)
	_, err = db.Move(agent, p.mixedPage.ID, anna.ID, p.humans.ID, "")
	refusedBy(t, "move from together into people only", err, ErrPeopleOnly)
	_, err = db.Copy(agent, p.mixedPage.ID, anna.ID, p.humans.ID, "")
	refusedBy(t, "copy into people only", err, ErrPeopleOnly)
	_, err = db.StartUpload(agent, anna.ID, UploadTarget{Page: p.humanPage.ID}, "agent.pdf", 4)
	refusedBy(t, "attach to a page of people only", err, ErrPeopleOnly)
	field := must(db.AddListField(asPerson(anna), p.humanList.ID, anna.ID, ListField{Name: "Item", Type: "text"}))
	_, err = db.AddListRow(agent, p.humanList.ID, anna.ID, map[string]json.RawMessage{field.ID: json.RawMessage(`"bolts"`)})
	refusedBy(t, "add a list row", err, ErrPeopleOnly)
	_, err = db.AddListField(agent, p.humanList.ID, anna.ID, ListField{Name: "Agent field", Type: "text"})
	refusedBy(t, "add a list field", err, ErrPeopleOnly)
	// The page is as it was, and what was refused left nothing behind.
	if got := pageText(t, db, p.humanPage.ID, anna.ID); len(got) != 1 || got[0] != p.humanBlock.ID+":First words of Humans." {
		t.Errorf("the page is untouched: %v", got)
	}
	// People write there as before.
	if _, err := db.AddBlock(asPerson(bob), p.humanPage.ID, bob.ID, p.humanBlock.ID, "Bob adds."); err != nil {
		t.Errorf("a person writes in a place of people only: %v", err)
	}
	moved := must(db.CreatePageOf(asPerson(anna), anna, "Moved by Anna", p.mixed.ID, "", pagekind.HowTo))
	if _, err := db.Move(asPerson(anna), moved.ID, anna.ID, p.humans.ID, ""); err != nil {
		t.Errorf("a person moves into a place of people only: %v", err)
	}
	// Restoring checks where it lands: a page an agent trashed out of a place writing together does not come back by
	// an agent's hand once the place is of people only.
	gone := must(db.CreatePageOf(agent, anna, "Gone", p.mixed.ID, "", pagekind.HowTo))
	if err := db.Delete(agent, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(asPerson(anna), p.mixed.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	_, err = db.Restore(agent, gone.ID, anna.ID)
	refusedBy(t, "restore into people only", err, ErrPeopleOnly)
	if err := db.SetWriting(asPerson(anna), p.mixed.ID, Actor{ID: anna.ID}, WritingInherit); err != nil {
		t.Fatal(err)
	}
	// Together, an agent writes as its person may, and moves out of it into it again, but not into people only.
	if _, err := db.AddBlock(agent, p.mixedPage.ID, anna.ID, p.mixedBlock.ID, "An agent adds."); err != nil {
		t.Errorf("together, an agent writes: %v", err)
	}
	other := must(db.CreatePageOf(agent, anna, "Agent page", p.mixed.ID, "", pagekind.HowTo))
	_, err = db.Move(agent, other.ID, anna.ID, p.humans.ID, "")
	refusedBy(t, "move a page of an agent into people only", err, ErrPeopleOnly)
	if _, err := db.Move(agent, other.ID, anna.ID, p.bots.ID, ""); err != nil {
		t.Errorf("an agent moves from together into agents only: %v", err)
	}
}

// TestAgentsOnlyKeepsPeopleToReview: in a place of agents only, people read, comment, check and take back, but no door
// of theirs writes: the editor, pages and folders, the trash and restoring into it, moving in and out, copying in,
// uploads, lists and the share. An agent writes there as its person may.
func TestAgentsOnlyKeepsPeopleToReview(t *testing.T) {
	db := open(t)
	p := newWritingPlaces(t, db)
	person := asPerson(anna)
	agent := asAgent(anna)
	// The agent writes, and leaves a change for people to check.
	if _, err := db.EditBlock(agent, p.botPage.ID, p.botBlock.ID, anna.ID, "An agent rewrites the bots."); err != nil {
		t.Fatalf("an agent writes in a place of agents only: %v", err)
	}
	_, err := db.AddBlock(person, p.botPage.ID, anna.ID, p.botBlock.ID, "Anna adds.")
	refusedBy(t, "add a block", err, ErrAgentsOnly)
	_, err = db.EditBlock(person, p.botPage.ID, p.botBlock.ID, anna.ID, "Anna changes.")
	refusedBy(t, "edit a block", err, ErrAgentsOnly)
	refusedBy(t, "delete a block", db.DeleteBlock(person, p.botPage.ID, p.botBlock.ID, anna.ID), ErrAgentsOnly)
	_, err = db.CreatePageOf(person, anna, "Anna's page", p.bots.ID, "", pagekind.HowTo)
	refusedBy(t, "create a page", err, ErrAgentsOnly)
	_, err = db.Rename(person, p.botPage.ID, anna.ID, "Renamed by Anna")
	refusedBy(t, "rename", err, ErrAgentsOnly)
	refusedBy(t, "trash", db.Delete(person, p.botPage.ID, anna.ID), ErrAgentsOnly)
	_, err = db.Move(person, p.botPage.ID, anna.ID, p.mixed.ID, "")
	refusedBy(t, "move out of agents only", err, ErrAgentsOnly)
	_, err = db.Move(person, p.mixedPage.ID, anna.ID, p.bots.ID, "")
	refusedBy(t, "move into agents only", err, ErrAgentsOnly)
	_, err = db.Copy(person, p.mixedPage.ID, anna.ID, p.bots.ID, "")
	refusedBy(t, "copy into agents only", err, ErrAgentsOnly)
	_, err = db.StartUpload(person, anna.ID, UploadTarget{Page: p.botPage.ID}, "anna.pdf", 4)
	refusedBy(t, "attach to a page of agents only", err, ErrAgentsOnly)
	field := must(db.AddListField(agent, p.botList.ID, anna.ID, ListField{Name: "Item", Type: "text"}))
	_, err = db.AddListRow(person, p.botList.ID, anna.ID, map[string]json.RawMessage{field.ID: json.RawMessage(`"nuts"`)})
	refusedBy(t, "add a list row", err, ErrAgentsOnly)
	refusedBy(t, "delete a list field", db.DeleteListField(person, p.botList.ID, field.ID, anna.ID), ErrAgentsOnly)
	// Restoring checks where it lands: a page trashed out of a place writing together does not come back into a place
	// of agents only by a person's hand.
	if err := db.SetWriting(person, p.bots.ID, Actor{ID: anna.ID}, WritingInherit); err != nil {
		t.Fatal(err)
	}
	gone := must(db.CreatePageOf(person, anna, "Gone", p.bots.ID, "", pagekind.HowTo))
	if err := db.Delete(person, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(person, p.bots.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	_, err = db.Restore(person, gone.ID, anna.ID)
	refusedBy(t, "restore into agents only", err, ErrAgentsOnly)
	// People review: they comment, see the change, check it or take it back.
	if _, err := db.AddComment(person, p.botPage.ID, anna.ID, "", "Anna remarks.", 0); err != nil {
		t.Errorf("people comment in a place of agents only: %v", err)
	}
	if !db.MayReview(person, p.botPage, anna.ID) || db.MayEdit(person, p.botPage, anna.ID) {
		t.Error("people review there, and do not edit")
	}
	if db.MayReview(agent, p.botPage, anna.ID) {
		t.Error("an agent never reviews")
	}
	if _, err := db.ChangeOf(person, p.botPage.ID, p.botBlock.ID, anna.ID); err != nil {
		t.Errorf("people see an agent's change in a place of agents only: %v", err)
	}
	head := func() int64 {
		t.Helper()
		changes, err := db.AIChanges(person, p.botPage.ID, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		return changeOf(t, changes, p.botBlock.ID).Head
	}
	if err := db.TakeBack(person, p.botPage.ID, p.botBlock.ID, anna.ID, head(), nil); err != nil {
		t.Errorf("people take an agent's change back in a place of agents only: %v", err)
	}
	if got := pageText(t, db, p.botPage.ID, anna.ID); len(got) != 1 || got[0] != p.botBlock.ID+":First words of Bots." {
		t.Errorf("the change is taken back: %v", got)
	}
	must(db.EditBlock(agent, p.botPage.ID, p.botBlock.ID, anna.ID, "An agent rewrites the bots again."))
	if err := db.CheckChange(person, p.botPage.ID, p.botBlock.ID, anna.ID, head()); err != nil {
		t.Errorf("people check an agent's change in a place of agents only: %v", err)
	}
}

// TestFilesFollowTheMode: a library of the view Files takes the mode as the documents do, and from a space that names
// it as its files: uploads, new versions and file notes are refused to whom the mode leaves out, and the share over
// Samba gives a person of a place of agents only what they read, never what they write.
func TestFilesFollowTheMode(t *testing.T) {
	db := open(t)
	person, agent := asPerson(anna), asAgent(anna)
	library := must(db.createSharedFiles(inMain(), anna, "Library"))
	if err := db.SetGrant(person, library.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	drop := must(db.CreateFolder(person, anna, "Drop", library.ID))
	file := upload(t, db, anna.ID, UploadTarget{Parent: drop.ID}, "offer.pdf", 10, sha(1)).File
	notes := "Agreed in the call."
	if err := db.SetWriting(person, drop.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	_, err := db.StartUpload(agent, anna.ID, UploadTarget{Parent: drop.ID}, "agent.pdf", 4)
	refusedBy(t, "an agent uploads into people only", err, ErrPeopleOnly)
	_, err = db.StartUpload(agent, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 4)
	refusedBy(t, "an agent uploads a new version in people only", err, ErrPeopleOnly)
	_, err = db.SetFileNotes(agent, file.ID, anna.ID, NotesChange{Notes: &notes, Agent: true})
	refusedBy(t, "an agent writes file notes in people only", err, ErrPeopleOnly)
	if _, err := db.SetFileNotes(person, file.ID, anna.ID, NotesChange{Notes: &notes}); err != nil {
		t.Errorf("a person writes file notes in people only: %v", err)
	}
	if err := db.SetWriting(person, drop.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	_, err = db.StartUpload(person, anna.ID, UploadTarget{Parent: drop.ID}, "anna.pdf", 4)
	refusedBy(t, "a person uploads into agents only", err, ErrAgentsOnly)
	_, err = db.StartUpload(person, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 4)
	refusedBy(t, "a person uploads a new version in agents only", err, ErrAgentsOnly)
	_, err = db.SetFileNotes(person, file.ID, anna.ID, NotesChange{Notes: &notes})
	refusedBy(t, "a person writes file notes in agents only", err, ErrAgentsOnly)
	if _, err := db.StartUpload(agent, anna.ID, UploadTarget{Parent: drop.ID}, "agent.pdf", 4); err != nil {
		t.Errorf("an agent uploads into agents only: %v", err)
	}
	// The share (Samba, ADR-29) is a person's: it reads a place of agents only, and writes beside it.
	access, err := db.FolderAccess(inMain(), library.ID, []string{anna.ID, bob.ID})
	if err != nil {
		t.Fatal(err)
	}
	if access[drop.ID][anna.ID] != 1 || access[drop.ID][bob.ID] != 1 || access[library.ID][bob.ID] != 3 {
		t.Errorf("the share reads a place of agents only and writes beside it: %v", access)
	}
	// A space that names a library as its files lends it its mode, where the library sets none.
	if err := db.SetWriting(person, drop.ID, Actor{ID: anna.ID}, WritingInherit); err != nil {
		t.Fatal(err)
	}
	space := must(db.createShared(inMain(), anna, "Team"))
	if err := db.LinkSpaceFiles(person, space.ID, anna.ID, library.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(person, space.ID, Actor{ID: anna.ID}, WritingPeople); err != nil {
		t.Fatal(err)
	}
	_, err = db.StartUpload(agent, anna.ID, UploadTarget{Parent: drop.ID}, "agent.pdf", 4)
	refusedBy(t, "an agent uploads into the files of a space of people only", err, ErrPeopleOnly)
	if s, err := db.WritingStateOf(person, drop.ID, anna.ID); err != nil || s.Mode != WritingPeople || s.From != space.ID {
		t.Errorf("the files hold the mode of their space: %+v %v", s, err)
	}
}

// TestRulesPageAndPrivateKeepTheirWriters: in a place of agents only, the page of rules of a space stays with people
// (an agent never writes the rules it follows), and private notes know no mode.
func TestRulesPageAndPrivateKeepTheirWriters(t *testing.T) {
	db := open(t)
	p := newWritingPlaces(t, db)
	person := asPerson(anna)
	rules := must(db.CreatePageOf(person, anna, "Rules for agents", p.team.ID, "", pagekind.AgentNotes))
	if err := db.SetRulesPage(person, admin, rules.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWriting(person, p.team.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(person, p.mixedPage.ID, anna.ID, "", "Anna adds."); !errors.Is(err, ErrAgentsOnly) {
		t.Errorf("the space writes by agents only: %v", err)
	}
	if _, err := db.AddBlock(person, rules.ID, anna.ID, "", "Agents answer in English."); err != nil {
		t.Errorf("people write the rules of a space of agents only: %v", err)
	}
	notes := must(db.CreatePage(person, anna, "Mine", privateNotes(t, db).ID))
	if _, err := db.AddBlock(person, notes.ID, anna.ID, "", "A note of mine."); err != nil {
		t.Errorf("private notes know no mode: %v", err)
	}
}
