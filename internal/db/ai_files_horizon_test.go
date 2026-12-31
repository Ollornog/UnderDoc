// SPDX-License-Identifier: MIT

package db

import (
	"fmt"
	"testing"
	"time"
)

// TestAIFilesDecideAPageOnce (T-182): the AI that names attachments of a page decides the page once, its rights and
// the horizon of the reader alike, not once for every attachment the page has. What a deep place costs to decide (both
// walk up the tree) is paid once for a page of twenty attachments as for a page of one: counted in pages of the
// database, not in time.
func TestAIFilesDecideAPageOnce(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	parent := space.ID
	for i := range 40 {
		f, err := db.CreateFolder(ctx, anna, fmt.Sprintf("Level %d", i), parent)
		if err != nil {
			t.Fatal(err)
		}
		parent = f.ID
	}
	const many = 20
	first := 9300
	page := func(title, parent string, attachments int) Object {
		p, err := db.CreatePage(ctx, anna, title, parent)
		if err != nil {
			t.Fatal(err)
		}
		for i := range attachments {
			upload(t, db, anna.ID, UploadTarget{Page: p.ID}, fmt.Sprintf("f%d.pdf", i), 4, sha(first))
			first++
		}
		return p
	}
	shallowOne, deepOne := page("Shallow one", space.ID, 1), page("Deep one", parent, 1)
	shallowMany, deepMany := page("Shallow many", space.ID, many), page("Deep many", parent, many)
	all := []string{shallowOne.ID, deepOne.ID, shallowMany.ID, deepMany.ID}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	// A text for each, as the server read it: without one an attachment is left out before its horizon is asked.
	if _, err := db.pool.Exec(ctx, `INSERT INTO file_texts (blob, source, text, author, content_type)
		SELECT blob, 'server', 'words', author, content_type FROM attachments WHERE page = ANY($1)`, all); err != nil {
		t.Fatal(err)
	}
	want := func(p Object) []any { return []any{[]string{p.ID}, []string{"f0.pdf"}, carl.ID} }
	for _, p := range []Object{shallowOne, deepOne, shallowMany, deepMany} {
		if got, err := db.AIFiles(ctx, []AIFileWant{{Object: p.ID, Name: "f0.pdf"}}, carl.ID); err != nil || len(got) != 1 {
			t.Fatalf("carl is given %d files of %s (%v), want the one named", len(got), p.Title, err)
		}
	}
	queryWork(t, db, ctx, aiFilesQuery, want(deepMany)...) // warm
	one := queryWork(t, db, ctx, aiFilesQuery, want(deepOne)...) - queryWork(t, db, ctx, aiFilesQuery, want(shallowOne)...)
	more := queryWork(t, db, ctx, aiFilesQuery, want(deepMany)...) - queryWork(t, db, ctx, aiFilesQuery, want(shallowMany)...)
	t.Logf("a deep page costs %d more pages of the database with one attachment, %d with %d", one, more, many)
	if one <= 0 {
		t.Fatalf("a deep page costs nothing more (%d): the test measures nothing", one)
	}
	if more > 2*one+20 {
		t.Errorf("a deep page is decided for every attachment: %d more pages of the database with one, %d with %d", one, more, many)
	}
}
