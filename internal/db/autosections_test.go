// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

func refTitles(pages []PageRef) []string {
	var out []string
	for _, p := range pages {
		out = append(out, p.Title)
	}
	return out
}

// TestAutomaticSections: who links here, kept by a trigger for every way a block is written (and migration 049 for the
// blocks there were); the pages of a folder its overview does not lead to; the pages with tags below it. Attack: bob
// never learns of anna's private page that links to a shared one, nor of a page in the trash, nor of a page he may not
// read in the folder; a link to a page bob may not read tells him nothing.
func TestAutomaticSections(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	customer, _ := db.CreatePage(ctx, anna, "Customer Kiosk", team.ID)
	case1, _ := db.CreatePage(ctx, anna, "Case 1", team.ID)
	case2, _ := db.CreatePage(ctx, anna, "Case 2", team.ID)
	if _, err := db.SetPageKind(ctx, case1.ID, anna.ID, pagekind.Record); err != nil {
		t.Fatal(err)
	}
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	private, _ := db.CreatePage(ctx, anna, "Private note", mine.ID)
	for _, link := range []struct{ page, body string }{
		{case1.ID, "For [the customer](/o/" + customer.ID + ")."},
		{case2.ID, "See underdoc:" + customer.ID + "#b1 and https://wiki.example.org/o/" + customer.ID + "."},
		{private.ID, "About <underdoc:" + customer.ID + ">."},
	} {
		if _, err := db.AddBlock(ctx, link.page, anna.ID, "", link.body); err != nil {
			t.Fatal(err)
		}
	}
	if got := refTitles(must(db.LinksHere(ctx, customer.ID, anna.ID))); !slices.Equal(got, []string{"Case 1", "Case 2", "Private note"}) {
		t.Errorf("anna's links here: %v", got)
	}
	if got := must(db.LinksHere(ctx, customer.ID, bob.ID)); !slices.Equal(refTitles(got), []string{"Case 1", "Case 2"}) || got[0].Kind != pagekind.Record {
		t.Errorf("bob's links here: %+v", got)
	}
	// A block changed no longer links; a page in the trash is gone from the list.
	blocks := must(db.Blocks(ctx, case2.ID, anna.ID))
	if _, err := db.EditBlock(ctx, case2.ID, blocks[0].ID, anna.ID, "Nothing linked."); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteWays(ctx, case1.ID, anna.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := refTitles(must(db.LinksHere(ctx, customer.ID, anna.ID))); !slices.Equal(got, []string{"Private note"}) {
		t.Errorf("after the change and the trash: %v", got)
	}
	if _, err := db.LinksHere(ctx, private.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob asks who links to anna's private page: %v", err)
	}

	// An overview and its folder.
	folder, _ := db.CreateFolder(ctx, anna, "Projects", team.ID)
	overview, _ := db.CreatePage(ctx, anna, "Projects", folder.ID)
	if _, err := db.SetPageKind(ctx, overview.ID, anna.ID, pagekind.Overview); err != nil {
		t.Fatal(err)
	}
	linked, _ := db.CreatePage(ctx, anna, "Linked", folder.ID)
	embedded, _ := db.CreatePage(ctx, anna, "Embedded", folder.ID)
	loose, _ := db.CreatePage(ctx, anna, "Loose", folder.ID)
	hidden, _ := db.CreatePage(ctx, anna, "Hidden", folder.ID)
	sub, _ := db.CreateFolder(ctx, anna, "Sub", folder.ID)
	deep, _ := db.CreatePage(ctx, anna, "Deep", sub.ID)
	for _, p := range []struct {
		o    Object
		tags []string
	}{{loose, []string{"tower"}}, {deep, []string{"tower", "steel"}}, {hidden, []string{"tower"}}} {
		if _, err := db.SetTags(ctx, p.o.ID, anna.ID, p.tags); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.AddBlock(ctx, embedded.ID, anna.ID, "", "Text."); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(ctx, overview.ID, anna.ID, "", "[Linked](/o/"+linked.ID+")\n\n::embed{ref=\""+embedded.ID+"\"}"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, hidden.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, map[string]string{ActRead: Deny}, true); err != nil {
		t.Fatal(err)
	}
	if got := refTitles(must(db.NotLinkedFrom(ctx, overview.ID, anna.ID))); !slices.Equal(got, []string{"Loose", "Hidden"}) {
		t.Errorf("anna's pages the overview does not lead to: %v", got)
	}
	if got := refTitles(must(db.NotLinkedFrom(ctx, overview.ID, bob.ID))); !slices.Equal(got, []string{"Loose"}) {
		t.Errorf("bob's: %v", got)
	}
	if got := refTitles(must(db.TaggedBelow(ctx, overview.ID, bob.ID))); !slices.Equal(got, []string{"Deep", "Loose"}) {
		t.Errorf("bob's pages with tags below: %v", got)
	}
	if got := must(db.NotLinkedFrom(ctx, loose.ID, anna.ID)); got != nil {
		t.Errorf("a page that is no overview has none: %v", got)
	}
}

// TestLinksOfTheBlocksThereWere: migration 049 finds the links of the blocks written before it, in every tenant, so
// "links here" is complete from the first start; a page linking to itself is no link here.
func TestLinksOfTheBlocksThereWere(t *testing.T) {
	ctx := context.Background()
	url := pgtest.URL(t)
	conn, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, conn, 48); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `SELECT set_config('underdoc.tenant', 'main', false);
		INSERT INTO accounts (id, login, name, groups) VALUES ('u-anna', 'anna', 'Anna', '{}');
		INSERT INTO objects (id, kind, title, owner, parent, private, area, inherit) VALUES
			('ccccccccc1', 'collection', 'Team', 'u-anna', NULL, false, 'docs', true),
			('ccccccccc2', 'page', 'Customer', 'u-anna', 'ccccccccc1', false, 'docs', true),
			('ccccccccc3', 'page', 'Case', 'u-anna', 'ccccccccc1', false, 'docs', true);
		INSERT INTO blocks (page, id, position, body) VALUES
			('ccccccccc3', 'b1', 0, 'For [the customer](/o/ccccccccc2) and underdoc:ccccccccc2#b1.'),
			('ccccccccc2', 'b1', 0, 'This page: /o/ccccccccc2 and [nothing](https://example.com/x/o/ccccccccc3).');
		UPDATE objects SET next_block = 2 WHERE id IN ('ccccccccc2', 'ccccccccc3')`); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(ctx)
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	main := inMain()
	if got := refTitles(must(db.LinksHere(main, "ccccccccc2", "u-anna"))); !slices.Equal(got, []string{"Case"}) {
		t.Errorf("links to the customer: %v", got)
	}
	if got := must(db.LinksHere(main, "ccccccccc3", "u-anna")); len(got) != 0 {
		t.Errorf("a path of another site is no link: %v", refTitles(got))
	}
	// A page that links to itself keeps no link, neither from before nor when written again.
	if _, err := db.AddBlock(main, "ccccccccc2", "u-anna", "b1", "Again /o/ccccccccc2."); err != nil {
		t.Fatal(err)
	}
	var self int
	if err := db.pool.QueryRow(main, "SELECT count(*) FROM page_links WHERE page = target").Scan(&self); err != nil || self != 0 {
		t.Errorf("links of a page to itself: %d %v", self, err)
	}
}
