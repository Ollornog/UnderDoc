// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// proposeUploadOf runs an upload in ctx from start to end, as the person of ctx.
func proposeUploadOf(t *testing.T, db *DB, ctx context.Context, target UploadTarget, name, hash string) (Finished, error) {
	t.Helper()
	user, _ := account.From(ctx)
	u, err := db.StartUpload(ctx, user.ID, target, name, 10)
	if err != nil {
		t.Fatalf("start %s: %v", name, err)
	}
	if err := db.Received(inMain(), u.ID, user.ID, 0, 10); err != nil {
		t.Fatal(err)
	}
	return db.FinishUpload(ctx, u.ID, user.ID, hash, 10, "application/pdf", func() error { return nil })
}

// reviewedInbox is a reviewed folder of the view Files of anna with a file in it, which bob may change and carl only
// read.
func reviewedInbox(t *testing.T, db *DB) (inbox, file Object) {
	t.Helper()
	inbox, file = notesFile(t, db)
	for who, role := range map[string]string{bob.ID: RoleEdit, carl.ID: RoleRead} {
		if err := db.SetGrant(inMain(), inbox.ID, Actor{ID: anna.ID}, ToPerson, who, role); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetReviewed(asPerson(anna), inbox.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	return inbox, file
}

// TestAProposedFileIsMadeByWhoAcceptsIt (T-124): what an agent uploads into a reviewed folder is no file yet: it waits,
// with its bytes, for a person who may create there. A reader sees nothing of it and accepts nothing; who accepts makes
// the file as theirs.
func TestAProposedFileIsMadeByWhoAcceptsIt(t *testing.T) {
	db, _ := setup(t)
	inbox, _ := reviewedInbox(t, db)
	_, err := proposeUploadOf(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "plan.pdf", sha(7))
	id := proposed(t, err)[0]
	if kids, _ := db.Children(asPerson(anna), inbox.ID, anna.ID); len(kids) != 1 {
		t.Errorf("no file is made: %v", titles(kids))
	}
	p := proposalOf(t, db, inbox.ID, bob.ID, id)
	if p.Op != ProposeFile || p.File == nil || p.File.Name != "plan.pdf" || p.File.Size != 10 || p.Stale {
		t.Errorf("the proposal names the file: %+v %+v", p, p.File)
	}
	// Who only reads sees none, reads none of its bytes and accepts nothing.
	if list, _ := db.Proposals(asPerson(carl), inbox.ID, carl.ID); len(list) != 0 {
		t.Errorf("a reader sees the proposal: %+v", list)
	}
	if _, err := db.ProposalContent(asPerson(carl), id, carl.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a reader reads the bytes: %v", err)
	}
	if _, err := db.ProposalContent(asAgent(bob), id, bob.ID); err == nil {
		t.Errorf("an agent reads the bytes: %v", err)
	}
	if _, err := db.AcceptProposal(asPerson(carl), id, carl.ID, 0, nil); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a reader accepts: %v", err)
	}
	if c, err := db.ProposalContent(asPerson(bob), id, bob.ID); err != nil || c.Blob != sha(7) || c.Name != "plan.pdf" {
		t.Errorf("who decides reads the bytes: %+v %v", c, err)
	}
	// The cleaning of the store keeps the bytes while the proposal waits.
	if _, err := db.CollectBlobs(inMain(), func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if !blobKnown(t, db, sha(7)) {
		t.Fatal("the bytes of a waiting proposal were taken from the store")
	}
	done, err := db.Accept(asPerson(bob), id, bob.ID, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := db.File(inMain(), done.Object, bob.ID)
	if err != nil || f.Title != "plan.pdf" || f.Owner != bob.ID || f.Blob != sha(7) || f.ChangedBy != "Bob" || f.Parent != inbox.ID {
		t.Errorf("the file is bob's: %+v %v", f, err)
	}
	if done.File == nil || done.File.File.ID != f.ID || done.Blob != sha(7) {
		t.Errorf("accepting answers the file for its text: %+v", done)
	}
	if _, err := db.AcceptProposal(asPerson(bob), id, bob.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepted twice: %v", err)
	}
}

// TestAProposedFileWhoseNameIsTaken (T-124): a file of the same name made meanwhile makes the proposal of a new file
// stale; a name taken already when the agent uploads makes it a proposal of a new version of that file.
func TestAProposedFileWhoseNameIsTaken(t *testing.T) {
	db, _ := setup(t)
	inbox, file := reviewedInbox(t, db)
	_, err := proposeUploadOf(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "Offer.PDF", sha(8))
	id := proposed(t, err)[0]
	if p := proposalOf(t, db, file.ID, anna.ID, id); p.Op != ProposeVersion {
		t.Errorf("the same name proposes a new version of the file: %+v", p)
	}
	_, err = proposeUploadOf(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "later.pdf", sha(9))
	late := proposed(t, err)[0]
	upload(t, db, anna.ID, UploadTarget{Parent: inbox.ID}, "later.pdf", 10, sha(10))
	if p := proposalOf(t, db, inbox.ID, anna.ID, late); !p.Stale {
		t.Errorf("a name taken since: %+v", p)
	}
	if _, err := db.AcceptProposal(asPerson(anna), late, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepted over a file of the same name: %v", err)
	}
	if list, _ := db.Proposals(asPerson(anna), inbox.ID, anna.ID); len(list) != 1 {
		t.Errorf("the stale proposal stays: %+v", list)
	}
}

// TestAProposedVersion (T-124): a new version waits as a proposal of the file; after a newer version by someone it is
// stale and refused, and a newer proposal of the same person's agents takes its place.
func TestAProposedVersion(t *testing.T) {
	db, _ := setup(t)
	_, file := reviewedInbox(t, db)
	agent := asAgent(anna)
	_, err := proposeUploadOf(t, db, agent, UploadTarget{File: file.ID}, "offer.pdf", sha(11))
	first := proposed(t, err)[0]
	_, err = proposeUploadOf(t, db, agent, UploadTarget{File: file.ID}, "offer.pdf", sha(12))
	second := proposed(t, err)[0]
	list, _ := db.Proposals(asPerson(bob), file.ID, bob.ID)
	if len(list) != 1 || list[0].ID != second || list[0].Op != ProposeVersion || list[0].Stale {
		t.Fatalf("one version waits, the newest: %+v", list)
	}
	if _, err := db.AcceptProposal(asPerson(bob), first, bob.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("the older one is gone: %v", err)
	}
	if _, err := db.Accept(asPerson(bob), second, bob.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	if f, _ := db.File(inMain(), file.ID, bob.ID); f.Versions != 2 || f.Blob != sha(12) || f.ChangedBy != "Bob" {
		t.Errorf("the version is bob's: %+v", f)
	}
	// A newer version meanwhile: stale.
	_, err = proposeUploadOf(t, db, agent, UploadTarget{File: file.ID}, "offer.pdf", sha(13))
	third := proposed(t, err)[0]
	upload(t, db, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 10, sha(14))
	if p := proposalOf(t, db, file.ID, anna.ID, third); !p.Stale {
		t.Errorf("a newer version came: %+v", p)
	}
	if _, err := db.AcceptProposal(asPerson(anna), third, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepted over a newer version: %v", err)
	}
	if f, _ := db.File(inMain(), file.ID, anna.ID); f.Versions != 3 || f.Blob != sha(14) {
		t.Errorf("nothing changed: %+v", f)
	}
}

// TestAProposedAttachment (T-124): an attachment of human documentation in a reviewed place waits with the ID it will
// have, which the agent can name in the text it proposes; one of a page of agents is made at once (ADR-33).
func TestAProposedAttachment(t *testing.T) {
	db, _ := setup(t)
	if err := db.EnsureRoots(inMain(), anna, false, "admins"); err != nil {
		t.Fatal(err)
	}
	_, folder, guide, _, _ := reviewedGuide(t, db)
	agent := asAgent(anna)
	_, err := proposeUploadOf(t, db, agent, UploadTarget{Page: guide.ID}, "screen.png", sha(15))
	var p *Proposed
	if !errors.As(err, &p) || p.Attachment == "" {
		t.Fatalf("the attachment waits with its ID: %v", err)
	}
	if list, _ := db.Attachments(asPerson(anna), guide.ID, anna.ID); len(list) != 0 {
		t.Errorf("no attachment yet: %+v", list)
	}
	ref, err := db.CreatePageOf(agent, anna, "API", folder.ID, "", pagekind.Reference)
	if err != nil {
		t.Fatal(err)
	}
	if done, err := proposeUploadOf(t, db, agent, UploadTarget{Page: ref.ID}, "spec.pdf", sha(16)); err != nil || done.Attachment == "" {
		t.Errorf("a page of agents takes it at once: %+v %v", done, err)
	}
	if _, err := db.Accept(asPerson(anna), p.IDs[0], anna.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	list, err := db.Attachments(asPerson(anna), guide.ID, anna.ID)
	if err != nil || len(list) != 1 || list[0].ID != p.Attachment {
		t.Errorf("the attachment has the ID it was given: %+v %v", list, err)
	}
	// An ID that is taken when the person decides (a restore wrote one) makes the proposal stale, not a second one.
	_, err = proposeUploadOf(t, db, agent, UploadTarget{Page: guide.ID}, "second.png", sha(17))
	var again *Proposed
	if !errors.As(err, &again) {
		t.Fatalf("the second attachment waits: %v", err)
	}
	if _, err := db.pool.Exec(inMain(), `INSERT INTO attachments (page, id, blob, size, name, content_type, author)
		SELECT page, $2, blob, size, 'other.png', content_type, author FROM attachments WHERE page = $1 AND id = $3`, guide.ID, again.Attachment, p.Attachment); err != nil {
		t.Fatal(err)
	}
	if got := proposalOf(t, db, guide.ID, anna.ID, again.IDs[0]); !got.Stale {
		t.Errorf("the proposal of a taken ID is not stale: %+v", got)
	}
	if _, err := db.Accept(asPerson(anna), again.IDs[0], anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepting an attachment whose ID is taken: %v", err)
	}
}

// TestProposedNotes (T-124): notes of an agent wait; notes changed by someone since make the proposal stale, and
// accepted they are the agent's summary, marked as written by AI, in the person's change.
func TestProposedNotes(t *testing.T) {
	db, _ := setup(t)
	_, file := reviewedInbox(t, db)
	agent := asAgent(anna)
	_, err := db.SetFileNotes(agent, file.ID, anna.ID, NotesChange{Summary: ptr("An offer for the roof."), Agent: true})
	id := proposed(t, err)[0]
	// The backup of the files carries no proposal: it counts what waits, to name it (T-124).
	roots, _, err := db.AllFiles(inMain())
	if err != nil {
		t.Fatal(err)
	}
	waiting := map[string]int{}
	var walk func(n *FileNode)
	walk = func(n *FileNode) {
		waiting[n.ID] = n.Waiting
		for _, k := range n.Kids {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	if waiting[file.ID] != 1 {
		t.Errorf("the backup does not count the proposal of the notes: %v", waiting)
	}
	if p := proposalOf(t, db, file.ID, bob.ID, id); p.Op != ProposeNotes || p.Value != "Summary:\nAn offer for the roof." || p.Stale {
		t.Errorf("the proposal shows the summary: %+v", p)
	}
	if _, err := db.SetFileNotes(asPerson(bob), file.ID, bob.ID, NotesChange{Notes: ptr("Ask Bob.")}); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, file.ID, bob.ID, id); !p.Stale {
		t.Errorf("notes changed since: %+v", p)
	}
	if _, err := db.AcceptProposal(asPerson(bob), id, bob.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepted over notes changed since: %v", err)
	}
	_, err = db.SetFileNotes(agent, file.ID, anna.ID, NotesChange{Summary: ptr("An offer for the roof."), Agent: true})
	again := proposed(t, err)[0]
	if _, err := db.AcceptProposal(asPerson(bob), again, bob.ID, 0, nil); err != nil {
		t.Fatal(err)
	}
	v, err := db.FileNotes(asPerson(bob), file.ID, bob.ID)
	if err != nil || v.Summary != "An offer for the roof." || !v.SummaryAI || v.Notes != "Ask Bob." || v.ChangedBy != bob.ID {
		t.Errorf("the summary is in, by bob: %+v %v", v, err)
	}
}

// TestAProposedFileCountsInTheStorage (T-124): the bytes of a proposed file count in the storage of the tenant while it
// waits, and taking it back gives them back.
func TestAProposedFileCountsInTheStorage(t *testing.T) {
	db, _ := setup(t)
	inbox, _ := reviewedInbox(t, db)
	used := func() int64 {
		t.Helper()
		var n int64
		if err := db.pool.QueryRow(inMain(), `SELECT `+storageUsed).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := used()
	_, err := proposeUploadOf(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "plan.pdf", sha(17))
	id := proposed(t, err)[0]
	// The 10 bytes of the file, beside what the proposal writes of itself.
	var own int64
	if err := db.pool.QueryRow(inMain(), `SELECT octet_length(payload::text) + octet_length(coalesce(was::text, '')) FROM proposals WHERE id = $1`, id).Scan(&own); err != nil {
		t.Fatal(err)
	}
	if grown := used() - before; grown != own+10 {
		t.Errorf("the bytes count: grew by %d, want %d", grown, own+10)
	}
	if _, err := db.DropProposal(asPerson(anna), id, anna.ID); err != nil {
		t.Fatal(err)
	}
	if used() != before {
		t.Errorf("taken back, its room is free: %d, was %d", used(), before)
	}
}

func blobKnown(t *testing.T, db *DB, hash string) bool {
	t.Helper()
	var known bool
	if err := db.pool.QueryRow(inMain(), "SELECT EXISTS (SELECT 1 FROM blobs WHERE sha256 = $1)", hash).Scan(&known); err != nil {
		t.Fatal(err)
	}
	return known
}

// TestAProposalOfMetadataIsStaleOnceAPersonChangedIt (T-124): a proposal of a title, tags, a description or a move
// remembers what it changes as it stood; a person who changed it meanwhile is not overwritten blindly, the proposal is
// stale. One that still sees what stands is accepted.
func TestAProposalOfMetadataIsStaleOnceAPersonChangedIt(t *testing.T) {
	db, _ := setup(t)
	_, folder, guide, _, _ := reviewedGuide(t, db)
	person, agent := asPerson(anna), asAgent(anna)
	other, err := db.CreateFolder(person, anna, "Old guides", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Rename(agent, guide.ID, anna.ID, "Restore files")
	title := proposed(t, err)[0]
	_, err = db.SetTags(agent, guide.ID, anna.ID, []string{"backup"})
	tags := proposed(t, err)[0]
	_, err = db.SetDescription(agent, guide.ID, anna.ID, "How to bring files back.")
	description := proposed(t, err)[0]
	_, err = db.Move(agent, guide.ID, anna.ID, other.ID, "")
	move := proposed(t, err)[0]
	for _, id := range []int64{title, tags, description, move} {
		if p := proposalOf(t, db, guide.ID, anna.ID, id); p.Stale {
			t.Errorf("proposal %s is stale before anything changed", p.Op)
		}
	}
	// A person changes the title and moves the page; tags and description stay.
	if _, err := db.Rename(person, guide.ID, anna.ID, "Restore from the backup"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(person, guide.ID, anna.ID, folder.ID, ""); err != nil {
		t.Fatal(err)
	}
	other2, err := db.CreateFolder(person, anna, "Archive", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Move(person, guide.ID, anna.ID, other2.ID, ""); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{title, move} {
		if p := proposalOf(t, db, guide.ID, anna.ID, id); !p.Stale {
			t.Errorf("proposal %s is not stale after a person changed it", p.Op)
		}
		if _, err := db.AcceptProposal(person, id, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
			t.Errorf("accepting a stale proposal %d: %v", id, err)
		}
	}
	if o, _ := db.Object(person, guide.ID, anna.ID); o.Title != "Restore from the backup" || o.Parent != other2.ID {
		t.Errorf("the person's change is overwritten: %q in %s", o.Title, o.Parent)
	}
	for _, id := range []int64{tags, description} {
		if _, err := db.AcceptProposal(person, id, anna.ID, 0, nil); err != nil {
			t.Errorf("accepting what still stands %d: %v", id, err)
		}
	}
	if o, _ := db.Object(person, guide.ID, anna.ID); !slices.Equal(o.Tags, []string{"backup"}) || o.Description != "How to bring files back." {
		t.Errorf("the accepted proposals: %v %q", o.Tags, o.Description)
	}
}

// TestAProposedFileNeedsRoomWhenItIsAccepted (T-124): a waiting proposal holds no room in the root of the files; the
// person who accepts it needs room there as for an upload of their own, and a full root refuses it and keeps the
// proposal.
func TestAProposedFileNeedsRoomWhenItIsAccepted(t *testing.T) {
	db, _ := setup(t)
	inbox, _ := reviewedInbox(t, db)
	_, err := proposeUploadOf(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "plan.pdf", sha(21))
	id := proposed(t, err)[0]
	// The root holds the file of 10 bytes; with a quota of 15 the 10 of the proposal no longer fit.
	if err := db.SetQuota(inMain(), inbox.ID, 15); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptProposal(asPerson(bob), id, bob.ID, 0, nil); !errors.Is(err, ErrQuota) {
		t.Fatalf("accepted into a full root: %v", err)
	}
	if p := proposalOf(t, db, inbox.ID, bob.ID, id); p.File == nil {
		t.Errorf("the refused proposal is gone: %+v", p)
	}
	if err := db.SetQuota(inMain(), inbox.ID, 20); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptProposal(asPerson(bob), id, bob.ID, 0, nil); err != nil {
		t.Errorf("accepted with room: %v", err)
	}
}

// TestTheBytesOfAProposedFileKeepTheHorizon (T-124, as T-67): someone who may change the folder only since after the
// agent proposed the file reads none of its bytes and accepts nothing; the owner of the folder does.
func TestTheBytesOfAProposedFileKeepTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	inbox, _ := notesFile(t, db)
	if err := db.SetReviewed(asPerson(anna), inbox.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	_, err := proposeUploadOf(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "salaries.pdf", sha(23))
	id := proposed(t, err)[0]
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, inbox.ID, admin, ToPerson, dora.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, inbox.ID, dora.ID, id); !p.Older || p.File != nil {
		t.Errorf("dora sees the file from before she came: %+v", p)
	}
	if _, err := db.ProposalContent(asPerson(dora), id, dora.ID); !errors.Is(err, ErrProposalOlder) {
		t.Errorf("dora reads the bytes from before she came: %v", err)
	}
	if c, err := db.ProposalContent(asPerson(anna), id, anna.ID); err != nil || c.Blob != sha(23) {
		t.Errorf("anna reads them: %+v %v", c, err)
	}
}
