// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestMovingAnAttachmentKeepsItsMark: moving an attachment to the files is no check (T-127). The version it becomes
// carries the mark of an agent's upload; an unmarked attachment makes an unmarked version.
func TestMovingAnAttachmentKeepsItsMark(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if err := db.EnsureRoots(ctx, anna, false, ""); err != nil {
		t.Fatal(err)
	}
	mine := rootOfRole(t, db, anna.ID, RootUser)
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Plan", team.ID)
	marked := upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "shot.png", 7, sha(1)).Attachment
	plain := upload(t, db, anna.ID, UploadTarget{Page: page.ID}, "note.png", 8, sha(2)).Attachment
	if _, err := db.pool.Exec(ctx, "UPDATE attachments SET wider = true WHERE page = $1 AND id = $2", page.ID, marked); err != nil {
		t.Fatal(err)
	}
	wider := func(attachment string) bool {
		t.Helper()
		file, err := db.MoveAttachment(ctx, page.ID, attachment, anna.ID, mine.ID)
		if err != nil {
			t.Fatal(err)
		}
		versions, err := db.FileVersions(ctx, file.ID, anna.ID)
		if err != nil || len(versions) != 1 {
			t.Fatalf("the versions of the moved attachment: %+v %v", versions, err)
		}
		return versions[0].Wider
	}
	if !wider(marked) {
		t.Error("the moved attachment lost the mark of the agent's upload")
	}
	if wider(plain) {
		t.Error("an unmarked attachment became a marked version")
	}
}

// TestACopyByAnAgentCarriesTheHint: a copy an agent makes over the API is a write of an agent (T-128). Every block of a
// copied page of human documentation carries the hint of a block the agent made, which the person takes back; a hint the
// original had keeps for whom and when (T-110). A person's copy adds none, and a page for agents gets none unless the
// agent read narrower content.
func TestACopyByAnAgentCarriesTheHint(t *testing.T) {
	db := open(t)
	ctx := inMain()
	person := asPerson(anna)
	team, _ := db.createShared(ctx, anna, "Team")
	guide, _ := db.CreatePageOf(person, anna, "Restore", team.ID, "", pagekind.HowTo)
	first, _ := db.AddBlock(person, guide.ID, anna.ID, "", "Open the backup.")
	second, _ := db.AddBlock(person, guide.ID, anna.ID, first.ID, "Copy the files.")
	if _, err := db.EditBlock(asAgent(anna), guide.ID, second.ID, anna.ID, "Copy all files."); err != nil {
		t.Fatal(err)
	}
	then := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	if _, err := db.pool.Exec(ctx, "UPDATE ai_changes SET at = $2 WHERE page = $1", guide.ID, then); err != nil {
		t.Fatal(err)
	}

	made, err := db.Copy(asAgent(bob), guide.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	changes, err := db.AIChanges(ctx, made.ID, bob.ID)
	if err != nil || len(changes) != 2 {
		t.Fatalf("the hints of the agent's copy: %+v %v", changes, err)
	}
	one, two := changeOf(t, changes, first.ID), changeOf(t, changes, second.ID)
	if one == nil || one.Base != 0 || one.By != "Bob" || one.Wider || one.Deleted {
		t.Errorf("a block the agent copied: %+v", one)
	}
	if two == nil || two.By != "Anna Berg" || !two.At.Equal(then) {
		t.Errorf("a hint the original had: %+v", two)
	}
	// The person takes the copied block back: it goes from the copy, the original stays.
	if err := db.TakeBack(asPerson(bob), made.ID, first.ID, bob.ID, one.Head, nil); err != nil {
		t.Fatalf("taking back: %v", err)
	}
	if blocks, _ := db.Blocks(ctx, made.ID, bob.ID); len(blocks) != 1 || blocks[0].ID != second.ID {
		t.Errorf("the copy after taking back: %+v", blocks)
	}
	if blocks, _ := db.Blocks(ctx, guide.ID, bob.ID); len(blocks) != 2 {
		t.Errorf("the original after taking back in the copy: %+v", blocks)
	}

	// A person's copy brings only the hint the original had.
	byPerson, err := db.Copy(asPerson(bob), guide.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if changes, _ := db.AIChanges(ctx, byPerson.ID, bob.ID); len(changes) != 1 || changes[0].Block != second.ID {
		t.Errorf("a person's copy: %+v", changes)
	}

	// A page for agents carries no hint per change; only the mark of reading narrower content.
	notes, _ := db.CreatePageOf(person, anna, "Notes", team.ID, "", pagekind.Reference)
	if _, err := db.AddBlock(person, notes.ID, anna.ID, "", "Port 5432."); err != nil {
		t.Fatal(err)
	}
	hints := func(page string) (n, wider int) {
		t.Helper()
		if err := db.pool.QueryRow(ctx, "SELECT count(*), count(*) FILTER (WHERE wider) FROM ai_changes WHERE page = $1", page).Scan(&n, &wider); err != nil {
			t.Fatal(err)
		}
		return n, wider
	}
	plain, err := db.Copy(asAgent(bob), notes.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := hints(plain.ID); n != 0 {
		t.Errorf("an agent's copy of a page for agents carries %d hints", n)
	}
	marked, err := db.Copy(WithWider(asAgent(bob)), notes.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if n, wider := hints(marked.ID); n != 1 || wider != 1 {
		t.Errorf("an agent's copy after reading narrower content: %d hints, %d marked", n, wider)
	}
}

// TestACopyInEveryUseByAnAgentCarriesTheHint: the copy in every use (ADR-22) an agent writes, and the copy it keeps on a
// placeholder, are writes of an agent (T-128): the block of the use carries the hint, with the text before. A person's
// copy carries none.
func TestACopyInEveryUseByAnAgentCarriesTheHint(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	use := func(by context.Context, title string, embedBy context.Context) (src, user Object) {
		t.Helper()
		src, _ = db.CreatePage(ctx, anna, title+" source", team.ID)
		user, _ = db.CreatePage(ctx, anna, title+" use", team.ID)
		if _, err := db.AddBlock(ctx, src.ID, anna.ID, "", "Shared step."); err != nil {
			t.Fatal(err)
		}
		if _, err := db.AddBlock(embedBy, user.ID, anna.ID, "", `::embed{ref="`+src.ID+`#b1"}`); err != nil {
			t.Fatal(err)
		}
		if err := db.DeleteBlockWays(by, src.ID, "b1", anna.ID, map[string]Way{"*": {Way: WayCopies}}); err != nil {
			t.Fatal(err)
		}
		if b, _ := db.Blocks(ctx, user.ID, anna.ID); len(b) != 1 || b[0].Body != "Shared step." {
			t.Fatalf("the copy in the use: %+v", b)
		}
		return src, user
	}
	_, user := use(asAgent(anna), "Agent", ctx)
	changes, _ := db.AIChanges(ctx, user.ID, anna.ID)
	if len(changes) != 1 || changes[0].Block != "b1" || changes[0].Base == 0 || changes[0].By != "Anna Berg" {
		t.Errorf("the copy an agent wrote into a use: %+v", changes)
	}
	_, other := use(asPerson(anna), "Person", ctx)
	if changes, _ := db.AIChanges(ctx, other.ID, anna.ID); len(changes) != 0 {
		t.Errorf("a person's copy into a use: %+v", changes)
	}
	// A person's copy is no check of what an agent wrote in the block of the use: its hint stays.
	_, agents := use(asPerson(anna), "Agent's use", asAgent(anna))
	if changes, _ := db.AIChanges(ctx, agents.ID, anna.ID); len(changes) != 1 || changes[0].Base != 0 {
		t.Errorf("a person's copy into a block an agent made: %+v", changes)
	}

	// Keep a copy here, on the placeholder of something deleted everywhere.
	keep := func(by context.Context, title string) Object {
		t.Helper()
		src, _ := db.CreatePage(ctx, anna, title+" gone", team.ID)
		page, _ := db.CreatePage(ctx, anna, title+" here", team.ID)
		if _, err := db.AddBlock(ctx, page.ID, anna.ID, "", `::embed{ref="`+src.ID+`#b7"}`); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := db.pool.QueryRow(ctx, `INSERT INTO removed (page, target, blocks, after, removed_by) VALUES ($1, 'b7', '[{"id":"b7","body":"Old step."}]', '', $2) RETURNING id`,
			src.ID, anna.ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := db.KeepCopy(by, id, page.ID, anna.ID); err != nil {
			t.Fatal(err)
		}
		return page
	}
	kept := keep(asAgent(anna), "Agent")
	if changes, _ := db.AIChanges(ctx, kept.ID, anna.ID); len(changes) != 1 || changes[0].Base == 0 {
		t.Errorf("a copy an agent kept: %+v", changes)
	}
	if changes, _ := db.AIChanges(ctx, keep(asPerson(anna), "Person").ID, anna.ID); len(changes) != 0 {
		t.Errorf("a copy a person kept: %+v", changes)
	}
}

// TestAMoveCarriesTheHint: a block an agent moves into another page is a write of an agent there (T-149), and moving is
// no check: a person's move takes the open hint of the block along, for whom and when it was, and a plain block stays
// plain. Taking back a block that was moved in is refused, since it would delete its only text; checking it works.
func TestAMoveCarriesTheHint(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	from, _ := db.CreatePage(ctx, anna, "From", team.ID)
	to, _ := db.CreatePage(ctx, anna, "To", team.ID)
	if _, err := db.AddBlock(ctx, to.ID, anna.ID, "", "Kept here."); err != nil {
		t.Fatal(err)
	}
	add := func(body string) Block {
		t.Helper()
		b, err := db.AddBlock(ctx, from.ID, anna.ID, "", body)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	// An agent moves a person's block: the hint opens at the target, as a block the agent put there.
	moved, err := db.MoveBlockTo(asAgent(bob), from.ID, add("Step one.").ID, bob.ID, to.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	changes, _ := db.AIChanges(ctx, to.ID, anna.ID)
	c := changeOf(t, changes, moved)
	if len(changes) != 1 || c == nil || c.Base != 0 || c.By != "Bob" {
		t.Fatalf("the block an agent moved in: %+v", changes)
	}
	if err := db.TakeBack(asPerson(anna), to.ID, moved, anna.ID, c.Head, nil); !errors.Is(err, ErrMovedHere) {
		t.Errorf("taking back a block moved in: %v", err)
	}
	if blocks, _ := db.Blocks(ctx, to.ID, anna.ID); len(blocks) != 2 {
		t.Errorf("the target after the refused taking back: %+v", blocks)
	}
	if err := db.CheckChange(asPerson(anna), to.ID, moved, anna.ID, c.Head); err != nil {
		t.Errorf("checking a block moved in: %v", err)
	}

	// A person moves a block an agent changed: the hint goes along with whom and when.
	edited := add("Step two.")
	if _, err := db.EditBlock(WithWider(asAgent(anna)), from.ID, edited.ID, anna.ID, "Step two, done."); err != nil {
		t.Fatal(err)
	}
	then := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	if _, err := db.pool.Exec(ctx, "UPDATE ai_changes SET at = $2 WHERE page = $1", from.ID, then); err != nil {
		t.Fatal(err)
	}
	carried, err := db.MoveBlockTo(asPerson(bob), from.ID, edited.ID, bob.ID, to.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	changes, _ = db.AIChanges(ctx, to.ID, anna.ID)
	if c := changeOf(t, changes, carried); len(changes) != 1 || c == nil || c.By != "Anna Berg" || !c.At.Equal(then) || !c.Wider || c.Base != 0 {
		t.Errorf("the hint a person's move took along: %+v", changes)
	}
	if left, _ := db.AIChanges(ctx, from.ID, anna.ID); changeOf(t, left, edited.ID) != nil {
		t.Errorf("the source after a person's move: %+v", left)
	}

	// A plain block a person moves stays plain.
	plain, err := db.MoveBlockTo(asPerson(bob), from.ID, add("Step three.").ID, bob.ID, to.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if changes, _ := db.AIChanges(ctx, to.ID, anna.ID); changeOf(t, changes, plain) != nil {
		t.Errorf("a person's move of a plain block: %+v", changes)
	}
}

// TestANewMasterCarriesTheHint: deleting a section in use with a new master moves its blocks into the page of a use
// (ADR-22). By an agent that is a write of an agent there (T-149), and the blocks of the section an agent takes out of
// the old page stay visible there; a person's new master takes the open hints along.
func TestANewMasterCarriesTheHint(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	section := func(title string) (src, user Object) {
		t.Helper()
		src, _ = db.CreatePage(ctx, anna, title+" source", team.ID)
		user, _ = db.CreatePage(ctx, anna, title+" use", team.ID)
		head, _ := db.AddBlock(ctx, src.ID, anna.ID, "", "## Restore")
		if _, err := db.AddBlock(ctx, src.ID, anna.ID, head.ID, "Open the backup."); err != nil {
			t.Fatal(err)
		}
		if _, err := db.AddBlock(ctx, user.ID, anna.ID, "", `::embed{ref="`+src.ID+`#b1.section"}`); err != nil {
			t.Fatal(err)
		}
		return src, user
	}
	master := func(by context.Context, src, user Object) {
		t.Helper()
		if err := db.DeleteBlockWays(by, src.ID, "b1", anna.ID, map[string]Way{"*": {Way: WayMaster, Master: user.ID + "#b1"}}); err != nil {
			t.Fatal(err)
		}
		if b, _ := db.Blocks(ctx, user.ID, anna.ID); len(b) != 2 || !strings.HasPrefix(b[1].Body, "Open the ") {
			t.Fatalf("the new master: %+v", b)
		}
	}

	src, user := section("Agent")
	master(asAgent(bob), src, user)
	if changes, _ := db.AIChanges(ctx, user.ID, anna.ID); len(changes) != 2 {
		t.Errorf("the new master an agent made: %+v", changes)
	}
	left, _ := db.AIChanges(ctx, src.ID, anna.ID)
	if c := changeOf(t, left, "b2"); c == nil || c.Moved == "" {
		t.Errorf("the rest of the section an agent moved, in the old page: %+v", left)
	}

	src, user = section("Person")
	if _, err := db.EditBlock(asAgent(anna), src.ID, "b2", anna.ID, "Open the newest backup."); err != nil {
		t.Fatal(err)
	}
	master(asPerson(bob), src, user)
	changes, _ := db.AIChanges(ctx, user.ID, anna.ID)
	if len(changes) != 1 || changes[0].Block == "b1" || changes[0].By != "Anna Berg" {
		t.Errorf("the new master a person made of a block with a hint: %+v", changes)
	}
}

// TestACopyInEveryUseCarriesTheOpenHint: the copy in every use a person makes carries the open hint of the block it
// copies (T-150): what an agent wrote stays unchecked in the use, for whom and when, with the embedding as the text
// before. A block without a hint gives none.
func TestACopyInEveryUseCarriesTheOpenHint(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	copied := func(title string, agent bool) Object {
		t.Helper()
		src, _ := db.CreatePage(ctx, anna, title+" source", team.ID)
		user, _ := db.CreatePage(ctx, anna, title+" use", team.ID)
		if _, err := db.AddBlock(ctx, src.ID, anna.ID, "", "Shared step."); err != nil {
			t.Fatal(err)
		}
		if agent {
			if _, err := db.EditBlock(WithWider(asAgent(anna)), src.ID, "b1", anna.ID, "Shared step, by AI."); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.AddBlock(ctx, user.ID, anna.ID, "", `::embed{ref="`+src.ID+`#b1"}`); err != nil {
			t.Fatal(err)
		}
		if err := db.DeleteBlockWays(asPerson(bob), src.ID, "b1", bob.ID, map[string]Way{"*": {Way: WayCopies}}); err != nil {
			t.Fatal(err)
		}
		return user
	}
	user := copied("Agent", true)
	changes, _ := db.AIChanges(ctx, user.ID, anna.ID)
	if len(changes) != 1 || changes[0].Block != "b1" || changes[0].Base == 0 || changes[0].By != "Anna Berg" || !changes[0].Wider {
		t.Fatalf("the copy of a block with an open hint: %+v", changes)
	}
	diff, err := db.ChangeOf(ctx, user.ID, "b1", anna.ID)
	if err != nil || !strings.Contains(diff.Before, "::embed") || diff.Now != "Shared step, by AI." {
		t.Errorf("the text before and now of the copy: %+v %v", diff, err)
	}
	if changes, _ := db.AIChanges(ctx, copied("Person", false).ID, anna.ID); len(changes) != 0 {
		t.Errorf("the copy of a block without a hint: %+v", changes)
	}
}
