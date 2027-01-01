// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestQueryPages: a query of pages lists the pages below a space, folder or page, or below every space the viewer reads
// that is not archived, with their fields, by title, each decided for the viewer (T-196, ADR-47). Attack: bob never gets
// a page he may not read, not in a folder he reads, not in a space of anna's own, not in the trash, not as the count of
// more; the title of a folder he may not read stays empty; a place he may not read is not found, the same as none; an
// agent where Agents may not read, and one its person lets read nothing, gets nothing; another tenant gets nothing.
func TestQueryPages(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	other, _ := db.createShared(ctx, anna, "Other")
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	old, _ := db.createShared(ctx, anna, "Old")
	work, _ := db.CreateFolder(ctx, anna, "Work", team.ID)
	closed, _ := db.CreateFolder(ctx, anna, "Closed", team.ID)
	page := func(parent, title string, f Fields) Object {
		t.Helper()
		p, err := db.CreatePage(ctx, anna, title, parent)
		if err != nil {
			t.Fatal(err)
		}
		if !f.Empty() {
			if _, err := db.SetPageFields(ctx, p.ID, anna.ID, f); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	rebuild := page(work.ID, "Rebuild", Fields{Owner: "AB", Progress: "half", NextStep: "Order the parts", Status: "open"})
	page(work.ID, "Backup", Fields{Owner: "CD", Status: "done"})
	secret := page(work.ID, "Secret", Fields{Owner: "AB", Status: "open"})
	page(rebuild.ID, "Below the rebuild", Fields{Owner: "EF"})
	page(closed.ID, "In the closed folder", Fields{Owner: "AB"})
	page(team.ID, "Start", Fields{})
	page(other.ID, "Elsewhere", Fields{Owner: "GH"})
	page(mine.ID, "Private", Fields{Owner: "AB"})
	page(old.ID, "Archived", Fields{Owner: "AB"})
	gone := page(work.ID, "Gone", Fields{Owner: "AB"})
	if err := db.DeleteWays(ctx, gone.ID, anna.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.SetArchived(asPerson(anna), old.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	// Bob may not read the secret page in a folder he reads, nor the closed folder.
	if err := db.SetEntries(ctx, secret.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, closed.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	query := func(ctx context.Context, place, viewer string) []string {
		t.Helper()
		rows, more, err := db.QueryPages(ctx, place, viewer)
		if err != nil || more {
			t.Fatalf("query %s for %s: %v %v", place, viewer, more, err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.SpaceTitle+"/"+r.FolderTitle+"/"+r.Title)
		}
		return out
	}
	if got := query(ctx, team.ID, anna.ID); !slices.Equal(got, []string{"Team/Work/Backup", "Team/Rebuild/Below the rebuild", "Team/Closed/In the closed folder",
		"Team/Work/Rebuild", "Team/Work/Secret", "Team/Team/Start"}) {
		t.Errorf("anna's team: %v", got)
	}
	if got := query(ctx, team.ID, bob.ID); !slices.Equal(got, []string{"Team/Work/Backup", "Team/Rebuild/Below the rebuild", "Team/Work/Rebuild", "Team/Team/Start"}) {
		t.Errorf("bob's team: %v", got)
	}
	if got := query(ctx, work.ID, bob.ID); !slices.Equal(got, []string{"Team/Work/Backup", "Team/Rebuild/Below the rebuild", "Team/Work/Rebuild"}) {
		t.Errorf("bob's folder: %v", got)
	}
	if got := query(ctx, rebuild.ID, bob.ID); !slices.Equal(got, []string{"Team/Rebuild/Below the rebuild"}) {
		t.Errorf("below a page: %v", got)
	}
	// Every space: anna's own too, the archived one not; bob's without anna's own.
	if got := query(ctx, AllSpaces, anna.ID); len(got) != 8 || !slices.Contains(got, "Mine/Mine/Private") || slices.Contains(got, "Old/Old/Archived") {
		t.Errorf("anna's spaces: %v", got)
	}
	if got := query(ctx, AllSpaces, bob.ID); !slices.Equal(got, []string{"Team/Work/Backup", "Team/Rebuild/Below the rebuild", "Other/Other/Elsewhere", "Team/Work/Rebuild", "Team/Team/Start"}) {
		t.Errorf("bob's spaces: %v", got)
	}
	// The fields of a row, and its cells as a data block reads them.
	rows, _, _ := db.QueryPages(ctx, work.ID, bob.ID)
	if r := rows[2]; r.ID != rebuild.ID || r.Cell("Owner") != "AB" || r.Cell("next step") != "Order the parts" || r.Cell("PROGRESS") != "half" ||
		r.Cell("folder") != "Work" || r.Cell("space") != "Team" || r.Cell("changed") == "" || r.Cell("plus") != "" || r.Cell("nothing") != "" {
		t.Errorf("a row: %+v", r)
	}
	// A place bob may not read is not found, the same as none; a page in it neither tells it exists.
	for name, place := range map[string]string{"the closed folder": closed.ID, "anna's own": mine.ID, "none": "zzzzzzzzzz", "the secret page": secret.ID} {
		if _, _, err := db.QueryPages(ctx, place, bob.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// An agent where Agents may not read: nothing of Team, the other space still.
	if err := db.SetEntries(ctx, team.ID, Actor{ID: anna.ID}, ToAgents, "", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if got := query(asAgent(bob), AllSpaces, bob.ID); !slices.Equal(got, []string{"Other/Other/Elsewhere"}) {
		t.Errorf("bob's agent where Agents may not read: %v", got)
	}
	if _, _, err := db.QueryPages(asAgent(bob), work.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob's agent asks for a folder Agents may not read: %v", err)
	}
	if got := query(asPerson(bob), AllSpaces, bob.ID); len(got) != 5 {
		t.Errorf("bob himself: %v", got)
	}
	// An agent its person lets read nothing.
	if err := db.SetAgentLimit(asPerson(bob), bob.ID, []string{}); err != nil {
		t.Fatal(err)
	}
	if got := query(asAgent(bob), AllSpaces, bob.ID); len(got) != 0 {
		t.Errorf("an agent that may read nothing: %v", got)
	}
	// Another tenant sees none of these.
	acme := tenant.With(context.Background(), "acme")
	if got := query(acme, AllSpaces, anna.ID); len(got) != 0 {
		t.Errorf("another tenant: %v", got)
	}
	if _, _, err := db.QueryPages(acme, team.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another tenant asks for Team: %v", err)
	}
}

// TestQueryPagesHiddenFolder: a page bob reads in a folder he does not read is a row with no folder: the rights of the
// titles of folders and spaces are decided for the viewer too, not taken from the page (B-51).
func TestQueryPagesHiddenFolder(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	closed, _ := db.CreateFolder(ctx, anna, "Closed", team.ID)
	page, err := db.CreatePage(ctx, anna, "Granted", closed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, closed.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, page.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	rows, _, err := db.QueryPages(ctx, AllSpaces, bob.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("bob's spaces: %v %+v", err, rows)
	}
	if r := rows[0]; r.ID != page.ID || r.FolderTitle != "" || r.SpaceTitle != "Team" {
		t.Errorf("the row: %+v", r)
	}
}

// TestQueryPagesByShareLink: a reader whose only way to a page is a share link they opened gets it in a query, and loses
// it when the link expires (B-51).
func TestQueryPagesByShareLink(t *testing.T) {
	db, ctx := setup(t)
	closed, err := db.CreateCollection(ctx, anna, "Closed", "")
	if err != nil {
		t.Fatal(err)
	}
	folder, _ := db.CreateFolder(ctx, anna, "Lent", closed.ID)
	page, err := db.CreatePage(ctx, anna, "Inside", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	link := "s000000001"
	setupSQL(t, db, ctx, "INSERT INTO share_links (id, object, token, mode, created_by) VALUES ($1, $2, sha256(convert_to($1, 'UTF8')), 'comment', $3)", link, folder.ID, anna.ID)
	listed := func(want int, state string) {
		t.Helper()
		rows, _, err := db.QueryPages(asPerson(bob), AllSpaces, bob.ID)
		if err != nil || len(rows) != want || want == 1 && rows[0].ID != page.ID {
			t.Errorf("%s: %v %+v", state, err, rows)
		}
	}
	listed(0, "the link not opened")
	setupSQL(t, db, ctx, "INSERT INTO share_link_users (link, account) VALUES ($1, $2)", link, bob.ID)
	listed(1, "the link opened")
	setupSQL(t, db, ctx, "UPDATE share_links SET expires = now() - interval '1 day' WHERE id = $1", link)
	listed(0, "the link expired")
}

// TestQueryPagesMore: a query looks at the first MaxPageQuery pages by title the viewer reads and says there are more;
// pages the viewer may not read count for nothing, also not for more.
func TestQueryPagesMore(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	for i := range MaxPageQuery {
		if _, err := db.CreatePage(ctx, anna, fmt.Sprintf("P %05d", i+1), team.ID); err != nil {
			t.Fatal(err)
		}
	}
	rows, more, err := db.QueryPages(ctx, team.ID, bob.ID)
	if err != nil || more || len(rows) != MaxPageQuery {
		t.Fatalf("exactly the most: %d %v %v", len(rows), more, err)
	}
	hidden, _ := db.CreatePage(ctx, anna, "Z hidden", team.ID)
	if err := db.SetEntries(ctx, hidden.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, entries(ActRead, Deny), false); err != nil {
		t.Fatal(err)
	}
	if _, more, _ := db.QueryPages(ctx, team.ID, bob.ID); more {
		t.Error("a page bob may not read counts as more")
	}
	start := time.Now()
	if rows, more, _ := db.QueryPages(ctx, team.ID, anna.ID); !more || len(rows) != MaxPageQuery || rows[0].Title != "P 00001" {
		t.Errorf("one more for anna: %d %v", len(rows), more)
	}
	// What one showing costs at the limit (ADR-47); measured, not checked.
	t.Logf("a query of %d pages took %v", MaxPageQuery+2, time.Since(start))
}
