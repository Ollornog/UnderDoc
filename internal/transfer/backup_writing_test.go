// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"io/fs"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestWritingThroughAnExport (T-187): the export writes who writes a place into its .underdoc.yaml, and an import sets
// it again; a folder exported alone carries the mode it holds from above.
func TestWritingThroughAnExport(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	person := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, Name: anna.Name, AuthKind: account.AuthSession})
	space := must[db.Object](t)(first.CreateCollection(ctx, anna, "Team", ""))
	humans := must[db.Object](t)(first.CreateFolder(person, anna, "Humans", space.ID))
	bots := must[db.Object](t)(first.CreatePageOf(person, anna, "Bots", humans.ID, "", pagekind.HowTo))
	if err := first.SetWriting(person, humans.ID, db.Actor{ID: anna.ID}, db.WritingPeople); err != nil {
		t.Fatal(err)
	}
	if err := first.SetWriting(person, bots.ID, db.Actor{ID: anna.ID}, db.WritingAgents); err != nil {
		t.Fatal(err)
	}
	tree := must[*db.Node](t)(first.Subtree(ctx, space.ID, anna.ID))
	files := fstest.MapFS{}
	if _, err := Write(Tree{Shared: []*db.Node{tree}}, func(name string, data []byte) error {
		files[name] = &fstest.MapFile{Data: data}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	dir := ""
	for name, f := range files {
		if path.Base(name) == MetaFile && strings.Contains(string(f.Data), "id: "+humans.ID) {
			if !strings.Contains(string(f.Data), "writing: people") {
				t.Errorf("the meta of the folder:\n%s", f.Data)
			}
		}
		if path.Base(name) == MetaFile && strings.Contains(string(f.Data), "id: "+space.ID) {
			dir = path.Dir(name)
		}
	}
	if alone := must[*db.Node](t)(first.Subtree(ctx, bots.ID, anna.ID)); alone.Writing != db.WritingAgents {
		t.Errorf("a page exported alone carries its mode: %q", alone.Writing)
	}
	sub, err := fs.Sub(files, dir)
	if err != nil {
		t.Fatal(err)
	}
	read, _, err := Read(sub)
	if err != nil {
		t.Fatal(err)
	}
	second := open(t)
	done, err := second.Import(ctx, "anna", read.Title, read)
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]string{}
	for _, id := range []string{humans.ID, bots.ID} {
		to := id
		if renamed, ok := done.Renamed[id]; ok {
			to = renamed
		}
		s := must[db.WritingState](t)(second.WritingStateOf(person, to, anna.ID))
		modes[id] = s.Here
	}
	if modes[humans.ID] != db.WritingPeople || modes[bots.ID] != db.WritingAgents {
		t.Errorf("the import sets who writes again: %v (top %s)", modes, done.Top.ID)
	}
}
