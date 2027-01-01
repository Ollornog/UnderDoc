// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestLinksFromAPage: what a page links to, by title, only as far as its reader reads it (T-204). Bob never learns of
// Anna's private page a shared one links to, nor of a page in the trash; another tenant reads nothing.
func TestLinksFromAPage(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Overview", team.ID)
	shared, _ := db.CreatePage(ctx, anna, "Shared", team.ID)
	gone, _ := db.CreatePage(ctx, anna, "Gone", team.ID)
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	private, _ := db.CreatePage(ctx, anna, "Private", mine.ID)
	body := "[a](/o/" + shared.ID + ") [b](/o/" + private.ID + ") [c](/o/" + gone.ID + ") [d](/o/0000000000) [e](/o/" + page.ID + ")"
	if _, err := db.AddBlock(ctx, page.ID, anna.ID, "", body); err != nil {
		t.Fatal(err)
	}
	titles := func(viewer string, in context.Context) []string {
		t.Helper()
		got, err := db.LinksFrom(in, page.ID, viewer)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, l := range got {
			out = append(out, l.Title)
		}
		return out
	}
	if got := titles(anna.ID, ctx); !slices.Equal(got, []string{"Gone", "Private", "Shared"}) {
		t.Errorf("Anna's links: %v", got)
	}
	if err := db.DeleteWays(ctx, gone.ID, anna.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := titles(bob.ID, ctx); !slices.Equal(got, []string{"Shared"}) {
		t.Errorf("Bob's links: %v", got)
	}
	if _, err := db.LinksFrom(ctx, private.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Bob asks what Anna's private page links to: %v", err)
	}
	if _, err := db.LinksFrom(tenant.With(context.Background(), "acme"), page.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another tenant asks: %v", err)
	}
}
