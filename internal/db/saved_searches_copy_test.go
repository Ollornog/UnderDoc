// SPDX-License-Identifier: MIT

package db

import (
	"reflect"
	"testing"
)

// TestACopyOfASavedSearchKeepsItsQuery (T-207): Duplicate in the tree copies a saved search with its query, also as
// the child of a copied folder; the copy is its own, a change to it leaves the original as it was.
func TestACopyOfASavedSearchKeepsItsQuery(t *testing.T) {
	if err := AddKinds(KindSearch); err != nil {
		t.Fatal(err)
	}
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	folder, err := db.CreateFolder(ctx, anna, "Searches", team.ID)
	if err != nil {
		t.Fatal(err)
	}
	q := SavedQuery{Text: "runbook", Strategy: StrategyExact, Type: "page", From: "2026-01-01", Tags: []string{"ops"}, Archive: true}
	saved, err := db.CreateSavedSearch(ctx, anna, folder.ID, "Runbooks", q)
	if err != nil {
		t.Fatal(err)
	}
	want := saved.Query
	made, err := db.Copy(ctx, saved.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := db.SavedSearchOf(ctx, made.ID, bob.ID); err != nil || !reflect.DeepEqual(got.Query, want) {
		t.Errorf("the copy: %+v %v, want %+v", got.Query, err, want)
	}
	again, err := db.Copy(ctx, folder.ID, bob.ID, team.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	kids, _ := db.Children(ctx, again.ID, bob.ID)
	if len(kids) != 1 {
		t.Fatalf("the saved search is copied with its folder: %+v", kids)
	}
	if got, err := db.SavedSearchOf(ctx, kids[0].ID, bob.ID); err != nil || !reflect.DeepEqual(got.Query, want) {
		t.Errorf("the copy in the copied folder: %+v %v", got.Query, err)
	}
	if _, err := db.SetSavedQuery(ctx, made.ID, bob.ID, SavedQuery{Text: "changed"}); err != nil {
		t.Fatal(err)
	}
	if got, err := db.SavedSearchOf(ctx, saved.ID, anna.ID); err != nil || !reflect.DeepEqual(got.Query, want) {
		t.Errorf("the original after the copy changed: %+v %v", got.Query, err)
	}
}
