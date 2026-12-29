// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// movedCorpus is reviewedGuide with a free folder beside the reviewed one, holding a how-to with one block, and a
// folder in the reviewed one holding an explanation. Bob may change everything and may not create in the reviewed
// folder or write its guide.
func movedCorpus(t *testing.T, db *DB) (folder, guide, free, loose, sub Object, second, looseBlock Block) {
	t.Helper()
	person := asPerson(anna)
	team, folder, guide, _, second := reviewedGuide(t, db)
	var err error
	if free, err = db.CreateFolder(person, anna, "Scratch", team.ID); err != nil {
		t.Fatal(err)
	}
	if loose, err = db.CreatePageOf(person, anna, "Loose", free.ID, "", pagekind.HowTo); err != nil {
		t.Fatal(err)
	}
	if looseBlock, err = db.AddBlock(person, loose.ID, anna.ID, "", "A loose step."); err != nil {
		t.Fatal(err)
	}
	if sub, err = db.CreateFolder(person, anna, "Older", folder.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreatePageOf(person, anna, "Old guide", sub.ID, "", pagekind.Explanation); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(inMain(), team.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(inMain(), folder.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, map[string]string{ActCreate: Deny}, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(inMain(), guide.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, map[string]string{ActWrite: Deny}, false); err != nil {
		t.Fatal(err)
	}
	return folder, guide, free, loose, sub, second, looseBlock
}

// TestAMoveAcrossTheBorderWaits (T-124): an agent that moves human documentation into a reviewed place, or a folder
// holding some out of one, proposes it. What moves in lies free until then: changed meanwhile, the proposal is stale.
// Who accepts needs the rights of the move themselves.
func TestAMoveAcrossTheBorderWaits(t *testing.T) {
	db, _ := setup(t)
	folder, _, free, loose, sub, _, looseBlock := movedCorpus(t, db)
	agent, person := asAgent(anna), asPerson(anna)
	_, err := db.Move(agent, loose.ID, anna.ID, folder.ID, "")
	first := proposed(t, err)[0]
	if o, _ := db.Object(person, loose.ID, anna.ID); o.Parent != free.ID {
		t.Fatalf("the page moved before it was accepted: %s", o.Parent)
	}
	if p := proposalOf(t, db, loose.ID, anna.ID, first); p.Op != ProposeMove || p.Stale {
		t.Errorf("the proposal of the move: %+v", p)
	}
	// The agent changes the page after it proposed: a person would take in what they did not see.
	if _, err := db.EditBlock(agent, loose.ID, looseBlock.ID, anna.ID, "A loose step, changed after."); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, loose.ID, anna.ID, first); !p.Stale {
		t.Errorf("the proposal is not stale after the page changed")
	}
	if _, err := db.AcceptProposal(person, first, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepting what changed since: %v", err)
	}
	_, err = db.Move(agent, loose.ID, anna.ID, folder.ID, "")
	again := proposed(t, err)[0]
	// Bob may change the page but may not create in the reviewed folder: he accepts nothing, and it keeps waiting.
	if _, err := db.AcceptProposal(asPerson(bob), again, bob.ID, 0, nil); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob accepts a move he may not make: %v", err)
	}
	if o, _ := db.Object(person, loose.ID, anna.ID); o.Parent != free.ID {
		t.Fatalf("the page moved by bob's accept: %s", o.Parent)
	}
	if _, err := db.AcceptProposal(person, again, anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if o, _ := db.Object(person, loose.ID, anna.ID); o.Parent != folder.ID {
		t.Errorf("anna's accept did not move it: %s", o.Parent)
	}
	// A folder holding human documentation moved out of the reviewed place waits too.
	_, err = db.Move(agent, sub.ID, anna.ID, free.ID, "")
	out := proposed(t, err)[0]
	if _, err := db.AcceptProposal(person, out, anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if o, _ := db.Object(person, sub.ID, anna.ID); o.Parent != free.ID {
		t.Errorf("the folder did not move out: %s", o.Parent)
	}
	// To the top it stays refused.
	if _, err := db.Move(agent, loose.ID, anna.ID, "", ""); !errors.Is(err, ErrReviewed) && !errors.Is(err, ErrPlace) && !errors.Is(err, ErrNotAllowed) {
		t.Errorf("to the top: %v", err)
	}
}

// TestABlockMovedBetweenPagesWaits (T-124): an agent's move of a block or a section between a page of human
// documentation of a reviewed place and another page waits as a proposal of the page it leaves, showing the text it
// takes and where to. Changed meanwhile it is stale; who accepts must be allowed to change both pages.
func TestABlockMovedBetweenPagesWaits(t *testing.T) {
	db, _ := setup(t)
	_, guide, _, loose, _, second, looseBlock := movedCorpus(t, db)
	agent, person := asAgent(anna), asPerson(anna)
	_, err := db.MoveBlockTo(agent, guide.ID, second.ID, anna.ID, loose.ID, "")
	out := proposed(t, err)[0]
	if got := pageText(t, db, guide.ID, anna.ID); len(got) != 2 {
		t.Fatalf("the block left before it was accepted: %v", got)
	}
	p := proposalOf(t, db, guide.ID, anna.ID, out)
	if p.Op != ProposeBlockMove || p.Value != "Loose" || len(p.Blocks) != 1 || p.Blocks[0].Body != "1. Open the backup." || p.Stale {
		t.Errorf("the proposal shows the block and where it goes: %+v", p)
	}
	if _, err := db.EditBlock(person, guide.ID, second.ID, anna.ID, "1. Open the backup of last night."); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, guide.ID, anna.ID, out); !p.Stale {
		t.Errorf("the proposal is not stale after the block changed")
	}
	if _, err := db.AcceptProposal(person, out, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepting a block that changed since: %v", err)
	}
	_, err = db.MoveBlockTo(agent, guide.ID, second.ID, anna.ID, loose.ID, looseBlock.ID)
	out = proposed(t, err)[0]
	if _, err := db.AcceptProposal(person, out, anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if got := pageText(t, db, guide.ID, anna.ID); len(got) != 1 {
		t.Errorf("the block is still in the guide: %v", got)
	}
	if got := pageText(t, db, loose.ID, anna.ID); len(got) != 2 || !slices.ContainsFunc(got, func(s string) bool { return s[len(s)-len("last night."):] == "last night." }) {
		t.Errorf("the block is not in the loose page: %v", got)
	}
	// A block moved from the free page into the guide waits as a proposal of the free page; bob, who may change the free
	// page but may not write the guide, accepts nothing.
	_, err = db.MoveBlockTo(agent, loose.ID, looseBlock.ID, anna.ID, guide.ID, "")
	single := proposed(t, err)[0]
	if _, err := db.AcceptProposal(asPerson(bob), single, bob.ID, 0, nil); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob accepts a block moved into a page he may not write: %v", err)
	}
	if got := pageText(t, db, loose.ID, anna.ID); len(got) != 2 {
		t.Errorf("bob's accept moved the block: %v", got)
	}
	if _, err := db.DropProposal(person, single, anna.ID); err != nil {
		t.Fatal(err)
	}
	// A section moved from the free page into the guide waits as a proposal of the free page; bob, who may not write the
	// guide, accepts nothing.
	_, err = db.MoveSectionTo(agent, loose.ID, looseBlock.ID, anna.ID, guide.ID, "")
	in := proposed(t, err)[0]
	if p := proposalOf(t, db, loose.ID, bob.ID, in); p.Op != ProposeSection || p.Value != "Restore" {
		t.Errorf("the proposal of the section: %+v", p)
	}
	if _, err := db.AcceptProposal(asPerson(bob), in, bob.ID, 0, nil); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob accepts a move into a page he may not write: %v", err)
	}
	if got := pageText(t, db, loose.ID, anna.ID); len(got) != 2 {
		t.Errorf("bob's accept moved something: %v", got)
	}
	if _, err := db.AcceptProposal(person, in, anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if got := pageText(t, db, guide.ID, anna.ID); len(got) < 2 {
		t.Errorf("the section is not in the guide: %v", got)
	}
}

// TestARestoreIntoAReviewedPlaceWaits (T-124): an agent that brings human documentation back from the trash into a
// reviewed place proposes it, as a proposal of the place. Who may not bring it back themselves (bob, whose trash it is
// not) neither sees nor accepts it; anna does. Deleted again since, it is stale.
func TestARestoreIntoAReviewedPlaceWaits(t *testing.T) {
	db, _ := setup(t)
	folder, _, _, _, _, _, _ := movedCorpus(t, db)
	agent, person := asAgent(anna), asPerson(anna)
	gone, err := db.CreatePageOf(person, anna, "Gone", folder.ID, "", pagekind.Tutorial)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(person, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(inMain(), folder.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, map[string]string{ActCreate: Allow}, false); err != nil {
		t.Fatal(err)
	}
	_, err = db.Restore(agent, gone.ID, anna.ID)
	id := proposed(t, err)[0]
	if _, err := db.Object(person, gone.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the page came back before it was accepted: %v", err)
	}
	if p := proposalOf(t, db, folder.ID, anna.ID, id); p.Op != ProposeRestore || p.Value != "Gone" || p.Current != "Guides" || p.Stale {
		t.Errorf("the proposal of the restore: %+v", p)
	}
	if list, _ := db.Proposals(inMain(), folder.ID, bob.ID); slices.ContainsFunc(list, func(p Proposal) bool { return p.ID == id }) {
		t.Errorf("bob learns of what lies in anna's trash: %+v", list)
	}
	if _, total, err := db.inboxProposals(inMain(), bob.ID); err != nil || total != 0 {
		t.Errorf("bob's inbox counts what it does not show: %d %v", total, err)
	}
	if _, err := db.AcceptProposal(asPerson(bob), id, bob.ID, 0, nil); err == nil {
		t.Errorf("bob brings back what is not his")
	}
	if _, total, err := db.inboxProposals(inMain(), anna.ID); err != nil || total != 1 {
		t.Errorf("anna's inbox counts the restore: %d %v", total, err)
	}
	if _, err := db.AcceptProposal(person, id, anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if o, err := db.Object(person, gone.ID, anna.ID); err != nil || o.Parent != folder.ID {
		t.Errorf("accepted, the page is back in its place: %+v %v", o, err)
	}
	// Deleted again after the agent proposed it, the restore is stale.
	if err := db.Delete(person, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	_, err = db.Restore(agent, gone.ID, anna.ID)
	again := proposed(t, err)[0]
	if _, err := db.Restore(person, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(person, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, folder.ID, anna.ID, again); !p.Stale {
		t.Errorf("a restore of what was deleted again since is not stale: %+v", p)
	}
	if _, err := db.AcceptProposal(person, again, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepting it: %v", err)
	}
	// Brought back by a person meanwhile, it is stale too, and still shown, so it can be taken back.
	_, err = db.Restore(agent, gone.ID, anna.ID)
	third := proposed(t, err)[0]
	if _, err := db.Restore(person, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, folder.ID, anna.ID, third); !p.Stale || p.Value != "Gone" {
		t.Errorf("a restore of what is back is not stale: %+v", p)
	}
}

// TestWhatWasDeletedEverywhereComesBackAsAProposal (T-124): an agent that brings back into a reviewed guide what was
// deleted everywhere, or keeps a copy of it there, proposes it; accepting puts it in.
func TestWhatWasDeletedEverywhereComesBackAsAProposal(t *testing.T) {
	db, _ := setup(t)
	_, guide, _, loose, _, _, _ := movedCorpus(t, db)
	agent, person := asAgent(anna), asPerson(anna)
	before := placeState(t, db, guide.ID)
	var gone int64
	if err := db.pool.QueryRow(person, `INSERT INTO removed (page, target, blocks, after, removed_by) VALUES ($1, 'b7', '[{"id":"b7","body":"Old step."}]', '', $2) RETURNING id`,
		guide.ID, anna.ID).Scan(&gone); err != nil {
		t.Fatal(err)
	}
	id := proposed(t, db.RestoreRemoved(agent, gone, anna.ID))[0]
	if now := placeState(t, db, guide.ID); now != before {
		t.Fatalf("the guide changed before it was accepted:\n%s", now)
	}
	if p := proposalOf(t, db, guide.ID, anna.ID, id); p.Op != ProposeRemoved || len(p.Blocks) != 1 || p.Blocks[0].Body != "Old step." || p.Stale {
		t.Errorf("the proposal shows what comes back: %+v", p)
	}
	if _, err := db.AcceptProposal(person, id, anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if got := pageText(t, db, guide.ID, anna.ID); !slices.Contains(got, "b7:Old step.") {
		t.Errorf("accepted, it is back: %v", got)
	}
	// A copy kept in the guide of what went from the free page waits as a proposal of the block that embeds it.
	embed, err := db.AddBlock(person, guide.ID, anna.ID, "", `::embed{ref="`+loose.ID+`#b9"}`)
	if err != nil {
		t.Fatal(err)
	}
	var lost int64
	if err := db.pool.QueryRow(person, `INSERT INTO removed (page, target, blocks, after, removed_by) VALUES ($1, 'b9', '[{"id":"b9","body":"A lost step."}]', '', $2) RETURNING id`,
		loose.ID, anna.ID).Scan(&lost); err != nil {
		t.Fatal(err)
	}
	kept := proposed(t, db.KeepCopy(agent, lost, guide.ID, anna.ID))[0]
	if got := pageText(t, db, guide.ID, anna.ID); !slices.Contains(got, embed.ID+`:::embed{ref="`+loose.ID+`#b9"}`) {
		t.Fatalf("the embedding changed before it was accepted: %v", got)
	}
	p := proposalOf(t, db, guide.ID, anna.ID, kept)
	if p.Op != ProposeBlock || p.Block != embed.ID || !strings.Contains(p.Body, "A lost step.") {
		t.Errorf("the proposal of the copy: %+v", p)
	}
	if _, err := db.AcceptProposal(person, kept, anna.ID, p.Version, nil); err != nil {
		t.Fatal(err)
	}
	if got := pageText(t, db, guide.ID, anna.ID); !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, embed.ID+":") && strings.Contains(s, "A lost step.") }) {
		t.Errorf("accepted, the copy stands: %v", got)
	}
}

// TestAFolderMovedInIsStaleOnceItsListChanged (T-124): what a proposed move takes into a reviewed place includes the
// lists below it: a row the agent adds after it proposed the move makes the proposal stale.
func TestAFolderMovedInIsStaleOnceItsListChanged(t *testing.T) {
	db, _ := setup(t)
	folder, _, free, _, _, _, _ := movedCorpus(t, db)
	agent, person := asAgent(anna), asPerson(anna)
	if err := AddKinds(KindList); err != nil {
		t.Fatal(err)
	}
	list := must(db.CreateObject(person, anna, KindList, "Orders", free.ID))
	_, err := db.Move(agent, free.ID, anna.ID, folder.ID, "")
	id := proposed(t, err)[0]
	if p := proposalOf(t, db, free.ID, anna.ID, id); p.Stale {
		t.Fatalf("the proposal is stale at once: %+v", p)
	}
	if _, err := db.AddListRow(agent, list.ID, anna.ID, nil); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, free.ID, anna.ID, id); !p.Stale {
		t.Errorf("a row added after the proposal does not make it stale: %+v", p)
	}
}

// TestWhatWasDeletedEverywhereKeepsItsAge (T-124, T-67): what a proposal brings back that was deleted everywhere is as
// old as its removal: dora, who came after the removal but before the proposal, reads none of it and accepts nothing;
// brought back by a person meanwhile, the proposal is stale.
func TestWhatWasDeletedEverywhereKeepsItsAge(t *testing.T) {
	db, ctx := setup(t)
	agent, person := asAgent(anna), asPerson(anna)
	space := must(db.CreateCollection(ctx, anna, "Steps", ""))
	guide := must(db.CreatePageOf(person, anna, "Restore", space.ID, "", pagekind.HowTo))
	if err := db.SetReviewed(person, space.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	removed := func(id string) int64 {
		t.Helper()
		var n int64
		if err := db.pool.QueryRow(person, `INSERT INTO removed (page, target, blocks, after, removed_by) VALUES ($1, $2, jsonb_build_array(jsonb_build_object('id', $2::text, 'body', 'Old step.')), '', $3) RETURNING id`,
			guide.ID, id, anna.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	gone := removed("b7")
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, dora.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	id := proposed(t, db.RestoreRemoved(agent, gone, anna.ID))[0]
	if p := proposalOf(t, db, guide.ID, dora.ID, id); !p.Older || len(p.Blocks) != 0 {
		t.Errorf("dora reads what was removed before she came: %+v", p)
	}
	if _, err := db.AcceptProposal(asPerson(dora), id, dora.ID, 0, nil); !errors.Is(err, ErrProposalOlder) {
		t.Errorf("dora accepts it: %v", err)
	}
	if p := proposalOf(t, db, guide.ID, anna.ID, id); p.Older || len(p.Blocks) != 1 {
		t.Errorf("anna reads it: %+v", p)
	}
	// Brought back by anna herself, the proposal is stale.
	if err := db.RestoreRemoved(person, gone, anna.ID); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, guide.ID, anna.ID, id); !p.Stale {
		t.Errorf("a proposal of what is back is not stale: %+v", p)
	}
}
