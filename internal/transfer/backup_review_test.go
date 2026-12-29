// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// reviewCorpus is the wiki of historyWiki in a database, its space reviewed by anna, with what bob's agent proposed
// there: a new text of a block, a new block, a title, a new page linking page Q; and a block anna changed after the
// agent proposed it, so that proposal is stale.
func reviewCorpus(t *testing.T) (database *db.DB, top, pageA, pageQ string, inBrowser context.Context) {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	root := historyWiki(t)
	read, err := ReadWiki(os.DirFS(root), historyOptions(root))
	if err != nil {
		t.Fatal(err)
	}
	database = open(t)
	done, err := database.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	top = done.Top.ID
	for at, o := range objectsByPlace(t, database) {
		switch {
		case strings.HasSuffix(at, "/A"):
			pageA = o.ID
		case strings.HasSuffix(at, "/Q"):
			pageQ = o.ID
		}
	}
	if err := database.SetEntries(ctx, top, db.Actor{ID: anna.ID}, db.ToPerson, bob.ID, map[string]string{db.ActRead: db.Allow, db.ActWrite: db.Allow, db.ActCreate: db.Allow}, true); err != nil {
		t.Fatal(err)
	}
	inBrowser = account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, Name: anna.Name, AuthKind: account.AuthSession})
	if err := database.SetReviewed(inBrowser, top, db.Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	agentUser := account.User{ID: bob.ID, Login: bob.Login, Name: bob.Name, AuthKind: account.AuthOAuth}
	agent := account.With(ctx, agentUser)
	blocks := must[[]db.Block](t)(database.Blocks(ctx, pageA, anna.ID))
	proposed := func(what string, err error) {
		t.Helper()
		if !db.IsProposed(err) {
			t.Fatalf("%s does not wait as a proposal: %v", what, err)
		}
	}
	_, err = database.EditBlock(agent, pageA, blocks[0].ID, bob.ID, "the agent of bob proposes this")
	proposed("a new text", err)
	_, err = database.EditBlock(agent, pageA, blocks[1].ID, bob.ID, "proposed with [Q](/o/"+pageQ+"), then anna changed it")
	proposed("a second text", err)
	_, err = database.AddBlock(db.WithWider(agent), pageA, bob.ID, blocks[0].ID, "a new block of the agent")
	proposed("a new block", err)
	_, err = database.Rename(agent, pageA, bob.ID, "A, renamed by the agent")
	proposed("a title", err)
	_, _, err = database.CreatePageWithBlocks(agent, agentUser, "By the agent", top, "how-to", []db.Block{{Body: "see [Q](/o/" + pageQ + ")"}})
	proposed("a new page", err)
	if _, err := database.EditBlock(inBrowser, pageA, blocks[1].ID, anna.ID, "anna changed it after"); err != nil {
		t.Fatal(err)
	}
	return database, top, pageA, pageQ, inBrowser
}

// proposalsOf is what whoever reviews sees of the proposals on an object, without their IDs and versions, which a
// restore gives anew, and with the IDs of objects in their text replaced by renamed.
func proposalsOf(t *testing.T, database *db.DB, object string, renamed map[string]string) []string {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	var out []string
	for _, p := range must[[]db.Proposal](t)(database.Proposals(ctx, object, anna.ID)) {
		text := fmt.Sprintf("%s %s body=%q deleted=%v new=%v now=%q stale=%v value=%q current=%q by=%s wider=%v at=%s",
			p.Op, p.Block, p.Body, p.Deleted, p.New, p.Now, p.Stale, p.Value, p.Current, p.By, p.Wider, p.At.UTC().Format("15:04:05.000"))
		if p.Page != nil {
			text += fmt.Sprintf(" page=%s/%s/%v", p.Page.Title, p.Page.Kind, p.Page.Blocks)
		}
		for old, now := range renamed {
			text = strings.ReplaceAll(text, now, old)
		}
		out = append(out, text)
	}
	return out
}

// TestRestoreKeepsReviewedPlacesAndProposals (T-122, review of T-35): a reviewed space and what agents proposed there go
// through UnderDoc's own backup. After the restore the place is reviewed, so an agent's new page waits again; each
// proposal shows the same, stale where it was stale, since its version became the one it is here; a proposal accepted
// after the restore writes its text; links in a proposed page follow the new IDs of a restore beside itself.
func TestRestoreKeepsReviewedPlacesAndProposals(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first, top, pageA, pageQ, _ := reviewCorpus(t)
	before := map[string][]string{"A": proposalsOf(t, first, pageA, nil), "top": proposalsOf(t, first, top, nil)}
	if len(before["A"]) != 4 || len(before["top"]) != 1 || !slices.ContainsFunc(before["A"], func(p string) bool { return strings.Contains(p, "stale=true") }) {
		t.Fatalf("proposals before the backup:\n%s", strings.Join(slices.Concat(before["A"], before["top"]), "\n"))
	}
	files := backupFS(t, first, true)
	second := open(t)
	if _, err := Restore(ctx, second, files, "anna"); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"A": pageA, "top": top} {
		if got := proposalsOf(t, second, id, nil); !slices.Equal(got, before[name]) {
			t.Errorf("proposals on %s after the restore\n%s\nbefore\n%s", name, strings.Join(got, "\n"), strings.Join(before[name], "\n"))
		}
	}
	if state := must[db.ReviewState](t)(second.ReviewStateOf(ctx, top, anna.ID)); !state.Here {
		t.Errorf("the space is not reviewed after the restore: %+v", state)
	}
	// Accepted after the restore, the proposal of a new text writes it: its version is the block's here.
	inBrowser := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, Name: anna.Name, AuthKind: account.AuthSession})
	for _, p := range must[[]db.Proposal](t)(second.Proposals(ctx, pageA, anna.ID)) {
		if p.Op == db.ProposeBlock && !p.New && !p.Stale {
			if _, err := second.AcceptProposal(inBrowser, p.ID, anna.ID, p.Version, nil); err != nil {
				t.Fatalf("accepting %s after the restore: %v", p.Block, err)
			}
		}
	}
	if !slices.ContainsFunc(must[[]db.Block](t)(second.Blocks(ctx, pageA, anna.ID)), func(b db.Block) bool { return b.Body == "the agent of bob proposes this" }) {
		t.Error("the accepted proposal did not write its text")
	}
	// Restored beside itself, every object and version gets a new number: the proposals still show the same.
	again, err := Restore(ctx, first, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	renamed := again.Renamed
	for name, id := range map[string]string{"A": renamed[pageA], "top": renamed[top]} {
		if got := proposalsOf(t, first, id, renamed); id == "" || !slices.Equal(got, before[name]) {
			t.Errorf("proposals on %s restored beside itself\n%s\nbefore\n%s", name, strings.Join(got, "\n"), strings.Join(before[name], "\n"))
		}
	}
	for _, id := range []string{renamed[top], renamed[pageA]} {
		if renamed[pageQ] == "" || !slices.ContainsFunc(proposalsOf(t, first, id, nil), func(p string) bool { return strings.Contains(p, "/o/"+renamed[pageQ]+")") }) {
			t.Errorf("a proposal links the old page: %q", proposalsOf(t, first, id, nil))
		}
	}
}

// TestRestoreKeepsAProposalItCannotPlaceStale: a proposal of a block whose version is not in the history of the backup
// comes back stale, so accepting it is refused, and the restore names it.
func TestRestoreKeepsAProposalItCannotPlaceStale(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first, _, pageA, _, _ := reviewCorpus(t)
	files := backupFS(t, first, true)
	name := ""
	for n := range files {
		if strings.HasSuffix(n, ProposalsFile) {
			name = n
		}
	}
	if name == "" {
		t.Fatal("the backup has no proposals")
	}
	broken := strings.ReplaceAll(string(files[name].Data), `"base":`, `"base":9999,"x":`)
	files[name] = &fstest.MapFile{Data: []byte(broken)}
	second := open(t)
	got, err := Restore(ctx, second, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Skipped, func(s string) bool { return strings.Contains(s, "the proposal of an agent for block") }) {
		t.Errorf("skipped %q", got.Skipped)
	}
	// Each proposal of a block that was on a version is stale, and stays one of a block that is there, not a new one.
	made := 0
	for _, p := range must[[]db.Proposal](t)(second.Proposals(ctx, pageA, anna.ID)) {
		switch {
		case p.Op != db.ProposeBlock:
		case p.New:
			made++
		case !p.Stale:
			t.Errorf("a proposal whose version is not here is not stale: %+v", p)
		}
	}
	if made != 1 {
		t.Errorf("%d proposals of new blocks after the restore, want 1", made)
	}
}

// TestReviewedThroughEveryExport (T-122, review of T-35): the zip of the web and the export of the command line write
// `reviewed: true` into the .underdoc.yaml of a reviewed place, and an import makes it reviewed again once its contents
// are in; an export that does not carry the proposals of agents, and the export of a wiki, which has neither, name
// what they leave out, only to whoever may see the proposals. An agent imports nothing.
func TestReviewedThroughEveryExport(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first, top, _, _, _ := reviewCorpus(t)
	tree := must[*db.Node](t)(first.Subtree(ctx, top, anna.ID))
	files := fstest.MapFS{}
	warnings, err := Write(Tree{Shared: []*db.Node{tree}}, func(name string, data []byte) error {
		files[name] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	meta, dir := "", ""
	for name, f := range files {
		if path.Base(name) == MetaFile && strings.Contains(string(f.Data), "id: "+top) {
			meta, dir = string(f.Data), path.Dir(name)
		}
	}
	if !strings.Contains(meta, "reviewed: true") {
		t.Errorf("the meta of the space:\n%s", meta)
	}
	for _, want := range []string{"A: 4 proposals of agents wait on it, they stay out of this export", ": 1 proposals of agents wait on it, they stay out of this export"} {
		if !slices.ContainsFunc(warnings, func(w string) bool { return strings.Contains(w, want) }) {
			t.Errorf("%q not in %q", want, warnings)
		}
	}
	// carl reads the space and may not change it: his export names no proposal.
	carl := account.User{ID: "u-carl", Login: "carl", Name: "Carl"}
	if err := first.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	if err := first.SetEntries(ctx, top, db.Actor{ID: anna.ID}, db.ToPerson, carl.ID, map[string]string{db.ActRead: db.Allow}, true); err != nil {
		t.Fatal(err)
	}
	bobTree := must[*db.Node](t)(first.Subtree(ctx, top, carl.ID))
	if bobWarnings, err := Write(Tree{Shared: []*db.Node{bobTree}}, func(string, []byte) error { return nil }); err != nil ||
		slices.ContainsFunc(bobWarnings, func(w string) bool { return strings.Contains(w, "proposals") }) {
		t.Errorf("the export of bob: %q %v", bobWarnings, err)
	}
	sub, err := fs.Sub(files, dir)
	if err != nil {
		t.Fatal(err)
	}
	// A folder exported alone that lies in the reviewed space is reviewed where it comes in.
	inBrowser := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, Name: anna.Name, AuthKind: account.AuthSession})
	folder, err := first.CreateFolder(inBrowser, anna, "Inside", top)
	if err != nil {
		t.Fatal(err)
	}
	alone := must[*db.Node](t)(first.Subtree(ctx, folder.ID, anna.ID))
	if !alone.Reviewed {
		t.Error("a folder in the reviewed space is exported as not reviewed")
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
	if state := must[db.ReviewState](t)(second.ReviewStateOf(ctx, done.Top.ID, anna.ID)); !state.Here {
		t.Errorf("the imported space is not reviewed: %+v", state)
	}
	// An agent imports nothing, so it switches no place to reviewed.
	agent := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, Name: anna.Name, AuthKind: account.AuthOAuth})
	if _, err := second.Import(agent, "anna", read.Title, read); err == nil {
		t.Error("an agent imported a reviewed place")
	}
	_, written := exportWiki(t, first)
	for _, want := range []string{"it is reviewed, a wiki has no such mode", "proposals of agents wait on it, a wiki has none"} {
		if !slices.ContainsFunc(written.Warnings, func(w string) bool { return strings.Contains(w, want) }) {
			t.Errorf("%q not in the warnings of the wiki %q", want, written.Warnings)
		}
	}
}

// TestReviewARestoreKeepsAReviewedPlace (review of T-35, kept as a regression): a space switched to reviewed, backed up
// by the command line and restored into an empty database, stays reviewed: an agent's new page of human documentation
// there still waits as a proposal instead of being made.
func TestReviewARestoreKeepsAReviewedPlace(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	root := historyWiki(t)
	read, err := ReadWiki(os.DirFS(root), historyOptions(root))
	if err != nil {
		t.Fatal(err)
	}
	first := open(t)
	done, err := first.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	inBrowser := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, Name: anna.Name, AuthKind: account.AuthSession})
	if err := first.SetReviewed(inBrowser, done.Top.ID, db.Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	bobAgent := account.User{ID: bob.ID, Login: bob.Login, Name: bob.Name, AuthKind: account.AuthOAuth}
	asAgent := account.With(ctx, bobAgent)
	if _, _, err := first.CreatePageWithBlocks(asAgent, bobAgent, "By the agent", done.Top.ID, "how-to", []db.Block{{Body: "agent text"}}); !db.IsProposed(err) {
		t.Fatalf("before the backup the new page of an agent does not wait: %v", err)
	}
	files := backupFS(t, first, true)
	second := open(t)
	if _, err := Restore(ctx, second, files, "anna"); err != nil {
		t.Fatal(err)
	}
	var top db.Object
	for at, o := range objectsByPlace(t, second) {
		if strings.Count(at, "/") == 1 && o.Kind == db.KindCollection {
			top = o
		}
	}
	if top.ID == "" {
		t.Fatalf("no collection after the restore: %v", objectsByPlace(t, second))
	}
	state, err := second.ReviewStateOf(ctx, top.ID, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !state.Held {
		t.Errorf("after the restore %s (%s) is no longer reviewed", top.Title, top.ID)
	}
	page, _, err := second.CreatePageWithBlocks(asAgent, bobAgent, "By the agent", top.ID, "how-to", []db.Block{{Body: "agent text"}})
	if !db.IsProposed(err) {
		t.Errorf("after the restore an agent makes human documentation in the place at once: page %q, %v", page.ID, err)
	}
}

// TestTheBackupNamesTheProposalsOfFilesItLeavesOut (T-124): a proposal of a file holds bytes no file of the backup
// carries, so the backup leaves it out and names it, and a restore of a backup that carries one anyway skips it, named,
// instead of failing.
func TestTheBackupNamesTheProposalsOfFilesItLeavesOut(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first, _, pageA, _, _ := reviewCorpus(t)
	agent := account.With(ctx, account.User{ID: bob.ID, Login: bob.Login, Name: bob.Name, AuthKind: account.AuthOAuth})
	u, err := first.StartUpload(agent, bob.ID, db.UploadTarget{Page: pageA}, "screen.png", 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Received(ctx, u.ID, bob.ID, 0, 4); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("ab", 32)
	if _, err := first.FinishUpload(agent, u.ID, bob.ID, hash, 4, "image/png", func() error { return nil }); !db.IsProposed(err) {
		t.Fatalf("the attachment of the agent does not wait: %v", err)
	}
	shared, private, err := first.Everything(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tree := Tree{Shared: shared, Private: private, Sources: true}
	if tree.Backup, err = BackupOf(ctx, first); err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	warnings, err := Write(tree, func(name string, data []byte) error {
		files[name] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(warnings, func(w string) bool { return strings.Contains(w, "a proposal of an agent (attach) stays out") }) {
		t.Errorf("the backup does not name the proposal it leaves out: %q", warnings)
	}
	name := ""
	for n := range files {
		if strings.HasSuffix(n, ProposalsFile) {
			name = n
		}
	}
	if name == "" || strings.Contains(string(files[name].Data), `"attach"`) {
		t.Fatalf("the proposals of the backup: %s", name)
	}
	// One written by hand, or by a later version, is skipped by the restore.
	files[name] = &fstest.MapFile{Data: []byte(strings.Replace(string(files[name].Data), `"op":"title"`, `"op":"attach"`, 1))}
	second := open(t)
	got, err := Restore(ctx, second, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	skipped := "a proposal of an agent (attach) a backup does not carry"
	if !slices.ContainsFunc(got.Skipped, func(s string) bool { return strings.Contains(s, skipped) }) {
		t.Errorf("skipped %q", got.Skipped)
	}
}

// TestTheBackupOfTheFilesNamesWhatWaits (T-124): the proposals of agents on files and folders stay out of the backup of
// the files, each object with some named.
func TestTheBackupOfTheFilesNamesWhatWaits(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	folder := &db.FileNode{Object: db.Object{ID: "f1", Kind: db.KindFolder, Title: "Inbox"}, Role: "tenant", Waiting: 2}
	done, err := WriteFiles(dir, []*db.FileNode{folder}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(done.Warnings, []string{"Inbox: 2 proposals of agents wait on it; the backup does not carry them"}) {
		t.Errorf("warnings %q", done.Warnings)
	}
}

// TestAMoveIntoAReviewedPlaceThroughTheBackup (T-124): the proposal of an agent's move of a free page into the reviewed
// space goes through the backup with what it saw of the page: after the restore a change of the page makes it stale, so
// it is never accepted unchecked.
func TestAMoveIntoAReviewedPlaceThroughTheBackup(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first, top, _, _, inBrowser := reviewCorpus(t)
	free := shared(t, first, anna, "Free")
	loose, err := first.CreatePageOf(inBrowser, anna, "Loose", free.ID, "", "how-to")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.AddBlock(inBrowser, loose.ID, anna.ID, "", "A loose step."); err != nil {
		t.Fatal(err)
	}
	agent := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, Name: anna.Name, AuthKind: account.AuthOAuth})
	if _, err := first.Move(agent, loose.ID, anna.ID, top, ""); !db.IsProposed(err) {
		t.Fatalf("the move into the reviewed space does not wait: %v", err)
	}
	second := open(t)
	if _, err := Restore(ctx, second, backupFS(t, first, true), "anna"); err != nil {
		t.Fatal(err)
	}
	moves := func() []db.Proposal {
		var out []db.Proposal
		for _, p := range must[[]db.Proposal](t)(second.Proposals(ctx, loose.ID, anna.ID)) {
			if p.Op == db.ProposeMove {
				out = append(out, p)
			}
		}
		return out
	}
	if got := moves(); len(got) != 1 {
		t.Fatalf("the proposal of the move after the restore: %+v", got)
	}
	blocks := must[[]db.Block](t)(second.Blocks(ctx, loose.ID, anna.ID))
	if _, err := second.EditBlock(agent, loose.ID, blocks[0].ID, anna.ID, "A loose step, changed after the restore."); err != nil {
		t.Fatal(err)
	}
	got := moves()
	if !got[0].Stale {
		t.Errorf("a change of the page after the restore does not make the move stale: %+v", got[0])
	}
	if _, err := second.AcceptProposal(inBrowser, got[0].ID, anna.ID, 0, nil); err == nil {
		t.Error("the move is accepted with what changed since")
	}
}
