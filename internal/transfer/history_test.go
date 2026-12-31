// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestBlockHistory: the states of a page become the versions of its blocks, matched back onto today's blocks by their
// text, their heading, or an edit that kept most of a text; a block that is not there today gets a number after the
// highest and a deletion where it went; a time after the import is the time of the import (T-109).
func TestBlockHistory(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2025, 1, d, 9, 0, 0, 0, time.UTC) }
	now := day(20)
	today := []db.Block{{ID: "b1", Body: "first!"}, {ID: "b2", Body: "## Part\n\ntwo"}}
	raw := []string{"first!", "## Part\n\ntwo"}
	states := []historyState{
		{blocks: []string{"first", "## Part\n\none"}, author: "Anna Alt", at: day(1)},
		{blocks: []string{"first", "## Part\n\ntwo", "## Extra\n\nextra"}, author: "Bert", at: day(2)},
		{blocks: []string{"first", "## Part\n\ntwo"}, author: "Carla", at: day(3)},
		{blocks: []string{"first!", "## Part\n\ntwo"}, author: "Future", at: day(40)},
	}
	got, next := blockHistory(today, raw, states, 3, now)
	type row struct{ block, body, author, at string }
	var rows []row
	for _, v := range got {
		body := "<deleted>"
		if v.Body != nil {
			body = *v.Body
		}
		rows = append(rows, row{v.Block, body, v.OriginAuthor, v.At.Format("01-02")})
	}
	want := []row{
		{"b1", "first", "Anna Alt", "01-01"}, {"b2", "## Part\n\none", "Anna Alt", "01-01"},
		{"b2", "## Part\n\ntwo", "Bert", "01-02"}, {"b3", "## Extra\n\nextra", "Bert", "01-02"},
		{"b3", "<deleted>", "Carla", "01-03"},
		{"b1", "first!", "Future", "01-20"},
	}
	if !slices.Equal(rows, want) || next != 4 {
		t.Errorf("versions %q, next %d\nwant %q, next 4", rows, next, want)
	}
	// What the last state holds and today not was taken out at the import; a block in the middle that is new today
	// has no history.
	got, next = blockHistory([]db.Block{{ID: "b1", Body: "x"}, {ID: "b2", Body: "new"}}, []string{"x", "new"},
		[]historyState{{blocks: []string{"x", "gone"}, author: "A", at: day(1)}}, 3, now)
	if len(got) != 3 || got[1].Block != "b3" || got[2].Block != "b3" || got[2].Body != nil || !got[2].At.Equal(now) || got[2].OriginAuthor != "" || next != 4 {
		t.Errorf("a block taken out after the last commit: %+v, next %d", got, next)
	}
	// Under the same heading a text that changed all of its words is still the same block.
	got, _ = blockHistory([]db.Block{{ID: "b1", Body: "## Same\n\n" + strings.Repeat("new words ", 20)}}, []string{"## Same\n\n" + strings.Repeat("new words ", 20)},
		[]historyState{{blocks: []string{"## Same\n\n" + strings.Repeat("old text! ", 20)}, author: "A", at: day(1)}}, 2, now)
	if len(got) != 1 || got[0].Block != "b1" {
		t.Errorf("a block under the same heading: %+v", got)
	}
	if got, next := blockHistory(today, raw, nil, 3, now); got != nil || next != 3 {
		t.Errorf("no history: %v, %d", got, next)
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"first", "first!", true}, {"abcdef", "abcxyz", true}, {"abcdef", "uvwxyz", false}, {"", "x", false}, {"ab", "ab", true},
		{"abcdefgh", "abxxxxxx", false}} {
		if similar(c.a, c.b) != c.want {
			t.Errorf("similar(%q, %q) = %v", c.a, c.b, !c.want)
		}
	}
	if heading("\n## Part\n\ntwo") != "## Part" || heading("text\n## Part") != "" {
		t.Error("heading")
	}
}

// commit writes files into the work tree of a repository and commits all of it, as an author at a time.
func commit(t *testing.T, repo *git.Repository, dir string, files map[string]string, gone []string, author string, at time.Time) {
	t.Helper()
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range gone {
		if _, err := wt.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := wt.Add(name); err != nil {
			t.Fatal(err)
		}
	}
	sig := &object.Signature{Name: author, Email: strings.ToLower(strings.Fields(author)[0]) + "@example.org", When: at}
	if _, err := wt.Commit("change", &git.CommitOptions{Author: sig, Committer: sig}); err != nil {
		t.Fatal(err)
	}
}

// historyWiki is a wiki of one space with a Git history: a page changed by three people, one commit dated after the
// import; a page renamed by git, then moved by .umzuege with its text replaced; a page deleted. Its author Bob shares
// the name of an account here.
func historyWiki(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "spaces", "team", "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	day := func(m, d int) time.Time { return time.Date(2025, time.Month(m), d, 9, 0, 0, 0, time.UTC) }
	commit(t, repo, dir, map[string]string{
		"Wiki/a.md":   "# A\n\nfirst\n\n## Part\n\none\n",
		"Wiki/old.md": "# Old\n\ngone soon\n",
		"Wiki/m.md":   "# M\n\nmoving along\n",
		"Wiki/s.md":   "# Secret\n\nwords only its readers know\n",
	}, nil, "Anna Alt", day(1, 1))
	commit(t, repo, dir, map[string]string{
		"Wiki/a.md": "# A\n\nfirst\n\n## Part\n\ntwo\n\n## Extra\n\nextra\n",
		"Wiki/n.md": "# M\n\nmoving along\n",
	}, []string{"Wiki/old.md", "Wiki/m.md"}, "Bob", day(2, 1))
	// Moved with its text replaced: git sees no rename, .umzuege says it. In the same commit a page is deleted and an
	// unrelated one added: that is no rename, the new page brings nothing of the old one.
	commit(t, repo, dir, map[string]string{
		"Wiki/a.md": "# A\n\nfirst\n\n## Part\n\ntwo\n",
		"Wiki/q.md": "# Q\n\ncompletely different words, " + strings.Repeat("nothing of the text before stays ", 10) + "\n",
		"Wiki/f.md": "# Fresh\n\nwords only its readers know, but a page of its own\n",
		".umzuege":  "Wiki/n.md\tWiki/q.md\n",
	}, []string{"Wiki/n.md", "Wiki/s.md"}, "Carla", day(3, 1))
	commit(t, repo, dir, map[string]string{"Wiki/a.md": "# A\n\nfirst!\n\n## Part\n\ntwo\n"}, nil, "Future", time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC))
	manifest := "format: 1\nspaces:\n    - dir: team\n      ref: team\n      title: Team\n"
	rights := "format: 1\npeople:\n    BO: {id: \"9\"}\n    AN: {id: \"8\"}\nspaces:\n    team:\n        owner: AN\n        write: [BO]\n"
	for name, text := range map[string]string{"underdoc-wiki.yaml": manifest, "underdoc-rights.yaml": rights} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func historyOptions(root string) WikiOptions {
	return WikiOptions{
		Person: func(remote string) (string, string, bool) {
			switch remote {
			case "8":
				return "anna", anna.ID, true
			case "9":
				return "bob", bob.ID, true
			}
			return "", "", false
		},
		Git: func(repo string) string { return filepath.Join(root, filepath.FromSlash(repo)) },
	}
}

// TestWikiHistory: a wiki imported with its Git history brings the versions of its pages (T-109): every change of a
// page in the order of its commits, at their time and never later than the import, followed through a rename of git and
// a move of .umzuege; a deleted page brings nothing. The versions show the name of their author in Git and belong to
// whoever imported; nothing of the history gives a right, also not to an account of the same name, and an agent reading
// the page is told the text is by others. Who reads the space by the rights of the wiki at the import reads all of
// it; who becomes a reader later reads only from then on (T-67).
func TestWikiHistory(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	root := historyWiki(t)
	before := time.Now()
	read, err := ReadWiki(os.DirFS(root), historyOptions(root))
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]*db.Node{}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		if n.Kind == db.KindPage {
			pages[n.Title] = n
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(read.Set.Tops[0].Node)
	if pages["Old"] != nil || pages["Secret"] != nil || pages["A"] == nil || pages["Q"] == nil || pages["Fresh"] == nil {
		t.Fatalf("pages %v", pages)
	}
	if h := pages["Q"].History; len(h) != 3 || *h[0].Body != "moving along" || h[0].OriginAuthor != "Anna Alt" || h[2].Body != nil || h[1].OriginAuthor != "Carla" {
		t.Errorf("the history of the moved page: %+v", h)
	}
	if h := pages["Fresh"].History; len(h) != 1 || h[0].OriginAuthor != "Carla" {
		t.Errorf("the history of a page added beside a deleted one: %+v", h)
	}
	if pages["A"].NextBlock != 4 || len(pages["A"].History) != 6 {
		t.Errorf("the history of A: next %d, %+v", pages["A"].NextBlock, pages["A"].History)
	}

	database := open(t)
	done, err := database.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	if done.Versions != 6+3+1 {
		t.Errorf("%d versions imported", done.Versions)
	}
	var a db.Object
	for _, o := range must[[]db.Object](t)(database.Children(ctx, must[[]db.Object](t)(database.Children(ctx, done.Top.ID, anna.ID))[0].ID, anna.ID)) {
		if o.Title == "A" {
			a = o
		}
	}
	versions := must[[]db.Version](t)(database.Versions(ctx, a.ID, anna.ID, 100))
	var authors []string
	for _, v := range slices.Backward(versions) {
		authors = append(authors, v.Author)
		if v.At.After(time.Now()) {
			t.Errorf("version %d is dated after the import: %s", v.Number, v.At)
		}
	}
	// Oldest first: the history, then today's text by whoever imported.
	if want := []string{"Anna Alt (imported)", "Anna Alt (imported)", "Bob (imported)", "Bob (imported)", "Carla (imported)",
		"Future (imported)", anna.Name, anna.Name}; !slices.Equal(authors, want) {
		t.Errorf("authors %q, want %q", authors, want)
	}
	if first := versions[len(versions)-1]; !first.At.Equal(time.Date(2025, 1, 1, 9, 0, 0, 0, time.UTC)) || first.Body != "first" {
		t.Errorf("the first version %+v", first)
	}
	if future := versions[2]; future.At.Before(before) || future.Body != "first!" {
		t.Errorf("the version of the commit after the import: %+v", future)
	}
	// Bob of the history is not the account bob: he wrote nothing here and gets nothing from it.
	for _, w := range must[[]db.BlockAuthor](t)(database.BlockAuthors(ctx, a.ID)) {
		if strings.HasSuffix(w.Name, "(imported)") && w.Account != "" || w.Account == bob.ID {
			t.Errorf("an author of the history is an account: %+v", w)
		}
	}
	// bob reads and writes by the rights of the wiki since the import: all of the history. carl is given the space
	// after it and reads from then on.
	if got := must[[]db.Version](t)(database.Versions(ctx, a.ID, bob.ID, 100)); len(got) != len(versions) {
		t.Errorf("bob, a writer at the import, reads %d of %d versions", len(got), len(versions))
	}
	carl := account.User{ID: "u-carl", Login: "carl", Name: "Carl"}
	if err := database.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	if err := database.SetEntries(ctx, done.Top.ID, db.Actor{ID: anna.ID}, db.ToPerson, carl.ID, map[string]string{db.ActRead: db.Allow, db.ActWrite: db.Allow}, true); err != nil {
		t.Fatal(err)
	}
	// Every version is from before carl began to read, today's text by the import as well.
	if later := must[[]db.Version](t)(database.Versions(ctx, a.ID, carl.ID, 100)); len(later) != 0 {
		t.Errorf("carl, a reader after the import, reads %d versions: %+v", len(later), later)
	}
}

// versionsOf are the versions of a page an account reads, without their numbers, newest first.
func versionsOf(t *testing.T, database *db.DB, page, viewer string) []string {
	t.Helper()
	var out []string
	for _, v := range must[[]db.Version](t)(database.Versions(tenant.With(context.Background(), tenant.Main), page, viewer, 1000)) {
		out = append(out, strings.Join([]string{v.Block, v.Body, strconv.FormatBool(v.Deleted), v.Author, v.At.UTC().Format(time.RFC3339Nano), v.Origin,
			"agent=" + strconv.FormatBool(v.Agent)}, "|"))
	}
	return out
}

// TestHistoryThroughBackup: UnderDoc's own backup carries the history of the pages together with when each account
// began to read (T-109), and its restore into an empty database gives every account the same versions as before: the
// writer at the import all of them, the reader who came later none from before; the restore adds no version of its
// own. A backup with versions but without the horizons is refused, and the zip of the web carries neither.
func TestHistoryThroughBackup(t *testing.T) {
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
	// carl's agent writes after he came, a link to the page Q: that version he reads, marked as an agent's.
	pageA, pageQ := "", ""
	for at, o := range objectsByPlace(t, first) {
		switch {
		case strings.HasSuffix(at, "/A"):
			pageA = o.ID
		case strings.HasSuffix(at, "/Q"):
			pageQ = o.ID
		}
	}
	asAgent := account.With(ctx, account.User{ID: carl.ID, Login: carl.Login, AuthKind: account.AuthOAuth})
	if _, err := first.AddBlock(asAgent, pageA, carl.ID, "b2", "carl was here, see [Q](/o/"+pageQ+")"); err != nil {
		t.Fatal(err)
	}
	users := []account.User{anna, bob, carl}
	before := map[string][]string{}
	for _, u := range users {
		before[u.Login] = versionsOf(t, first, pageA, u.ID)
	}
	if len(before["anna"]) != 9 || len(before["bob"]) != 9 || len(before["carl"]) != 1 || !strings.HasSuffix(before["carl"][0], "agent=true") {
		t.Fatalf("versions before the backup: anna %d, bob %d, carl %d", len(before["anna"]), len(before["bob"]), len(before["carl"]))
	}
	files := backupFS(t, first, true)
	if files[ReadersFile] == nil || files["Team/"+HistoryFile] == nil {
		t.Fatalf("the backup lacks the history or the readers: %v", slices.Collect(maps.Keys(files)))
	}
	second := open(t)
	if err := second.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(ctx, second, files, "anna"); err != nil {
		t.Fatal(err)
	}
	pageB := ""
	for at, o := range objectsByPlace(t, second) {
		if strings.HasSuffix(at, "/A") {
			pageB = o.ID
		}
	}
	for _, u := range users {
		if after := versionsOf(t, second, pageB, u.ID); !slices.Equal(after, before[u.Login]) {
			t.Errorf("%s reads after the restore\n%q\nbefore\n%q", u.Login, after, before[u.Login])
		}
	}
	// The text of carl's agent is still carl's: an agent of anna is told it is written by others.
	if authors := must[[]db.BlockAuthor](t)(second.BlockAuthors(ctx, pageB)); !slices.ContainsFunc(authors, func(a db.BlockAuthor) bool { return a.Account == carl.ID }) {
		t.Errorf("the authors after the restore: %+v", authors)
	}
	// Restored beside itself, every object gets a new ID: the links in the versions follow them as in today's text.
	again, err := Restore(ctx, first, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	newQ := again.Renamed[pageQ]
	newA := again.Renamed[pageA]
	if newQ == "" || newA == "" {
		t.Fatalf("renamed %v", again.Renamed)
	}
	if got := versionsOf(t, first, newA, anna.ID); !slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, "/o/"+newQ+")") }) ||
		slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, "/o/"+pageQ+")") }) {
		t.Errorf("the versions after a restore beside itself link the old page:\n%q", got)
	}
	// Without the horizons the history would show carl all of it: refused before anything changes.
	partial := maps.Clone(files)
	delete(partial, ReadersFile)
	third := open(t)
	if _, err := Restore(ctx, third, partial, "anna"); err == nil || !strings.Contains(err.Error(), ReadersFile) {
		t.Errorf("a backup without horizons: %v", err)
	}
	if shared, _, err := third.Everything(ctx); err != nil || len(shared) != 0 {
		t.Errorf("after the refusal %d collections, %v", len(shared), err)
	}
	for name := range backupFS(t, first, false) {
		if strings.HasSuffix(name, HistoryFile) || name == ReadersFile {
			t.Errorf("the zip of the web carries %s", name)
		}
	}
}

// TestHistoryLimits: a page brings its newest MaxPageVersions states and names how many older ones it left out; a
// history whose oldest commit is missing (a shallow clone) ends there, named; a repository without .git, and a .git
// that is a link, bring no history (T-109).
func TestHistoryLimits(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range MaxPageVersions + 2 {
		commit(t, repo, dir, map[string]string{"p.md": "# P\n\nstate " + strconv.Itoa(i) + "\n"}, nil, "A", start.Add(time.Duration(i)*time.Hour))
	}
	read, err := ReadWiki(os.DirFS(dir), WikiOptions{Title: "T", Git: func(string) string { return dir }})
	if err != nil {
		t.Fatal(err)
	}
	p := read.Set.Tops[0].Node.Kids[0]
	if n := len(p.History); n != MaxPageVersions || *p.History[0].Body != "state 2" || !p.History[0].At.Equal(start.Add(2*time.Hour)) {
		t.Errorf("%d versions, the first %+v", n, p.History[0])
	}
	if !slices.Contains(read.Warnings, "p.md: 2 older versions of its history were left out, a page brings its newest 500 (--versions)") {
		t.Errorf("warnings %q", read.Warnings)
	}
	// Another limit (T-189: --versions), and none.
	read, err = ReadWiki(os.DirFS(dir), WikiOptions{Title: "T", Git: func(string) string { return dir }, Versions: 3})
	if err != nil {
		t.Fatal(err)
	}
	p = read.Set.Tops[0].Node.Kids[0]
	if n := len(p.History); n != 3 || *p.History[0].Body != "state "+strconv.Itoa(MaxPageVersions-1) ||
		!slices.Contains(read.Warnings, "p.md: 499 older versions of its history were left out, a page brings its newest 3 (--versions)") {
		t.Errorf("with 3: %d versions, the first %+v, warnings %q", n, p.History[0], read.Warnings)
	}
	read, err = ReadWiki(os.DirFS(dir), WikiOptions{Title: "T", Git: func(string) string { return dir }, Versions: -1})
	if err != nil {
		t.Fatal(err)
	}
	p = read.Set.Tops[0].Node.Kids[0]
	if n := len(p.History); n != MaxPageVersions+2 || *p.History[0].Body != "state 0" || slices.ContainsFunc(read.Warnings, func(w string) bool {
		return strings.Contains(w, "older versions")
	}) {
		t.Errorf("with all: %d versions, the first %+v, warnings %q", n, p.History[0], read.Warnings)
	}

	// A page taken out of the files before the import, not in Git (T-189: a page the wiki makes itself): its history
	// brings no page, nor anything onto another.
	taken := t.TempDir()
	repo, err = git.PlainInit(taken, false)
	if err != nil {
		t.Fatal(err)
	}
	commit(t, repo, taken, map[string]string{"a.md": "# A\n\none\n", "made.md": "# Made\n\none\n"}, nil, "A", start)
	commit(t, repo, taken, map[string]string{"made.md": "# Made\n\ntwo\n"}, nil, "A", start.Add(time.Hour))
	if err := os.Remove(filepath.Join(taken, "made.md")); err != nil {
		t.Fatal(err)
	}
	read, err = ReadWiki(os.DirFS(taken), WikiOptions{Title: "T", Git: func(string) string { return taken }})
	if err != nil {
		t.Fatal(err)
	}
	if kids := read.Set.Tops[0].Node.Kids; len(kids) != 1 || kids[0].Title != "A" || len(kids[0].History) != 1 {
		t.Errorf("a page taken out before the import: %+v", kids)
	}

	// The root commit gone, as in a shallow clone.
	shallow := t.TempDir()
	repo, err = git.PlainInit(shallow, false)
	if err != nil {
		t.Fatal(err)
	}
	commit(t, repo, shallow, map[string]string{"p.md": "# P\n\none\n"}, nil, "A", start)
	head, _ := repo.Head()
	rootHash := head.Hash().String()
	commit(t, repo, shallow, map[string]string{"p.md": "# P\n\ntwo\n"}, nil, "B", start.Add(time.Hour))
	if err := os.Remove(filepath.Join(shallow, ".git", "objects", rootHash[:2], rootHash[2:])); err != nil {
		t.Fatal(err)
	}
	read, err = ReadWiki(os.DirFS(shallow), WikiOptions{Title: "T", Git: func(string) string { return shallow }})
	if err != nil {
		t.Fatal(err)
	}
	if h := read.Set.Tops[0].Node.Kids[0].History; len(h) != 1 || *h[0].Body != "two" {
		t.Errorf("the history of a shallow clone: %+v", h)
	}
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "the history ends at commit") }) {
		t.Errorf("the end of the history is not named: %q", read.Warnings)
	}

	// No .git, or a .git that is a link: no history.
	plain := t.TempDir()
	if err := os.WriteFile(filepath.Join(plain, "p.md"), []byte("# P\n\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	linked := t.TempDir()
	if err := os.WriteFile(filepath.Join(linked, "p.md"), []byte("# P\n\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, ".git"), filepath.Join(linked, ".git")); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{plain, linked} {
		read, err := ReadWiki(os.DirFS(d), WikiOptions{Title: "T", Git: func(string) string { return d }})
		if err != nil {
			t.Fatal(err)
		}
		if h := read.Set.Tops[0].Node.Kids[0].History; len(h) != 0 {
			t.Errorf("%s brings a history: %+v", d, h)
		}
	}
}

// TestHistoryNotAfterImport: a version from elsewhere dated after the import is dated at the import by the database
// too, whatever the reader of the history gave it (T-109).
func TestHistoryNotAfterImport(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	database := open(t)
	body, binary := "later", "a\x00b"
	page := &db.Node{Object: db.Object{Kind: db.KindPage, Title: "P"}, Blocks: []db.Block{{ID: "b1", Body: "now"}},
		History: []db.BlockVersion{{Block: "b1", Body: &body, OriginAuthor: "Z\nZ\x00 " + strings.Repeat("y", 300), At: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)},
			{Block: "b2", Body: &binary, At: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)}}}
	done, err := database.ImportAll(ctx, "anna", db.ImportSet{Tops: []db.Top{{Title: "T", Node: &db.Node{Object: db.Object{Kind: db.KindCollection}, Kids: []*db.Node{page}}}}})
	if err != nil {
		t.Fatal(err)
	}
	p := must[[]db.Object](t)(database.Children(ctx, done.Top.ID, anna.ID))[0]
	versions := must[[]db.Version](t)(database.Versions(ctx, p.ID, anna.ID, 10))
	if len(versions) != 2 || versions[1].At.After(time.Now()) || versions[1].Author != "Z Z "+strings.Repeat("y", 196)+" (imported)" {
		t.Errorf("versions %+v", versions)
	}
	// An old state that is no text is left out and named, and the import goes on.
	if !slices.ContainsFunc(done.Skipped, func(s string) bool { return strings.Contains(s, "block b2") && strings.Contains(s, "UTF-8") }) {
		t.Errorf("skipped %q", done.Skipped)
	}
}

// TestRestoreStrangers: a restore into a database with an account the backup did not know lets it read the restored
// pages from the restore on, also where all of the tenant reads them; a version whose writer is not here stays theirs,
// shown with their login, and does not become the text of the owner (T-109).
func TestRestoreStrangers(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	root := historyWiki(t)
	read, err := ReadWiki(os.DirFS(root), historyOptions(root))
	if err != nil {
		t.Fatal(err)
	}
	first := open(t)
	erik := account.User{ID: "u-erik", Login: "erik", Name: "Erik"}
	if err := first.SeeAccount(ctx, erik); err != nil {
		t.Fatal(err)
	}
	done, err := first.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	// All of the tenant edits the collections of the space, and so sees their versions.
	for _, c := range must[[]db.Object](t)(first.Children(ctx, done.Top.ID, anna.ID)) {
		if _, err := first.SetAccess(ctx, c.ID, db.Actor{ID: anna.ID}, db.RoleEdit); err != nil {
			t.Fatal(err)
		}
	}
	if err := first.SetEntries(ctx, done.Top.ID, db.Actor{ID: anna.ID}, db.ToPerson, erik.ID, map[string]string{db.ActRead: db.Allow, db.ActWrite: db.Allow}, true); err != nil {
		t.Fatal(err)
	}
	pageA := ""
	for at, o := range objectsByPlace(t, first) {
		if strings.HasSuffix(at, "/A") {
			pageA = o.ID
		}
	}
	if _, err := first.AddBlock(ctx, pageA, erik.ID, "b2", "erik was here"); err != nil {
		t.Fatal(err)
	}
	bobBefore := versionsOf(t, first, pageA, bob.ID)
	files := backupFS(t, first, true)
	second := open(t)
	dora := account.User{ID: "u-dora", Login: "dora", Name: "Dora"}
	if err := second.SeeAccount(ctx, dora); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(ctx, second, files, "anna"); err != nil {
		t.Fatal(err)
	}
	pageB := ""
	for at, o := range objectsByPlace(t, second) {
		if strings.HasSuffix(at, "/A") {
			pageB = o.ID
		}
	}
	if got := versionsOf(t, second, pageB, dora.ID); len(got) != 0 {
		t.Errorf("dora, whom the backup did not know, reads the history from before:\n%q", got)
	}
	if got := versionsOf(t, second, pageB, bob.ID); len(bobBefore) < 2 || len(got) != len(bobBefore) {
		t.Errorf("bob, whom the backup knew, reads %d versions, %d before", len(got), len(bobBefore))
	}
	authors := must[[]db.BlockAuthor](t)(second.BlockAuthors(ctx, pageB))
	i := slices.IndexFunc(authors, func(a db.BlockAuthor) bool { return a.Name == "erik (imported)" && a.Account == "" })
	if i < 0 || slices.ContainsFunc(authors, func(a db.BlockAuthor) bool { return a.Block == authors[i].Block && a.Account == anna.ID }) {
		t.Errorf("the authors after the restore: %+v", authors)
	}
}

// TestHistoryBroken: what of a repository cannot be read ends its history or leaves a state out, named, and the import
// of today's pages goes on: a state whose content is missing (a partial clone), a head that cannot be read (T-109).
func TestHistoryBroken(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, text := range []string{"# P\n\nold\n", "# P\n\nmiddle\n", "# P\n\nnew\n"} {
		commit(t, repo, dir, map[string]string{"p.md": text}, nil, "A", start.Add(time.Duration(i)*time.Hour))
	}
	hash := plumbing.ComputeHash(plumbing.BlobObject, []byte("# P\n\nmiddle\n")).String()
	if err := os.Remove(filepath.Join(dir, ".git", "objects", hash[:2], hash[2:])); err != nil {
		t.Fatal(err)
	}
	options := WikiOptions{Title: "T", Git: func(string) string { return dir }}
	read, err := ReadWiki(os.DirFS(dir), options)
	if err != nil {
		t.Fatal(err)
	}
	p := read.Set.Tops[0].Node.Kids[0]
	// old and new have nothing in common: two blocks, the old one taken out when the new came.
	if len(p.History) != 3 || *p.History[0].Body != "old" || *p.History[1].Body != "new" || p.History[2].Body != nil ||
		!slices.ContainsFunc(read.Warnings, func(w string) bool {
			return strings.Contains(w, "1 versions of its history were left out, their content")
		}) {
		t.Errorf("history %+v, warnings %q", p.History, read.Warnings)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "refs", "heads", "main"), []byte("0123456789012345678901234567890123456789\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	read, err = ReadWiki(os.DirFS(dir), options)
	if err != nil {
		t.Fatal(err)
	}
	if p := read.Set.Tops[0].Node.Kids[0]; len(p.History) != 0 || p.Blocks[0].Body != "new" ||
		!slices.ContainsFunc(read.Warnings, func(w string) bool {
			return strings.Contains(w, "no history: the head of the repository cannot be read")
		}) {
		t.Errorf("a broken head: history %+v, warnings %q", p.History, read.Warnings)
	}
}

// TestWikiIDsThatLookAlike: the id of a page of a wiki is read by NFKC, so an embedding written in plain letters finds a
// page whose id is written in full width; an id that mixes Latin with Cyrillic letters names no page, and the import
// says so (review of T-22a).
func TestWikiIDsThatLookAlike(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"a.md": "---\nid: ｐｌａｎ\n---\n# A\n\nplan\n",
		"b.md": "# B\n\n::embed{ref=\"plan\"}\n",
		"e.md": "# E\n\n::embed{ref=\"ｐｌａｎ\"}\n",
		"c.md": "---\nid: pаypal\n---\n# C\n\nlook alike\n",
		"d.md": "# D\n\n::embed{ref=\"pаypal\"}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read, err := ReadWiki(os.DirFS(dir), WikiOptions{Title: "T"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(read.Warnings, func(w string) bool {
		return strings.Contains(w, `its id "pаypal" mixes letters of Latin and Cyrillic`)
	}) {
		t.Errorf("warnings %q", read.Warnings)
	}
	if slices.ContainsFunc(read.Broken, func(w string) bool { return strings.Contains(w, `"plan"`) || strings.Contains(w, "ｐｌａｎ") }) ||
		!slices.ContainsFunc(read.Broken, func(w string) bool { return strings.Contains(w, `"pаypal"`) }) {
		t.Errorf("broken %q", read.Broken)
	}
}

// TestWikiAuthors: the map of authors in the rights names the authors of the Git history by the persons of the wiki
// (T-109): the name people give, else the login of the account the lasting ID binds. A mail address mapped to two
// persons and a code people do not hold name nobody, and the warnings say so. The map only names: every version stays
// one of whoever imported, shown as imported, so a mail address in Git, which anyone writes into a commit, gives no
// right and the text stays that of others. The export of the wiki writes the map back under the codes it gives.
func TestWikiAuthors(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	root := historyWiki(t)
	rights := "format: 1\npeople:\n    AN: {id: \"81\", name: Anna Berg}\n    BO: {id: \"91\"}\n" +
		"spaces:\n    team:\n        owner: AN\n        write: [BO]\n" +
		"authors:\n    Anna@Example.org: AN\n    bob@example.org: BO\n    future@example.org: AN\n    FUTURE@example.org: BO\n    carla@example.org: ZZ\n"
	if err := os.WriteFile(filepath.Join(root, "underdoc-rights.yaml"), []byte(rights), 0o644); err != nil {
		t.Fatal(err)
	}
	database := open(t)
	gateAnna := account.User{ID: "81", Login: "anna2", Name: "Anna of the gate", RemoteID: "81"}
	gateBob := account.User{ID: "91", Login: "bob2", Name: "Bob of the gate", RemoteID: "91"}
	see(t, database, gateAnna)
	see(t, database, gateBob)
	byRemote := map[string]account.User{"81": gateAnna, "91": gateBob}
	options := historyOptions(root)
	options.Person = func(remote string) (string, string, bool) {
		u, ok := byRemote[remote]
		if !ok {
			return "", "", false
		}
		return u.Login, idOf(t, database, remote, ""), true
	}
	read, err := ReadWiki(os.DirFS(root), options)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"rights: authors: an address is mapped to AN and BO, it names none of them", `rights: authors: "ZZ" is not in people, it names nobody`} {
		if !slices.Contains(read.Warnings, want) {
			t.Errorf("%q missing in %q", want, read.Warnings)
		}
	}
	var a *db.Node
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		if n.Title == "A" && n.Kind == db.KindPage {
			a = n
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(read.Set.Tops[0].Node)
	var names []string
	for _, v := range a.History {
		if !slices.Contains(names, v.OriginAuthor) {
			names = append(names, v.OriginAuthor)
		}
	}
	if want := []string{"Anna Berg", "bob2", "Carla", "Future"}; !slices.Equal(names, want) {
		t.Errorf("authors of A %q, want %q", names, want)
	}
	done, err := database.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	pageA := ""
	for at, o := range objectsByPlace(t, database) {
		if strings.HasSuffix(at, "/A") {
			pageA = o.ID
		}
	}
	bobID := idOf(t, database, "91", "")
	authors := must[[]db.BlockAuthor](t)(database.BlockAuthors(ctx, pageA))
	if !slices.ContainsFunc(authors, func(a db.BlockAuthor) bool { return a.Name == "bob2 (imported)" && a.Account == "" }) {
		t.Errorf("the authors of A: %+v", authors)
	}
	for _, au := range authors {
		// The owner AN writes today's text; bob, mapped and a writer of the space, wrote none of it here.
		if au.Account == bobID || au.Name == "bob2" {
			t.Errorf("a mapped author became the writer: %+v", au)
		}
	}
	if done.Versions == 0 {
		t.Error("no versions")
	}
	files, _ := exportWiki(t, database)
	for _, want := range []string{"authors:\n", "anna@example.org: AN\n", "bob@example.org: BO\n"} {
		if !strings.Contains(files[WikiRights], want) {
			t.Errorf("the export lacks %q:\n%s", want, files[WikiRights])
		}
	}
	if strings.Contains(files[WikiRights], "future@") || strings.Contains(files[WikiRights], "carla@") {
		t.Errorf("the export writes what named nobody:\n%s", files[WikiRights])
	}
}

// TestHistoryStopsAtTheBorderOfPathRules (review of T-109): a page that git moved out from under a rule of paths, here
// `only: [AN]` with a secret in it, to where every reader of the space sees it, brings its history only from the move
// on: before it, its versions would show bob what only AN saw. The import names where it was cut. A page moved within
// the same rule keeps its whole history.
func TestHistoryStopsAtTheBorderOfPathRules(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	root := t.TempDir()
	dir := filepath.Join(root, "spaces", "team", "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	day := func(m, d int) time.Time { return time.Date(2025, time.Month(m), d, 9, 0, 0, 0, time.UTC) }
	keep := strings.Repeat("the plan of the network as it stands, ", 8)
	commit(t, repo, dir, map[string]string{
		"Wiki/geheim/plan.md": "# Plan\n\n" + keep + "\n\nThe password of the router is hunter2-SECRET.\n",
		"Wiki/geheim/old.md":  "# Keys\n\n" + keep + "\n\nThe key is kept-INSIDE.\n",
		"Wiki/start.md":       "# Start\n\nwelcome\n",
	}, nil, "Anna Alt", day(1, 1))
	commit(t, repo, dir, map[string]string{
		"Wiki/plan.md":       "# Plan\n\n" + keep + "\n",
		"Wiki/geheim/new.md": "# Keys\n\n" + keep + "\n",
	}, []string{"Wiki/geheim/plan.md", "Wiki/geheim/old.md"}, "Anna Alt", day(2, 1))
	manifest := "format: 1\nspaces:\n    - dir: team\n      ref: team\n      title: Team\n"
	rights := "format: 1\npeople:\n    BO: {id: \"9\"}\n    AN: {id: \"8\"}\nspaces:\n    team:\n        owner: AN\n        write: [BO]\n" +
		"        paths:\n            - {path: Wiki/geheim/, only: [AN]}\n"
	for name, text := range map[string]string{"underdoc-wiki.yaml": manifest, "underdoc-rights.yaml": rights} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read, err := ReadWiki(os.DirFS(root), historyOptions(root))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(read.Warnings, func(w string) bool {
		return strings.Contains(w, "Wiki/plan.md: its history before commit ") && strings.Contains(w, "it lay at Wiki/geheim/plan.md under other rules of paths")
	}) {
		t.Errorf("warnings %q", read.Warnings)
	}
	if slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "Wiki/geheim/new.md: its history") }) {
		t.Errorf("a move within the rule was cut: %q", read.Warnings)
	}
	database := open(t)
	done, err := database.ImportAll(ctx, "anna", read.Set)
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{}
	var walk func(id string)
	walk = func(id string) {
		for _, o := range must[[]db.Object](t)(database.Children(ctx, id, anna.ID)) {
			pages[o.Title] = o.ID
			walk(o.ID)
		}
	}
	walk(done.Top.ID)
	if pages["Plan"] == "" || pages["Keys"] == "" {
		t.Fatalf("pages %v", pages)
	}
	if _, err := database.Object(ctx, pages["Plan"], bob.ID); err != nil {
		t.Fatalf("bob does not read the page where it lies today: %v", err)
	}
	for _, u := range []account.User{anna, bob} {
		for _, v := range must[[]db.Version](t)(database.Versions(ctx, pages["Plan"], u.ID, 100)) {
			if strings.Contains(v.Body, "hunter2-SECRET") {
				t.Errorf("%s reads the secret of Wiki/geheim/ in the history of Wiki/plan.md: version %d", u.Login, v.Number)
			}
		}
	}
	// Within the rule the history follows the move: anna reads what stood there before.
	inside := false
	for _, v := range must[[]db.Version](t)(database.Versions(ctx, pages["Keys"], anna.ID, 100)) {
		inside = inside || strings.Contains(v.Body, "kept-INSIDE")
	}
	if !inside {
		t.Error("the history of a move within the rule was cut")
	}
}
