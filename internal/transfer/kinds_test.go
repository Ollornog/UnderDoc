// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestTheBackupCarriesObjectsOfModules: the backup of the instance carries an object of a kind of a module with its
// kind, title, description and tags, and the import brings it back where the binary knows the kind; where it does not,
// the import stops and names it, and nothing is brought in (ADR-38).
func TestTheBackupCarriesObjectsOfModules(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	if err := db.AddKinds("backup-card"); err != nil {
		t.Fatal(err)
	}
	first := open(t)
	team := shared(t, first, anna, "Team")
	card := must[db.Object](t)(first.CreateObject(ctx, anna, "backup-card", "A card", team.ID))
	if _, err := first.SetTags(ctx, card.ID, anna.ID, []string{"red"}); err != nil {
		t.Fatal(err)
	}
	files := exportAll(t, first)
	found := false
	for _, f := range files {
		found = found || bytes.Contains(f.Data, []byte("kind: backup-card"))
	}
	if !found {
		t.Fatal("the export names the kind of the card")
	}

	second := open(t)
	done := importDir(t, second, files, "Team", "anna")
	tree, err := second.Subtree(ctx, done.Top.ID, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Kids) != 1 || tree.Kids[0].Kind != "backup-card" || tree.Kids[0].Title != "A card" || len(tree.Kids[0].Tags) != 1 {
		t.Fatalf("the card is back as a card: %+v", tree.Kids)
	}

	gone := fstest.MapFS{}
	for name, f := range files {
		gone[name] = &fstest.MapFile{Data: bytes.ReplaceAll(f.Data, []byte("kind: backup-card"), []byte("kind: backup-gone"))}
	}
	third := open(t)
	sub, _ := fsSub(gone, "Team")
	read, _, err := Read(sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := third.Import(ctx, "anna", read.Title, read); !errors.Is(err, db.ErrUnknownKind) {
		t.Fatalf("a kind no module knows stops the import: %v", err)
	}
	if all, _, err := third.Everything(ctx); err != nil || len(all) != 0 {
		t.Errorf("nothing was brought in: %d %v", len(all), err)
	}
}
