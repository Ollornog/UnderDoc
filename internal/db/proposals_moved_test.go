// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"slices"
	"testing"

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
