// SPDX-License-Identifier: MIT

package db

import (
	"testing"
	"time"
)

// A tree that comes into a place brings no history of its pages (T-109, T-111): no version with a name and a day the
// file claims, only that of the text by whoever imports.
func TestAnImportIntoAPlaceBringsNoHistory(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	old := "old"
	tree := &Node{Kids: []*Node{{
		Object: Object{Kind: KindPage, Title: "P"}, Blocks: []Block{{ID: "b1", Body: "new"}},
		History: []BlockVersion{{Block: "b1", Body: &old, OriginAuthor: "Someone", At: time.Now().Add(-time.Hour)}},
	}}}
	done, err := db.ImportAll(ctx, "", ImportSet{Tops: []Top{{Title: "In", Node: tree}}, Into: team.ID, Viewer: anna.ID})
	if err != nil {
		t.Fatal(err)
	}
	pages, _ := db.Children(ctx, done.Top.ID, anna.ID)
	if len(pages) != 1 || done.Versions != 0 {
		t.Fatalf("imported %+v: %+v", done, pages)
	}
	if versions, _ := db.Versions(ctx, pages[0].ID, anna.ID, 10); len(versions) != 1 || versions[0].Author != anna.Name {
		t.Errorf("the history: %+v", versions)
	}
}
