// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// reviewedGuide is a shared collection with a reviewed folder and, in it, a how-to of Anna with two blocks.
func reviewedGuide(t *testing.T, db *DB) (team, folder, guide Object, first, second Block) {
	t.Helper()
	person := asPerson(anna)
	team, err := db.createShared(inMain(), anna, "Team")
	if err != nil {
		t.Fatal(err)
	}
	if folder, err = db.CreateFolder(person, anna, "Guides", team.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(person, folder.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if guide, err = db.CreatePageOf(person, anna, "Restore", folder.ID, "", pagekind.HowTo); err != nil {
		t.Fatal(err)
	}
	first, _ = db.AddBlock(person, guide.ID, anna.ID, "", "This guide brings files back.")
	second, _ = db.AddBlock(person, guide.ID, anna.ID, first.ID, "1. Open the backup.")
	return team, folder, guide, first, second
}

// pageText returns the text of a page as a reader sees it.
func pageText(t *testing.T, db *DB, pageID, viewer string) []string {
	t.Helper()
	blocks, err := db.Blocks(inMain(), pageID, viewer)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range blocks {
		out = append(out, b.ID+":"+b.Body)
	}
	return out
}

func proposed(t *testing.T, err error) []int64 {
	t.Helper()
	var p *Proposed
	if !errors.As(err, &p) || len(p.IDs) == 0 {
		t.Fatalf("the change waits as a proposal: %v", err)
	}
	return p.IDs
}

func proposalOf(t *testing.T, db *DB, objectID, viewer string, id int64) Proposal {
	t.Helper()
	list, err := db.Proposals(inMain(), objectID, viewer)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("proposal %d is listed for %s: %+v", id, viewer, list)
	return Proposal{}
}

// TestReviewedModeIsSetByWhoManages: the switch is a setting of a collection or folder, inherited below, set only by
// who manages it in the browser; never by an agent, a key or an app password, nor on a page.
func TestReviewedModeIsSetByWhoManages(t *testing.T) {
	db := open(t)
	_, folder, guide, _, _ := reviewedGuide(t, db)
	if s, err := db.ReviewStateOf(asPerson(anna), guide.ID, anna.ID); err != nil || s.Here || !s.Held || s.From != folder.ID || s.MaySet {
		t.Errorf("a page below holds the mode from its folder: %+v %v", s, err)
	}
	if s, err := db.ReviewStateOf(asPerson(anna), folder.ID, anna.ID); err != nil || !s.Here || !s.Held || !s.MaySet {
		t.Errorf("the folder is reviewed and its owner may switch it: %+v %v", s, err)
	}
	if s, _ := db.ReviewStateOf(asAgent(anna), folder.ID, anna.ID); s.MaySet {
		t.Error("an agent is never offered the switch")
	}
	if err := db.SetReviewed(asAgent(anna), folder.ID, Actor{ID: anna.ID}, false); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent never switches it: %v", err)
	}
	for _, kind := range []string{account.AuthAppPassword, "key"} {
		u := anna
		u.AuthKind = kind
		if err := db.SetReviewed(account.With(inMain(), u), folder.ID, Actor{ID: anna.ID}, false); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s never switches it: %v", kind, err)
		}
	}
	// Bob may edit in the team, but not manage it.
	if err := db.SetReviewed(asPerson(bob), folder.ID, Actor{ID: bob.ID}, false); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("who only edits does not switch it: %v", err)
	}
	if err := db.SetReviewed(asPerson(anna), guide.ID, Actor{ID: anna.ID}, true); !errors.Is(err, ErrPlace) {
		t.Errorf("a page is no place to switch: %v", err)
	}
	// Nothing changes the column behind the application's back either, not through an agent's connection.
	if _, err := db.pool.Exec(asAgent(anna), "UPDATE objects SET reviewed = false WHERE id = $1", folder.ID); !errors.Is(Refusal(err), ErrReviewed) {
		t.Errorf("the guard of the database keeps the mode from agents: %v", err)
	}
	if s, _ := db.ReviewStateOf(asPerson(anna), folder.ID, anna.ID); !s.Here {
		t.Error("the folder stays reviewed")
	}
}

// TestAgentChangesOfBlocksWait: every door of blocks leaves the page as it is and keeps a proposal; readers and the
// versions see nothing of it, whoever may change the page sees it, and accepting it is a person's change.
func TestAgentChangesOfBlocksWait(t *testing.T) {
	db := open(t)
	ctx := inMain()
	agent := asAgent(anna)
	team, _, guide, first, second := reviewedGuide(t, db)
	before := pageText(t, db, guide.ID, bob.ID)
	versions, _ := db.Versions(ctx, guide.ID, anna.ID, 50)

	_, err := db.EditBlock(agent, guide.ID, second.ID, anna.ID, "1. Open the backup of last night.")
	edit := proposed(t, err)[0]
	added, err := db.AddBlock(agent, guide.ID, anna.ID, second.ID, "2. Copy the files back.")
	add := proposed(t, err)[0]
	del := proposed(t, db.DeleteBlock(agent, guide.ID, first.ID, anna.ID))[0]
	// Bob's agent writes the whole page: its proposals are its own, Anna's agent's stay.
	written, err := db.WriteBlocks(asAgent(bob), guide.ID, bob.ID, versions[0].Number, "", []Block{{ID: first.ID, Body: first.Body}, {Body: "## If it does not work"}, {ID: second.ID, Body: second.Body}}, false)
	if err != nil || !written.Waits || len(written.Proposed) != 1 || written.Version != versions[0].Number {
		t.Fatalf("a write waits as proposals: %+v %v", written, err)
	}
	dry, err := db.WriteBlocks(agent, guide.ID, anna.ID, versions[0].Number, "", []Block{{ID: first.ID, Body: "Changed."}}, true)
	if err != nil || !dry.Waits || !dry.DryRun || len(dry.Proposed) != 0 {
		t.Errorf("a dry run says that it would wait, and keeps nothing: %+v %v", dry, err)
	}

	if after := pageText(t, db, guide.ID, bob.ID); !slices.Equal(after, before) {
		t.Errorf("readers see the page as it was: %v, was %v", after, before)
	}
	if now, _ := db.Versions(ctx, guide.ID, anna.ID, 50); len(now) != len(versions) {
		t.Errorf("no version of the proposals: %d, was %d", len(now), len(versions))
	}
	if changes, _ := db.AIChanges(ctx, guide.ID, anna.ID); len(changes) != 0 {
		t.Errorf("a proposal is no change of the page: %+v", changes)
	}
	// Who may change the page sees the proposals, who only reads does not: the tenant reads, Bob edits.
	if err := db.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(asPerson(anna), team.ID, Actor{ID: anna.ID}, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(asPerson(anna), team.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if list, err := db.Proposals(ctx, guide.ID, carl.ID); err != nil || len(list) != 0 {
		t.Errorf("a reader sees no proposal: %+v %v", list, err)
	}
	p := proposalOf(t, db, guide.ID, bob.ID, edit)
	if p.Now != second.Body || p.Body != "1. Open the backup of last night." || p.By != "Anna Berg" || p.Stale {
		t.Errorf("the proposal shows the text now and the text proposed: %+v", p)
	}
	if p := proposalOf(t, db, guide.ID, bob.ID, add); !p.New || p.Block != added.ID || p.After == nil || *p.After != second.ID {
		t.Errorf("a new block has its ID and where it goes: %+v", p)
	}
	if p := proposalOf(t, db, guide.ID, bob.ID, del); !p.Deleted {
		t.Errorf("a deletion is proposed: %+v", p)
	}

	// Nobody but a person in the browser accepts or drops one, and only what they saw.
	if _, err := db.AcceptProposal(agent, edit, anna.ID, p.Version, nil); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent never accepts, not its own: %v", err)
	}
	if _, err := db.DropProposal(agent, edit, anna.ID); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent never drops: %v", err)
	}
	if _, err := db.AcceptProposal(asPerson(carl), edit, carl.ID, p.Version, nil); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a reader accepts nothing: %v", err)
	}
	if _, err := db.AcceptProposal(asPerson(bob), edit, bob.ID, p.Version-1, nil); !errors.Is(err, ErrStale) {
		t.Errorf("a version not seen is not accepted: %v", err)
	}
	if _, err := db.AcceptProposal(asPerson(bob), edit, bob.ID, p.Version, nil); err != nil {
		t.Fatal(err)
	}
	now, _ := db.Versions(ctx, guide.ID, bob.ID, 1)
	if got := pageText(t, db, guide.ID, carl.ID); !slices.Contains(got, second.ID+":1. Open the backup of last night.") ||
		now[0].Agent || now[0].Author != "Bob" || now[0].Origin != "proposal of Anna Berg by an agent, accepted" {
		t.Errorf("accepting writes it as the person's change: %v %+v", got, now[0])
	}
	if c, _ := db.LastCheck(ctx, guide.ID, bob.ID); c == nil || c.By != "Bob" {
		t.Errorf("accepting checks the block: %+v", c)
	}
	if _, err := db.AcceptProposal(asPerson(bob), edit, bob.ID, now[0].Number, nil); !errors.Is(err, ErrStale) {
		t.Errorf("a proposal is accepted once: %v", err)
	}
	// The new block goes where it was proposed, the deletion is dropped and leaves the block.
	if _, err := db.AcceptProposal(asPerson(anna), add, anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if got := pageText(t, db, guide.ID, carl.ID); len(got) != 3 || got[2] != added.ID+":2. Copy the files back." {
		t.Errorf("the new block stands after the block it was proposed after: %v", got)
	}
	if _, err := db.DropProposal(asPerson(anna), del, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := pageText(t, db, guide.ID, carl.ID); len(got) != 3 || got[0] != first.ID+":"+first.Body {
		t.Errorf("a dropped deletion leaves the block: %v", got)
	}
}

// TestAProposalOfAChangedBlock: when a person changes the block after the proposal, the proposal stays, shows that the
// block changed and is accepted only against the text now.
func TestAProposalOfAChangedBlock(t *testing.T) {
	db := open(t)
	_, _, guide, _, second := reviewedGuide(t, db)
	_, err := db.EditBlock(asAgent(anna), guide.ID, second.ID, anna.ID, "1. Open the backup of last night.")
	id := proposed(t, err)[0]
	seen := proposalOf(t, db, guide.ID, anna.ID, id)
	if _, err := db.EditBlock(asPerson(bob), guide.ID, second.ID, bob.ID, "1. Open the backup as root."); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptProposal(asPerson(anna), id, anna.ID, seen.Version, nil); !errors.Is(err, ErrStale) {
		t.Errorf("what was seen before the change is not accepted: %v", err)
	}
	again := proposalOf(t, db, guide.ID, anna.ID, id)
	if !again.Stale || again.Now != "1. Open the backup as root." {
		t.Errorf("the proposal shows the block changed and its text now: %+v", again)
	}
	if _, err := db.AcceptProposal(asPerson(anna), id, anna.ID, again.Version, nil); err != nil {
		t.Errorf("seen against the text now, it is accepted: %v", err)
	}
	// A newer proposal of the same person's agents takes the place of the older under a new ID; another person's
	// agent keeps its own.
	_, err = db.EditBlock(asAgent(anna), guide.ID, second.ID, anna.ID, "1. One.")
	older := proposed(t, err)[0]
	_, err = db.EditBlock(asAgent(anna), guide.ID, second.ID, anna.ID, "1. Two.")
	newer := proposed(t, err)[0]
	_, err = db.EditBlock(asAgent(bob), guide.ID, second.ID, bob.ID, "1. Bob's.")
	bobs := proposed(t, err)[0]
	list, _ := db.Proposals(inMain(), guide.ID, anna.ID)
	var ids []int64
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	if slices.Contains(ids, older) || !slices.Contains(ids, newer) || !slices.Contains(ids, bobs) {
		t.Errorf("one proposal per block and person: %v (older %d, newer %d, bob %d)", ids, older, newer, bobs)
	}
	if _, err := db.AcceptProposal(asPerson(anna), older, anna.ID, again.Version+1, nil); !errors.Is(err, ErrStale) {
		t.Errorf("the replaced proposal is gone: %v", err)
	}
}

// TestTheAgentSideNeverWaits: references, agent notes and structure pages change at once in a reviewed folder (ADR-33).
func TestTheAgentSideNeverWaits(t *testing.T) {
	db := open(t)
	_, folder, _, _, _ := reviewedGuide(t, db)
	for _, kind := range []string{pagekind.Reference, pagekind.AgentNotes, pagekind.Overview, pagekind.Record} {
		page, _, err := db.CreatePageWithBlocks(asAgent(anna), anna, "Agent "+kind, folder.ID, kind, []Block{{Body: "Text."}})
		if err != nil {
			t.Fatalf("%s: an agent makes it: %v", kind, err)
		}
		blocks, _ := db.Blocks(inMain(), page.ID, bob.ID)
		if _, err := db.EditBlock(asAgent(anna), page.ID, blocks[0].ID, anna.ID, "Changed."); err != nil {
			t.Errorf("%s: an agent changes it at once: %v", kind, err)
		}
		if _, err := db.Rename(asAgent(anna), page.ID, anna.ID, "Renamed "+kind); err != nil {
			t.Errorf("%s: renamed at once: %v", kind, err)
		}
		// Making it human documentation waits.
		if _, err := db.SetPageKind(asAgent(anna), page.ID, anna.ID, pagekind.HowTo); !IsProposed(err) {
			t.Errorf("%s: turning it into human documentation waits: %v", kind, err)
		}
		if o, _ := db.Object(inMain(), page.ID, bob.ID); o.PageKind != kind {
			t.Errorf("%s: the kind stays until a person accepts it: %q", kind, o.PageKind)
		}
	}
}

// TestAgentChangesOfThePageWait: title, tags, kind, description, fields, a move and the trash of human documentation
// wait as proposals; accepted, they are the person's change.
func TestAgentChangesOfThePageWait(t *testing.T) {
	db := open(t)
	agent := asAgent(anna)
	team, folder, guide, _, _ := reviewedGuide(t, db)
	free, _ := db.CreateFolder(asPerson(anna), anna, "Scratch", team.ID)
	plus := 2
	steps := map[string]error{}
	_, steps["title"] = db.Rename(agent, guide.ID, anna.ID, "Restore files")
	_, steps["tags"] = db.SetTags(agent, guide.ID, anna.ID, []string{"backup"})
	_, steps["kind"] = db.SetPageKind(agent, guide.ID, anna.ID, pagekind.Reference)
	_, steps["description"] = db.SetDescription(agent, guide.ID, anna.ID, "How to restore.")
	_, steps["fields"] = db.SetPageFields(agent, guide.ID, anna.ID, Fields{Category: "ops", Plus: &plus})
	_, steps["move out"] = db.Move(agent, guide.ID, anna.ID, free.ID, "")
	steps["trash"] = db.Delete(agent, guide.ID, anna.ID)
	for what, err := range steps {
		if !IsProposed(err) {
			t.Errorf("%s waits: %v", what, err)
		}
	}
	o, _ := db.Object(inMain(), guide.ID, bob.ID)
	if o.Title != "Restore" || len(o.Tags) != 0 || o.PageKind != pagekind.HowTo || o.Description != "" || o.Parent != folder.ID {
		t.Errorf("readers see the page as it was: %+v", o)
	}
	if f, _ := db.PageFields(inMain(), guide.ID, bob.ID); !f.Empty() {
		t.Errorf("no fields yet: %+v", f)
	}
	list, _ := db.Proposals(inMain(), guide.ID, bob.ID)
	byOp := map[string]Proposal{}
	for _, p := range list {
		byOp[p.Op] = p
	}
	if len(byOp) != 7 || byOp[ProposeTitle].Value != "Restore files" || byOp[ProposeTitle].Current != "Restore" ||
		byOp[ProposeMove].Value != "Scratch" || byOp[ProposeMove].Current != "Guides" {
		t.Fatalf("each waits with what it proposes and what it is now: %+v", byOp)
	}
	if _, err := db.AcceptProposal(asPerson(bob), byOp[ProposeTitle].ID, bob.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if o, _ := db.Object(inMain(), guide.ID, bob.ID); o.Title != "Restore files" {
		t.Errorf("the accepted title holds: %q", o.Title)
	}
	if _, err := db.AcceptProposal(asPerson(bob), byOp[ProposeTrash].ID, bob.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Object(inMain(), guide.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the accepted trash holds: %v", err)
	}
}

// TestANewPageWaitsAsAProposalOfItsPlace: a new page of human documentation by an agent is no object until accepted:
// nothing of it shows in the tree; accepted, it is the person's page with its text checked.
func TestANewPageWaitsAsAProposalOfItsPlace(t *testing.T) {
	db := open(t)
	agent := asAgent(anna)
	_, folder, _, _, _ := reviewedGuide(t, db)
	before, _ := db.Children(inMain(), folder.ID, bob.ID)
	_, written, err := db.CreatePageWithBlocks(agent, anna, "Secret title", folder.ID, pagekind.Tutorial, []Block{{Body: "Step one."}})
	id := proposed(t, err)[0]
	if !written.Waits {
		t.Errorf("the answer says it waits: %+v", written)
	}
	_, err = db.CreatePage(agent, anna, "Empty", folder.ID)
	proposed(t, err)
	_, err = db.CreatePageOf(agent, anna, "From a template", folder.ID, BuiltIn+"howto", "")
	proposed(t, err)
	if after, _ := db.Children(inMain(), folder.ID, bob.ID); len(after) != len(before) {
		t.Errorf("no object is made: %d, was %d", len(after), len(before))
	}
	p := proposalOf(t, db, folder.ID, bob.ID, id)
	if p.Op != ProposePage || p.Page == nil || p.Page.Title != "Secret title" || len(p.Page.Blocks) != 1 {
		t.Fatalf("the proposal holds the page: %+v", p)
	}
	made, err := db.AcceptProposal(asPerson(bob), id, bob.ID, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	o, err := db.Object(inMain(), made, carl.ID)
	if err != nil {
		o, err = db.Object(inMain(), made, bob.ID)
	}
	if err != nil || o.Owner != bob.ID || o.PageKind != pagekind.Tutorial || o.Parent != folder.ID {
		t.Errorf("the page is the accepting person's: %+v %v", o, err)
	}
	if c, _ := db.LastCheck(inMain(), made, bob.ID); c == nil || c.By != "Bob" {
		t.Errorf("its text is checked by who accepted it: %+v", c)
	}
}

// TestFilesInAReviewedPlace: an agent brings no file in, replaces none and writes no notes (decision of the master).
func TestFilesInAReviewedPlace(t *testing.T) {
	db := open(t)
	inbox, file := notesFile(t, db)
	if err := db.SetReviewed(asPerson(anna), inbox.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	agent := asAgent(anna)
	if _, err := db.StartUpload(agent, anna.ID, UploadTarget{Parent: inbox.ID}, "new.pdf", 10); !errors.Is(err, ErrReviewed) {
		t.Errorf("no new file: %v", err)
	}
	if _, err := db.StartUpload(agent, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 10); !errors.Is(err, ErrReviewed) {
		t.Errorf("no new version: %v", err)
	}
	if _, err := db.SetFileNotes(agent, file.ID, anna.ID, NotesChange{Notes: ptr("Sign it."), Agent: true}); !errors.Is(err, ErrReviewed) {
		t.Errorf("no notes: %v", err)
	}
	if _, err := db.Rename(agent, file.ID, anna.ID, "other.pdf"); !errors.Is(err, ErrReviewed) {
		t.Errorf("no new name: %v", err)
	}
	if err := db.Delete(agent, file.ID, anna.ID); !errors.Is(err, ErrReviewed) {
		t.Errorf("no trash: %v", err)
	}
	// A person does all of it.
	if _, err := db.SetFileNotes(asPerson(anna), file.ID, anna.ID, NotesChange{Notes: ptr("Sign it.")}); err != nil {
		t.Errorf("a person writes notes: %v", err)
	}
	// An upload an agent began before the folder was switched is refused when it ends, also through its one-time link:
	// by the application alone, and the database guards it too (TestTheGuardOfTheDatabase).
	db2 := open(t)
	withoutDatabaseGuard(t, db2)
	box, _ := notesFile(t, db2)
	started, err := db2.StartUpload(agent, anna.ID, UploadTarget{Parent: box.ID}, "late.pdf", 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := db2.SetReviewed(asPerson(anna), box.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := db2.Received(inMain(), started.ID, anna.ID, 0, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := db2.FinishUpload(agent, started.ID, anna.ID, sha(3), 10, "application/pdf", func() error { return nil }); !errors.Is(err, ErrReviewed) {
		t.Errorf("the upload of an agent ends refused: %v", err)
	}
	// Through the one-time link the request carries no sign-in of an agent: the upload knows it is one.
	linked, err := db2.StartUpload(agent, anna.ID, UploadTarget{Parent: box.ID}, "linked.pdf", 10)
	if err == nil {
		t.Fatal("an agent starts no upload in a reviewed place")
	}
	if err := db2.SetReviewed(asPerson(anna), box.ID, Actor{ID: anna.ID}, false); err != nil {
		t.Fatal(err)
	}
	if linked, err = db2.StartUpload(agent, anna.ID, UploadTarget{Parent: box.ID}, "linked.pdf", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := db2.LinkUpload(agent, linked.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db2.SetReviewed(asPerson(anna), box.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := db2.Received(inMain(), linked.ID, anna.ID, 0, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := db2.FinishUpload(inMain(), linked.ID, anna.ID, sha(4), 10, "application/pdf", func() error { return nil }); !errors.Is(err, ErrReviewed) {
		t.Errorf("the upload through the link of an agent ends refused: %v", err)
	}
}

// TestTheGuardOfTheDatabase: whatever an agent's connection changes of human documentation in a reviewed place is
// refused at commit, a door the application forgot included; a dry run that is undone passes.
func TestTheGuardOfTheDatabase(t *testing.T) {
	db := open(t)
	_, _, guide, first, _ := reviewedGuide(t, db)
	agent := asAgent(anna)
	for what, sql := range map[string]string{
		"text":     "UPDATE blocks SET body = 'Injected.' WHERE page = $1",
		"order":    "UPDATE blocks SET position = position + 10 WHERE page = $1",
		"new":      "INSERT INTO blocks (page, id, position, body) VALUES ($1, 'b99', 99, 'Injected.')",
		"gone":     "DELETE FROM blocks WHERE page = $1",
		"title":    "UPDATE objects SET title = 'Injected' WHERE id = $1",
		"kind":     "UPDATE objects SET page_kind = 'reference' WHERE id = $1",
		"moved":    "UPDATE objects SET parent = (SELECT parent FROM objects WHERE id = (SELECT parent FROM objects WHERE id = $1)) WHERE id = $1",
		"fields":   `UPDATE objects SET fields = '{"category":"x"}' WHERE id = $1`,
		"attached": "INSERT INTO attachments (page, id, blob, size, name, content_type, author) SELECT $1, 'a99', sha256, 1, 'x', 'text/plain', 'u-anna' FROM blobs LIMIT 1",
	} {
		_, err := db.pool.Exec(agent, sql, guide.ID)
		if what == "attached" && err == nil {
			// No blob in the test database: nothing was inserted, nothing to refuse.
			var n int
			_ = db.pool.QueryRow(inMain(), "SELECT count(*) FROM attachments WHERE page = $1", guide.ID).Scan(&n)
			if n == 0 {
				continue
			}
		}
		if !errors.Is(Refusal(err), ErrReviewed) {
			t.Errorf("%s: refused at commit: %v", what, err)
		}
	}
	if got := pageText(t, db, guide.ID, bob.ID); len(got) != 2 || got[0] != first.ID+":"+first.Body {
		t.Errorf("nothing of it is kept: %v", got)
	}
	// A person's connection is not held.
	if _, err := db.pool.Exec(asPerson(anna), "UPDATE blocks SET checked_at = now() WHERE page = $1", guide.ID); err != nil {
		t.Errorf("a person's change passes: %v", err)
	}
}

// TestSwitchingWaitsForAChangeAndAChangeForTheSwitch: the decision of an agent's change and the switch of the mode take
// one lock, so a change decided on the free folder never lands after the switch, and one after it waits.
func TestSwitchingWaitsForAChangeAndAChangeForTheSwitch(t *testing.T) {
	db := open(t)
	person := asPerson(anna)
	team, _ := db.createShared(inMain(), anna, "Team")
	folder, _ := db.CreateFolder(person, anna, "Guides", team.ID)
	guide, _ := db.CreatePageOf(person, anna, "Restore", folder.ID, "", pagekind.HowTo)
	b, _ := db.AddBlock(person, guide.ID, anna.ID, "", "Text.")

	// The switch is held: an agent's change waits for it, and then waits as a proposal.
	held := begin(t, db)
	if _, err := held.Exec(inMain(), "SELECT pg_advisory_xact_lock($1)", lockReviewed); err != nil {
		t.Fatal(err)
	}
	if _, err := held.Exec(inMain(), "UPDATE objects SET reviewed = true WHERE id = $1", folder.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := db.EditBlock(asAgent(anna), guide.ID, b.ID, anna.ID, "Changed by an agent.")
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the change does not pass a switch being made: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := held.Commit(inMain()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !IsProposed(err) {
		t.Errorf("after the switch the change waits: %v", err)
	}
	if got := pageText(t, db, guide.ID, bob.ID); got[0] != b.ID+":Text." {
		t.Errorf("the page is unchanged: %v", got)
	}

	// A change of an agent decided on a free folder holds the lock: the switch waits for it.
	if err := db.SetReviewed(person, folder.ID, Actor{ID: anna.ID}, false); err != nil {
		t.Fatal(err)
	}
	change := begin(t, db)
	if _, err := change.Exec(inMain(), "SELECT pg_advisory_xact_lock_shared($1)", lockReviewed); err != nil {
		t.Fatal(err)
	}
	switched := make(chan error, 1)
	go func() { switched <- db.SetReviewed(person, folder.ID, Actor{ID: anna.ID}, true) }()
	select {
	case err := <-switched:
		t.Fatalf("the switch waits for a change being made: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := change.Commit(inMain()); err != nil {
		t.Fatal(err)
	}
	if err := <-switched; err != nil {
		t.Fatal(err)
	}
}

// TestTheFilesOfAReviewedSpace: the root of the view Files a space names as its files holds the mode of the space, so
// an agent changes no file there, and it cannot take the link away to get free (migration 087). By the application
// alone and with the guard of the database.
func TestTheFilesOfAReviewedSpace(t *testing.T) {
	for _, alone := range []bool{false, true} {
		t.Run(map[bool]string{false: "both", true: "the application alone"}[alone], func(t *testing.T) {
			db := open(t)
			if alone {
				withoutDatabaseGuard(t, db)
			}
			person, agent := asPerson(anna), asAgent(anna)
			team, err := db.createShared(inMain(), anna, "Team")
			if err != nil {
				t.Fatal(err)
			}
			inbox, file := notesFile(t, db)
			if err := db.LinkSpaceFiles(person, team.ID, anna.ID, inbox.ID); err != nil {
				t.Fatal(err)
			}
			if err := db.SetReviewed(person, team.ID, Actor{ID: anna.ID}, true); err != nil {
				t.Fatal(err)
			}
			if s, err := db.ReviewStateOf(person, inbox.ID, anna.ID); err != nil || !s.Held || s.Here || s.From != team.ID {
				t.Errorf("the files hold the mode of the space: %+v %v", s, err)
			}
			if _, err := db.StartUpload(agent, anna.ID, UploadTarget{Parent: inbox.ID}, "new.pdf", 10); !errors.Is(err, ErrReviewed) {
				t.Errorf("no new file in the files of the space: %v", err)
			}
			if _, err := db.SetFileNotes(agent, file.ID, anna.ID, NotesChange{Notes: ptr("Sign it."), Agent: true}); !errors.Is(err, ErrReviewed) {
				t.Errorf("no notes: %v", err)
			}
			if _, err := db.Rename(agent, file.ID, anna.ID, "other.pdf"); !errors.Is(err, ErrReviewed) {
				t.Errorf("no new name: %v", err)
			}
			for _, root := range []string{"", file.ID} {
				if err := db.LinkSpaceFiles(agent, team.ID, anna.ID, root); !errors.Is(err, ErrReviewed) && !(root != "" && errors.Is(err, ErrNotFound)) {
					t.Errorf("an agent changes the files of the space (%q): %v", root, err)
				}
			}
			if r, err := db.SpaceFiles(person, team.ID, anna.ID); err != nil || r.ID != inbox.ID {
				t.Errorf("the link stays: %+v %v", r, err)
			}
			if !alone {
				for what, sql := range map[string]string{
					"link": "DELETE FROM space_files WHERE space = $1",
					"file": "UPDATE objects SET title = 'Injected' WHERE kind = 'file' AND parent = (SELECT root FROM space_files WHERE space = $1)",
				} {
					if _, err := db.pool.Exec(agent, sql, team.ID); !errors.Is(Refusal(err), ErrReviewed) {
						t.Errorf("%s: the database refuses it: %v", what, err)
					}
				}
			}
			// A person takes the link away; then the files are free again.
			if err := db.LinkSpaceFiles(person, team.ID, anna.ID, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := db.SetFileNotes(agent, file.ID, anna.ID, NotesChange{Notes: ptr("Sign it."), Agent: true}); err != nil {
				t.Errorf("free files again: %v", err)
			}
		})
	}
}
