// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/folder"
	"github.com/Ollornog/UnderDoc/internal/library"
	"github.com/Ollornog/UnderDoc/internal/search"
)

// Without a search service the title search keeps to the filters of the results page (T-167): type, collection, author
// and the time of the last change, in the database before its limit, and in the folder.
func TestTheTitleSearchKeepsToTheFilters(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	ctx := inMain()
	anna := account.User{ID: "1", Login: "anna", Name: "Anna"}
	bert := account.User{ID: "2", Login: "bert", Name: "Bert"}
	for _, u := range []account.User{anna, bert} {
		if err := database.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	red, err := database.CreateCollection(ctx, anna, "Red", "")
	if err != nil {
		t.Fatal(err)
	}
	blue, err := database.CreateCollection(ctx, anna, "Blue pumps", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetGrant(ctx, red.ID, db.Actor{ID: anna.ID}, db.ToPerson, bert.ID, db.RoleEdit); err != nil {
		t.Fatal(err)
	}
	page, err := database.CreatePage(ctx, anna, "Pump of Anna", red.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := database.CreatePage(ctx, bert, "Pump of Bert", red.ID)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pump.md"), []byte("---\nid: pumpfolder\n---\n# Pump in the folder\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	folderStore := library.NewStore(folder.New(dir), slog.New(slog.DiscardHandler))
	if err := folderStore.Refresh(); err != nil {
		t.Fatal(err)
	}
	fallback := TitleFallback(database, folderStore)
	found := func(f search.Filters, limit int) []string {
		t.Helper()
		hits, err := fallback.Titles(ctx, "pump", anna.ID, f, limit)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, h := range hits {
			ids = append(ids, h.Object)
		}
		slices.Sort(ids)
		return ids
	}
	all := []string{blue.ID, page.ID, other.ID, "pumpfolder"}
	slices.Sort(all)
	sorted := func(ids ...string) []string { slices.Sort(ids); return ids }
	hour := time.Hour
	for _, c := range []struct {
		name string
		f    search.Filters
		want []string
	}{
		{"none", search.Filters{}, all},
		{"type page", search.Filters{Types: []string{search.TypePage}}, sorted(page.ID, other.ID, "pumpfolder")},
		{"type collection", search.Filters{Types: []string{db.KindCollection}}, sorted(blue.ID)},
		{"collection", search.Filters{Collections: []string{red.ID}}, sorted(page.ID, other.ID)},
		{"the folder", search.Filters{Collections: []string{library.FolderCollection}}, sorted("pumpfolder")},
		{"author", search.Filters{Authors: []string{bert.ID}}, sorted(other.ID)},
		{"from the past", search.Filters{From: time.Now().Add(-hour)}, all},
		{"from later", search.Filters{From: time.Now().Add(hour)}, nil},
		{"until earlier", search.Filters{To: time.Now().Add(-24 * hour)}, nil},
		{"until later", search.Filters{To: time.Now().Add(hour)}, all},
	} {
		if got := found(c.f, 20); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// What a filter leaves out takes no place of the limit: the newer pages of others come first in the order.
	if got := found(search.Filters{Authors: []string{anna.ID}, Types: []string{search.TypePage}}, 1); !slices.Equal(got, []string{page.ID}) {
		t.Errorf("limit 1 by author: %v, want %v", got, page.ID)
	}
}
