// SPDX-License-Identifier: MIT

//go:build measure

package db

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// TestMeasureReadSince measures the horizon per account with many accounts (T-67): an entry that lets everyone read a
// space with folders and pages, a move of a page between a narrow space and one everyone reads, a move inside that
// space, a person joining a group with entries on several spaces, the first sign-in of a new person in a group of the
// sign-in, and the lookup. It runs only with UNDERDOC_MEASURE set to the number of accounts, under the build tag
// measure (go test -tags measure -run TestMeasureReadSince -v ./internal/db), and prints the timings and how many rows
// each wrote; the numbers go into the pull request, not into a threshold.
func TestMeasureReadSince(t *testing.T) {
	n := os.Getenv("UNDERDOC_MEASURE")
	if n == "" {
		t.Skip("set UNDERDOC_MEASURE to the number of accounts to measure")
	}
	db, ctx := setup(t)
	if _, err := db.pool.Exec(ctx, "INSERT INTO accounts (id, login, name, groups) SELECT 'm' || g, 'm' || g, 'M' || g, '{Staff}' FROM generate_series(1, $1::int) g", n); err != nil {
		t.Fatal(err)
	}
	staff, err := db.groupNamedForTest(ctx, "Staff")
	if err != nil {
		t.Fatal(err)
	}
	inner, err := db.CreateGroup(ctx, admin, "Inner", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "INSERT INTO group_members (grp, account) SELECT $1, 'm' || g FROM generate_series(1, $2::int, 4) g", inner.ID, n); err != nil {
		t.Fatal(err)
	}
	rowsNow := func() int {
		var c int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM read_since").Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	timed := func(what string, f func() error) {
		t.Helper()
		before := rowsNow()
		start := time.Now()
		if err := f(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		t.Logf("%s: %v, %d rows written", what, time.Since(start), rowsNow()-before)
	}
	// A space of 20 folders with 10 pages each, every fifth folder with an entry of its own for Inner, every page
	// of another owner.
	handbook, _ := db.CreateCollection(ctx, anna, "Handbook", "")
	var pages []string
	for f := range 20 {
		folder, err := db.CreateFolder(ctx, anna, fmt.Sprintf("Folder %d", f), handbook.ID)
		if err != nil {
			t.Fatal(err)
		}
		if f%5 == 0 {
			if err := db.SetEntries(ctx, folder.ID, admin, ToGroup, inner.ID, entries(ActWrite, Allow), true); err != nil {
				t.Fatal(err)
			}
		}
		for p := range 10 {
			owner := bob
			if p%2 == 0 {
				owner = carl
			}
			if err := db.SetEntries(ctx, folder.ID, admin, ToPerson, owner.ID, entries(ActRead, Allow, ActCreate, Allow), true); err != nil {
				t.Fatal(err)
			}
			page, err := db.CreatePage(ctx, owner, fmt.Sprintf("Page %d", p), folder.ID)
			if err != nil {
				t.Fatal(err)
			}
			pages = append(pages, page.ID)
		}
	}
	// The statistics of what the setup made, as the owner (T-80): without them the plans are those of empty tables.
	if err := db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	timed("the tenant given reading on a space of 220 objects", func() error {
		return db.SetGrant(ctx, handbook.ID, admin, ToTenant, "", RoleRead)
	})
	narrow, _ := db.CreateCollection(ctx, anna, "Narrow", "")
	if err := db.SetGrant(ctx, narrow.ID, admin, ToGroup, inner.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	timed("a page moved from the space everyone reads into the narrow one", func() error {
		_, err := db.Move(asPerson(anna), pages[0], anna.ID, narrow.ID, "")
		return err
	})
	timed("the page moved back", func() error {
		_, err := db.Move(asPerson(anna), pages[0], anna.ID, handbook.ID, "")
		return err
	})
	timed("a page moved between two folders of the space", func() error {
		var folder string
		if err := db.pool.QueryRow(ctx, "SELECT parent FROM objects WHERE id = $1", pages[15]).Scan(&folder); err != nil {
			return err
		}
		_, err := db.Move(asPerson(anna), pages[1], anna.ID, folder, "")
		return err
	})
	for s := range 5 {
		space, _ := db.CreateCollection(ctx, anna, fmt.Sprintf("Staff %d", s), "")
		if err := db.SetGrant(ctx, space.ID, admin, ToGroup, staff, RoleRead); err != nil {
			t.Fatal(err)
		}
	}
	timed("a person put into Inner", func() error { return db.SetMember(ctx, admin, inner.ID, "m2", true) })
	timed("the first sign-in of a new person in Staff", func() error {
		_, err := db.BindGate(ctx, account.User{RemoteID: "6702", Login: "new", Name: "New", Kind: account.KindPerson,
			AuthKind: account.AuthSession, Groups: []string{"Staff"}})
		return err
	})
	timed("a sign-in naming the same groups", func() error {
		_, err := db.BindGate(ctx, account.User{RemoteID: "6702", Login: "new", Name: "New", Kind: account.KindPerson,
			AuthKind: account.AuthSession, Groups: []string{"Staff"}})
		return err
	})
	start := time.Now()
	for _, p := range pages[:20] {
		if _, err := db.Horizon(ctx, p, "m3"); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("the horizon of 20 pages for one reader: %v", time.Since(start))
}

// TestMeasureAttachmentList measures the list of the attachments of a page, one of them, and the names the search
// checks, for a later reader and for the owner (M15 of review round 11a): a page with one block per attachment, each
// edited the given number of times, the last edit of every second one dropping the picture. It runs only with
// UNDERDOC_MEASURE_ATTACHMENTS set to "<attachments>x<edits>" (300x20 is 6,000 versions), under the build tag measure.
func TestMeasureAttachmentList(t *testing.T) {
	var attachments, edits int
	if _, err := fmt.Sscanf(os.Getenv("UNDERDOC_MEASURE_ATTACHMENTS"), "%dx%d", &attachments, &edits); err != nil {
		t.Skip("set UNDERDOC_MEASURE_ATTACHMENTS to <attachments>x<edits>")
	}
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, err := db.CreatePage(ctx, anna, "Big", space.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := range attachments {
		ids = append(ids, upload(t, db, anna.ID, UploadTarget{Page: page.ID}, fmt.Sprintf("f%d.pdf", i), 4, sha(7000+i)).Attachment)
	}
	if _, err := db.pool.Exec(ctx, `INSERT INTO block_versions (page, block, body, author, at)
		SELECT $1, 'b' || i, CASE WHEN e = $4 AND i % 2 = 0 THEN 'text ' || repeat('x', 200)
			ELSE '![p](/api/pages/' || $1 || '/attachments/a' || i || ') ' || repeat('x', 200) || e END, $2,
			now() - interval '1 day' + e * interval '1 second'
		FROM generate_series(1, $3) i, generate_series(1, $4) e`, page.ID, anna.ID, attachments, edits); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, page.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{carl.ID, anna.ID} {
		start := time.Now()
		list, err := db.Attachments(ctx, page.ID, who)
		took := time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		start = time.Now()
		if _, err := db.GetAttachment(ctx, page.ID, ids[len(ids)-1], who); err != nil && who == anna.ID {
			t.Fatal(err)
		}
		one := time.Since(start)
		start = time.Now()
		names, err := db.SeenAttachmentNames(ctx, []string{page.ID}, who)
		search := time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d attachments, %d versions: list %d in %s, one in %s, search names %d in %s", who, attachments,
			attachments*edits, len(list), took, one, len(names[page.ID]), search)
	}
}
