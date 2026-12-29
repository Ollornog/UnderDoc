// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// openChanges is what a person who checks sees of the open changes of agents on a page: per block whom the agent worked
// for, the mark, whether it was deleted and where it stood, when, the text before and now, and whether an agent made
// the block. Versions are left out, since a restore numbers them anew.
func openChanges(t *testing.T, database *db.DB, page, viewer string) []string {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	var out []string
	for _, c := range must[[]db.AIChange](t)(database.AIChanges(ctx, page, viewer)) {
		d := must[db.Diff](t)(database.ChangeOf(ctx, page, c.Block, viewer))
		out = append(out, fmt.Sprintf("%s by=%s wider=%v deleted=%v near=%v at=%s made=%v before=%q now=%q",
			c.Block, c.By, c.Wider, c.Deleted, c.Near, c.At.UTC().Format("2006-01-02T15:04:05.000"), c.Base == 0, d.Before, d.Now))
	}
	return out
}

// TestOpenChangesThroughBackup: the changes of agents nobody checked yet go through UnderDoc's own backup (T-122): an
// agent's change of a person's text, a block an agent made after reading narrower content, a block an agent deleted,
// and the hints a copy keeps for whom the agent worked. After the restore each shows the same text before and now, so
// base and head name the right versions although the restore numbers them anew, and taking the change back brings the
// person's text again. The text of the agent is still written by others.
func TestOpenChangesThroughBackup(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	root := historyWiki(t)
	read, err := ReadWiki(os.DirFS(root), historyOptions(root))
	if err != nil {
		t.Fatal(err)
	}
	first := open(t)
	carl := account.User{ID: "u-carl", Login: "carl", Name: "Carl"}
	if err := first.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	done, err := first.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.SetEntries(ctx, done.Top.ID, db.Actor{ID: anna.ID}, db.ToPerson, carl.ID, map[string]string{db.ActRead: db.Allow, db.ActWrite: db.Allow}, true); err != nil {
		t.Fatal(err)
	}
	pageA := ""
	for at, o := range objectsByPlace(t, first) {
		if strings.HasSuffix(at, "/A") {
			pageA = o.ID
		}
	}
	blocks := must[[]db.Block](t)(first.Blocks(ctx, pageA, anna.ID))
	if len(blocks) < 2 {
		t.Fatalf("blocks of A: %+v", blocks)
	}
	agent := account.With(ctx, account.User{ID: carl.ID, Login: carl.Login, AuthKind: account.AuthOAuth})
	if _, err := first.EditBlock(agent, pageA, blocks[0].ID, carl.ID, "the agent of carl wrote this"); err != nil {
		t.Fatal(err)
	}
	if _, err := first.AddBlock(db.WithWider(agent), pageA, carl.ID, blocks[0].ID, "made by the agent after reading more"); err != nil {
		t.Fatal(err)
	}
	if err := first.DeleteBlock(agent, pageA, blocks[1].ID, carl.ID); err != nil {
		t.Fatal(err)
	}
	// anna copies the page: the copy keeps the hints, for carl.
	person := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, AuthKind: account.AuthSession})
	copied, err := first.Copy(person, pageA, anna.ID, done.Top.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	before := map[string][]string{"A": openChanges(t, first, pageA, anna.ID), "copy": openChanges(t, first, copied.ID, anna.ID)}
	if len(before["A"]) != 3 || len(before["copy"]) != 2 {
		t.Fatalf("open changes before the backup:\n%s", strings.Join(slices.Concat(before["A"], before["copy"]), "\n"))
	}
	files := backupFS(t, first, true)
	second := open(t)
	if err := second.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(ctx, second, files, "anna"); err != nil {
		t.Fatal(err)
	}
	places := objectsByPlace(t, second)
	newA, newCopy := "", ""
	for at, o := range places {
		switch {
		case strings.HasSuffix(at, "/A"):
			newA = o.ID
		case o.ID == copied.ID:
			newCopy = o.ID
		}
	}
	if newA == "" || newCopy == "" {
		t.Fatalf("after the restore %v", slices.Collect(maps.Keys(places)))
	}
	after := map[string][]string{"A": openChanges(t, second, newA, anna.ID), "copy": openChanges(t, second, newCopy, anna.ID)}
	for _, page := range []string{"A", "copy"} {
		if !slices.Equal(after[page], before[page]) {
			t.Errorf("open changes of %s after the restore\n%s\nbefore\n%s", page, strings.Join(after[page], "\n"), strings.Join(before[page], "\n"))
		}
	}
	// Restored beside itself, every version gets another number: the changes still show the same.
	again, err := Restore(ctx, first, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	for page, id := range map[string]string{"A": again.Renamed[pageA], "copy": again.Renamed[copied.ID]} {
		if got := openChanges(t, first, id, anna.ID); id == "" || !slices.Equal(got, before[page]) {
			t.Errorf("open changes of %s restored beside itself\n%s\nbefore\n%s", page, strings.Join(got, "\n"), strings.Join(before[page], "\n"))
		}
	}
	// Where carl has no account, the agent worked for "carl (imported)", never for whoever restores.
	third := open(t)
	if _, err := Restore(ctx, third, files, "anna"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{newA, newCopy} {
		got := openChanges(t, third, id, anna.ID)
		if len(got) == 0 || slices.ContainsFunc(got, func(c string) bool { return !strings.Contains(c, " by=carl (imported) ") }) {
			t.Errorf("open changes without carl:\n%s", strings.Join(got, "\n"))
		}
	}
	// A head whose text cannot be a block is left out of the history: the hint stays on the newest text of its block,
	// against the text before it, and the restore says so.
	broken := maps.Clone(files)
	var history map[string][]historyVersion
	if err := json.Unmarshal(files["Team/"+HistoryFile].Data, &history); err != nil {
		t.Fatal(err)
	}
	// And a base that names a version of another block is no base of this one: the hint falls back the same way.
	other := slices.IndexFunc(history[pageA], func(v historyVersion) bool { return v.Block == blocks[0].ID })
	// And a base that is the head itself is no version before it.
	for i, v := range history[copied.ID] {
		if v.Open != nil && v.Block == blocks[0].ID {
			history[copied.ID][i].Open.Base = &i
		}
	}
	for i, v := range history[pageA] {
		if v.Open != nil && v.Block == blocks[0].ID {
			bad := "the agent of carl wrote this\x00"
			history[pageA][i].Body = &bad
		}
		if v.Open != nil && v.Block == blocks[1].ID && other >= 0 && other < i {
			history[pageA][i].Open.Base = &other
		}
	}
	data, err := json.Marshal(history)
	if err != nil {
		t.Fatal(err)
	}
	broken["Team/"+HistoryFile] = &fstest.MapFile{Data: data}
	fourth := open(t)
	if err := fourth.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	got, err := Restore(ctx, fourth, broken, "anna")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"A: the open change of an agent of block " + blocks[0].ID + " ", "A: the open change of an agent of block " + blocks[1].ID + " ",
		copied.Title + ": the open change of an agent of block " + blocks[0].ID + " "} {
		if !slices.ContainsFunc(got.Skipped, func(s string) bool { return strings.Contains(s, b) }) {
			t.Errorf("%q not in %q", b, got.Skipped)
		}
	}
	if got := openChanges(t, fourth, newA, anna.ID); len(got) != 3 || !strings.HasPrefix(got[0], blocks[0].ID+" by=Carl ") ||
		!strings.HasSuffix(got[0], `made=false before="first!" now="the agent of carl wrote this"`) ||
		!strings.HasSuffix(got[2], "made=false before=\"## Part\\n\\ntwo\" now=\"\"") {
		t.Errorf("open changes with a broken head:\n%s", strings.Join(got, "\n"))
	}
	// The text of carl's agent is still carl's.
	if authors := must[[]db.BlockAuthor](t)(second.BlockAuthors(ctx, newA)); !slices.ContainsFunc(authors, func(a db.BlockAuthor) bool {
		return a.Account == carl.ID && a.Block == blocks[0].ID
	}) {
		t.Errorf("the authors after the restore: %+v", authors)
	}
	// Taking the change back brings the text that stood before it.
	d := must[db.Diff](t)(second.ChangeOf(ctx, newA, blocks[0].ID, anna.ID))
	if err := second.TakeBack(person, newA, blocks[0].ID, anna.ID, d.Head, nil); err != nil {
		t.Fatal(err)
	}
	for _, b := range must[[]db.Block](t)(second.Blocks(ctx, newA, anna.ID)) {
		if b.ID == blocks[0].ID && b.Body != blocks[0].Body {
			t.Errorf("taken back to %q, want %q", b.Body, blocks[0].Body)
		}
	}
}
