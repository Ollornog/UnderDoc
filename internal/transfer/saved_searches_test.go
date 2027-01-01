// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// savedBy returns the saved searches a person reads by their titles, with their queries.
func savedBy(t *testing.T, database *db.DB, u account.User) map[string]db.SavedSearch {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	objects, err := database.ObjectsOfKind(ctx, db.KindSearch, u.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]db.SavedSearch{}
	for _, o := range objects {
		s, err := database.SavedSearchOf(ctx, o.ID, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		out[o.Title] = s
	}
	return out
}

// Saved searches go through UnderDoc's own backup with their queries, in a collection and in private notes alike, also
// where the restore gives their objects new IDs: the collection of a filter is then the one restored, the author of a
// filter the account of the same login there (T-207). The zip of the web carries no query, and a query the search does
// not take does not come in.
func TestSavedSearchesThroughBackup(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	if err := db.AddKinds(db.KindSearch); err != nil {
		t.Fatal(err)
	}
	first := open(t)
	team := shared(t, first, anna, "Team")
	inTeam := db.SavedQuery{Text: "runbook", Strategy: db.StrategyExact, Collection: team.ID, Author: bob.ID, From: "2026-01-01",
		To: "2026-12-31", Type: "page", Tags: []string{"net", "ops"}, Check: true, Archive: true}
	s := must[db.SavedSearch](t)(first.CreateSavedSearch(ctx, anna, team.ID, "Runbooks", inTeam))
	var notes db.Object
	mine, _ := first.Collections(ctx, anna.ID)
	for _, o := range mine {
		if o.Private && o.Owner == anna.ID {
			notes = o
		}
	}
	if notes.ID == "" {
		t.Fatal("anna has no private notes")
	}
	must[db.SavedSearch](t)(first.CreateSavedSearch(ctx, anna, notes.ID, "Mine", db.SavedQuery{Text: "todo", Strategy: db.StrategyMeaning}))
	before := savedBy(t, first, anna)
	if len(before) != 2 || before["Runbooks"].Query.Collection != team.ID {
		t.Fatalf("before: %+v", before)
	}
	if zip := backupFS(t, first, false); zip["Team/"+SavedSearchesFile] != nil {
		t.Fatal("the web zip carries the queries")
	}
	files := backupFS(t, first, true)
	if files["Team/"+SavedSearchesFile] == nil {
		t.Fatal("the backup carries no queries")
	}
	if !strings.Contains(string(files["Team/"+SavedSearchesFile].Data), `"authorLogin":"bob"`) {
		t.Fatal("the backup names the author only by the ID of this database")
	}

	// A database where bob has another ID: the filter follows his login.
	second, err := db.Open(ctx, pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)
	bobThere := account.User{ID: "u-bob-elsewhere", Login: "bob", Name: "Bob"}
	for _, u := range []account.User{anna, bobThere} {
		if err := second.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	for round := range 2 {
		// The second restore finds the IDs taken by the first and gives the objects new ones.
		restored, err := Restore(ctx, second, files, "anna")
		if err != nil {
			t.Fatal(err)
		}
		if round == 1 && len(restored.Renamed) == 0 {
			t.Fatal("the second restore renamed nothing")
		}
		objects, _ := second.ObjectsOfKind(ctx, db.KindSearch, anna.ID, 100)
		if len(objects) != 2*(round+1) {
			t.Fatalf("round %d: %d saved searches", round, len(objects))
		}
		for _, o := range objects {
			got, err := second.SavedSearchOf(ctx, o.ID, anna.ID)
			if err != nil {
				t.Fatal(err)
			}
			want := before[o.Title].Query
			if o.Title == "Runbooks" {
				// The collection of its filter is the team it was restored into, the author bob as he is here.
				want.Collection, want.Author = o.Parent, bobThere.ID
			}
			if !sameQuery(got.Query, want) {
				t.Errorf("round %d, %s: %+v; want %+v", round, o.Title, got.Query, want)
			}
		}
	}

	// A query the search does not take stays out, and the saved search comes with the empty one.
	var found map[string]db.SavedSearchOut
	if err := json.Unmarshal(files["Team/"+SavedSearchesFile].Data, &found); err != nil || len(found) != 1 {
		t.Fatalf("%v, %v", found, err)
	}
	bad := found[s.ID]
	bad.Query.Strategy = "guess"
	found[s.ID] = bad
	files["Team/"+SavedSearchesFile].Data, _ = json.Marshal(found)
	third := open(t)
	restored, err := Restore(ctx, third, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if got := savedBy(t, third, anna); got["Runbooks"].Query.Text != "" || got["Mine"].Query.Text != "todo" {
		t.Fatalf("%+v", got)
	}
	if said := strings.Join(append(restored.Skipped, restored.Warnings...), "\n"); !strings.Contains(said, "Runbooks: its query was left out") {
		t.Fatalf("not named: %q", said)
	}
}

func sameQuery(a, b db.SavedQuery) bool {
	return a.Text == b.Text && a.Strategy == b.Strategy && slices.Equal(a.Tags, b.Tags) && a.From == b.From && a.To == b.To &&
		a.Type == b.Type && a.Collection == b.Collection && a.Author == b.Author && a.Check == b.Check && a.Archive == b.Archive
}
