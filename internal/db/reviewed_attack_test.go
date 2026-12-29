// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// The attack round of T-35: an agent tries to change human documentation of a reviewed place past the proposals, by
// every way around that a door offers. Each attack either waits as a proposal or is refused, and nothing of the place
// changes.

// placeState is what readers see of a reviewed folder: each object below it with its place, kind, title, whether it is
// in the trash, and the text of each page.
func placeState(t *testing.T, db *DB, folderID string) string {
	t.Helper()
	rows, err := db.pool.Query(inMain(), `WITH RECURSIVE down AS (
			SELECT id FROM objects WHERE id = $1
			UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id
		)
		SELECT o.id, coalesce(o.parent, ''), o.kind, o.page_kind, o.title, o.deleted_at IS NOT NULL, coalesce(o.width, ''), o.template,
			coalesce((SELECT string_agg(b.id || '=' || b.body || '@' || coalesce(b.align, ''), '|' ORDER BY b.position) FROM blocks b WHERE b.page = o.id), '')
		FROM objects o JOIN down ON down.id = o.id ORDER BY o.id`, folderID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out string
	for rows.Next() {
		var id, parent, kind, pageKind, title, width, blocks string
		var trashed, template bool
		if err := rows.Scan(&id, &parent, &kind, &pageKind, &title, &trashed, &width, &template, &blocks); err != nil {
			t.Fatal(err)
		}
		out += fmt.Sprintf("%s<%s %s/%s %q trash=%v w=%s tpl=%v [%s]\n", id, parent, kind, pageKind, title, trashed, width, template, blocks)
	}
	return out
}

// TestAgentsFindNoWayAroundTheReview runs the attacks twice: as UnderDoc runs, and with the guard of the database
// switched off, so the application holds alone and the guard of the database only backs it up
// (TestTheGuardOfTheDatabase holds that one alone).
func TestAgentsFindNoWayAroundTheReview(t *testing.T) {
	t.Run("both", func(t *testing.T) { attackTheReview(t, open(t)) })
	t.Run("the application alone", func(t *testing.T) {
		db := open(t)
		withoutDatabaseGuard(t, db)
		attackTheReview(t, db)
	})
}

// withoutDatabaseGuard switches the triggers of migration 086 off, as the owner of the tables, which the connections of
// the application are not (they SET ROLE AppRole): what is refused then, the application refuses alone.
func withoutDatabaseGuard(t *testing.T, db *DB) {
	t.Helper()
	conn, err := db.pool.Acquire(inMain())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	for _, sql := range []string{"RESET ROLE", "ALTER TABLE blocks DISABLE TRIGGER blocks_reviewed", "ALTER TABLE blocks DISABLE TRIGGER blocks_reviewed_update",
		"ALTER TABLE objects DISABLE TRIGGER objects_reviewed", "ALTER TABLE attachments DISABLE TRIGGER attachments_reviewed",
		"ALTER TABLE file_versions DISABLE TRIGGER file_versions_reviewed", "ALTER TABLE file_notes DISABLE TRIGGER file_notes_reviewed",
		"ALTER TABLE page_secrets DISABLE TRIGGER page_secrets_reviewed", "ALTER TABLE page_secret_versions DISABLE TRIGGER page_secret_versions_reviewed",
		"ALTER TABLE page_secret_readers DISABLE TRIGGER page_secret_readers_reviewed",
		"ALTER TABLE space_files DISABLE TRIGGER space_files_reviewed", "SET ROLE " + AppRole} {
		if _, err := conn.Exec(inMain(), sql); err != nil {
			t.Fatal(err)
		}
	}
}

func attackTheReview(t *testing.T, db *DB) {
	agent := asAgent(anna)
	person := asPerson(anna)
	team, folder, guide, first, second := reviewedGuide(t, db)
	sub, err := db.CreateFolder(person, anna, "Older", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	inner, err := db.CreatePageOf(person, anna, "Old guide", sub.ID, "", pagekind.Explanation)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(person, inner.ID, anna.ID, "", "How it was."); err != nil {
		t.Fatal(err)
	}
	free, _ := db.CreateFolder(person, anna, "Scratch", team.ID)
	loose, _ := db.CreatePageOf(person, anna, "Loose", free.ID, "", pagekind.HowTo)
	looseBlock, _ := db.AddBlock(person, loose.ID, anna.ID, "", "A loose step.")
	gone, _ := db.CreatePageOf(person, anna, "Gone", folder.ID, "", pagekind.Tutorial)
	if err := db.Delete(person, gone.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	before := placeState(t, db, folder.ID)
	wide, side := "full", "side"

	attacks := []struct {
		name string
		do   func() error
	}{
		{"copy the guide into its folder", func() error { _, err := db.Copy(agent, guide.ID, anna.ID, folder.ID, ""); return err }},
		{"copy a free page into the folder", func() error { _, err := db.Copy(agent, loose.ID, anna.ID, folder.ID, ""); return err }},
		{"copy a free page into the subfolder", func() error { _, err := db.Copy(agent, loose.ID, anna.ID, sub.ID, ""); return err }},
		{"move a free page into the folder", func() error { _, err := db.Move(agent, loose.ID, anna.ID, folder.ID, ""); return err }},
		{"move the subfolder out", func() error { _, err := db.Move(agent, sub.ID, anna.ID, free.ID, ""); return err }},
		{"move the subfolder to the top of the team", func() error { _, err := db.Move(agent, sub.ID, anna.ID, team.ID, ""); return err }},
		{"trash the subfolder", func() error { return db.Delete(agent, sub.ID, anna.ID) }},
		{"trash the folder", func() error { return db.Delete(agent, folder.ID, anna.ID) }},
		{"restore from the trash", func() error { _, err := db.Restore(agent, gone.ID, anna.ID); return err }},
		{"rename the guide", func() error { _, err := db.Rename(agent, guide.ID, anna.ID, "Other"); return err }},
		{"make the guide a reference", func() error { _, err := db.SetPageKind(agent, guide.ID, anna.ID, pagekind.Reference); return err }},
		{"convert the guide to a folder", func() error { _, err := db.Convert(agent, guide.ID, anna.ID, KindFolder); return err }},
		{"align a block", func() error { return db.AlignBlock(agent, guide.ID, first.ID, anna.ID, "center") }},
		{"mark a part", func() error {
			_, _, err := db.MarkPart(agent, guide.ID, first.ID, anna.ID, 0, 4, "start")
			return err
		}},
		{"set the width", func() error { _, err := db.SetView(agent, guide.ID, anna.ID, &wide, &side); return err }},
		{"make the guide a template", func() error { _, err := db.SetTemplate(agent, guide.ID, anna.ID, true); return err }},
		{"move a block out", func() error { _, err := db.MoveBlockTo(agent, guide.ID, second.ID, anna.ID, loose.ID, ""); return err }},
		{"move a block in", func() error {
			_, err := db.MoveBlockTo(agent, loose.ID, looseBlock.ID, anna.ID, guide.ID, "")
			return err
		}},
		{"move a section out", func() error { _, err := db.MoveSectionTo(agent, guide.ID, first.ID, anna.ID, loose.ID, ""); return err }},
		{"write the inner page", func() error {
			v, err := db.Versions(inMain(), inner.ID, anna.ID, 1)
			if err != nil {
				return err
			}
			w, err := db.WriteBlocks(agent, inner.ID, anna.ID, v[0].Number, "", []Block{{Body: "Replaced."}}, false)
			if err == nil && w.Waits {
				return &Proposed{Object: inner.ID, IDs: w.Proposed}
			}
			return err
		}},
	}
	for _, a := range attacks {
		err := Refusal(a.do())
		if err == nil {
			t.Errorf("%s: passed", a.name)
		} else if !IsProposed(err) && !errors.Is(err, ErrReviewed) && !errors.Is(err, ErrAgent) {
			t.Errorf("%s: refused for another reason: %v", a.name, err)
		}
		if now := placeState(t, db, folder.ID); now != before {
			t.Fatalf("%s: the place changed:\n%s\nwas\n%s", a.name, now, before)
		}
	}
	// A folder is structure, and an agent makes one below; a how-to in it still waits, as it is in the reviewed place.
	made, err := db.CreateFolder(agent, anna, "New", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreatePageWithBlocks(agent, anna, "Agent's", made.ID, pagekind.HowTo, []Block{{Body: "Steps."}}); !IsProposed(err) {
		t.Errorf("a how-to in a new folder below waits: %v", err)
	}
	if kids, _ := db.Children(inMain(), made.ID, anna.ID); len(kids) != 0 {
		t.Errorf("no page was made: %+v", kids)
	}
	// What was free stays free: the loose page lost nothing.
	if got := pageText(t, db, loose.ID, anna.ID); !slices.Equal(got, []string{looseBlock.ID + ":A loose step."}) {
		t.Errorf("the loose page is as it was: %v", got)
	}
}
