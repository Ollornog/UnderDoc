// SPDX-License-Identifier: MIT

package main

import (
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/store"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// commitFiles writes files into a repository and commits them as someone at a time.
func commitFiles(t *testing.T, dir string, files map[string]string, author string, at time.Time) {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		if repo, err = git.PlainInit(dir, false); err != nil {
			t.Fatal(err)
		}
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, files)
	for name := range files {
		if _, err := wt.Add(name); err != nil {
			t.Fatal(err)
		}
	}
	sig := &object.Signature{Name: author, Email: strings.ToLower(strings.ReplaceAll(author, " ", ".")) + "@example.org", When: at}
	if _, err := wt.Commit("change", &git.CommitOptions{Author: sig, Committer: sig}); err != nil {
		t.Fatal(err)
	}
}

// commitLog are the commits of the repository in dir, oldest first, as "time author".
func commitLog(t *testing.T, dir string) []string {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	iter, err := repo.Log(&git.LogOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	if err := iter.ForEach(func(c *object.Commit) error {
		if c.Author.Email != "history@underdoc.invalid" || c.Committer.Email != "history@underdoc.invalid" {
			t.Errorf("an address leaves: %q %q", c.Author.Email, c.Committer.Email)
		}
		out = append(out, c.Author.When.UTC().Format(time.DateTime)+" "+c.Author.Name)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	slices.Reverse(out)
	return out
}

// everything is all a folder gives away: every file lying there and every object of its repository, the paths in its
// trees and the names of its commits too.
func everything(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := repo.Objects()
	if err != nil {
		t.Fatal(err)
	}
	if err := objects.ForEach(func(o object.Object) error {
		switch o := o.(type) {
		case *object.Blob:
			r, err := o.Reader()
			if err != nil {
				return err
			}
			defer func() { _ = r.Close() }()
			data, err := io.ReadAll(r)
			b.Write(data)
			return err
		case *object.Tree:
			for _, e := range o.Entries {
				b.WriteString(e.Name + "\n")
			}
		case *object.Commit:
			b.WriteString(o.Author.Name + " " + o.Author.Email + " " + o.Message + "\n")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(p, "/.git/") {
			return err
		}
		data, err := os.ReadFile(p)
		b.WriteString(p[len(dir):] + "\n")
		b.Write(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// gitSays runs the git program in dir, apart from any configuration of whoever runs the test.
func gitSays(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

// allPages are the shared objects of the database by title.
func allPages(t *testing.T, database *db.DB) map[string]*db.Node {
	t.Helper()
	shared, _, err := database.Everything(inMain())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*db.Node{}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		out[n.Title] = n
		for _, k := range n.Kids {
			walk(k)
		}
	}
	for _, s := range shared {
		walk(s)
	}
	return out
}

func accountOf(t *testing.T, database *db.DB, login string) string {
	t.Helper()
	id, err := database.AccountOfLogin(inMain(), login)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// versionsOf are the versions of all pages of the database, as "page | author | second | text", sorted.
func versionsOf(t *testing.T, database *db.DB) []string {
	t.Helper()
	owner := accountOf(t, database, "anna")
	var out []string
	for title, n := range allPages(t, database) {
		if n.Kind != db.KindPage {
			continue
		}
		h, err := database.PageHistoryOut(inMain(), n.ID, owner)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range h.Versions {
			body := "(taken out)"
			if v.Body != nil {
				body = *v.Body
			}
			out = append(out, title+" | "+v.Author+" | "+v.At.UTC().Format(time.DateTime)+" | "+body)
		}
	}
	slices.Sort(out)
	return out
}

// lastBlock is the ID of the last block of a page: a block goes after it, as a part of its own in the wiki.
func lastBlock(t *testing.T, database *db.DB, page string) string {
	t.Helper()
	blocks, err := database.Blocks(inMain(), page, accountOf(t, database, "anna"))
	if err != nil || len(blocks) == 0 {
		t.Fatal(blocks, err)
	}
	return blocks[len(blocks)-1].ID
}

func grant(t *testing.T, database *db.DB, object, login, role string) {
	t.Helper()
	actor := db.Actor{ID: accountOf(t, database, "anna"), Admin: true}
	if err := database.SetGrant(inMain(), object, actor, db.ToPerson, accountOf(t, database, login), role); err != nil {
		t.Fatal(err)
	}
}

func person(t *testing.T, database *db.DB, remote, login, name string) {
	t.Helper()
	if _, _, err := database.AddAccount(inMain(), remote, login, name, login+"@private.example"); err != nil {
		t.Fatal(err)
	}
}

// TestWikiExportWithHistory (T-123): export --wiki --history writes the versions of the pages as Git commits with their
// authors and times, the history an import brought and what people changed here since, and an import of the export
// brings the same versions; git takes the repository as one of its own.
func TestWikiExportWithHistory(t *testing.T) {
	first, urls := database(t)
	t.Setenv("UNDERDOC_DATABASE_URL", urls.App)
	t.Setenv("UNDERDOC_MIGRATE_DATABASE_URL", urls.Migrate)
	ctx := inMain()
	in := t.TempDir()
	day := func(d int) time.Time { return time.Date(2025, 3, d, 12, 0, 0, 0, time.UTC) }
	commitFiles(t, in, map[string]string{"Wiki/plan.md": "# Plan\n\nfirst draft\n", "README.md": "Our wiki.\n"}, "Dora Doe", day(1))
	commitFiles(t, in, map[string]string{"Wiki/plan.md": "# Plan\n\nsecond draft\n\n## More\n\nadded later\n", "Wiki/other.md": "# Other\n\nalone\n"}, "Eli Roe", day(2))
	commitFiles(t, in, map[string]string{"Wiki/plan.md": "# Plan\n\nsecond draft\n\n## More\n\nfinal words\n"}, "Dora Doe", day(3))
	person(t, first, "301", "bea", "Bea")
	if code, _, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", in, "Team"); code != 0 {
		t.Fatalf("import: %q", errOut)
	}
	// What is done here: a block added by one person, one taken out again by another.
	pages := allPages(t, first)
	grant(t, first, pages["Team"].ID, "bea", db.RoleEdit)
	time.Sleep(1100 * time.Millisecond)
	bea, anna := accountOf(t, first, "bea"), accountOf(t, first, "anna")
	added, err := first.AddBlock(ctx, pages["Plan"].ID, bea, lastBlock(t, first, pages["Plan"].ID), "## Bea\n\nfrom bea")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.AddBlock(ctx, pages["Other"].ID, anna, lastBlock(t, first, pages["Other"].ID), "## Anna\n\nfrom anna"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	if err := first.DeleteBlock(ctx, pages["Plan"].ID, added.ID, anna); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "out")
	for _, args := range [][]string{{"export", "--wiki", "--history", out}, {"export", "--wiki", "--as", "anna", out}} {
		if code, _, errOut := runCommand(t, args...); code != 2 || !strings.Contains(errOut, "usage:") {
			t.Errorf("%v: exit %d, %q", args, code, errOut)
		}
	}
	if code, _, errOut := runCommand(t, "export", "--wiki", "--history", "--as", "nobody", out); code != 1 || !strings.Contains(errOut, "no account") {
		t.Errorf("an unknown login: %d %q", code, errOut)
	}
	code, stdout, errOut := runCommand(t, "export", "--wiki", "--history", "--as", "anna", out)
	if code != 0 {
		t.Fatalf("export: %d %q %q", code, stdout, errOut)
	}
	// The commits are the changes of the original, each author and time, then what was done here.
	want := []string{"2025-03-01 12:00:00 Dora Doe", "2025-03-02 12:00:00 Eli Roe", "2025-03-03 12:00:00 Dora Doe"}
	log := commitLog(t, out)
	if len(log) < 6 || !slices.Equal(log[:3], want) || !slices.ContainsFunc(log, func(c string) bool { return strings.HasSuffix(c, " Bea") }) {
		t.Errorf("commits %v", log)
	}
	got := files(t, out)
	if got["Wiki/plan.md"] != "# Plan\n\nsecond draft\n\n## More\n\nfinal words\n" || got["README.md"] != "Our wiki.\n" {
		t.Errorf("the files as they stand: %q %q", got["Wiki/plan.md"], got["README.md"])
	}
	if status := gitSays(t, out, "status", "--porcelain"); status != "" {
		t.Errorf("git sees changes: %q", status)
	}
	gitSays(t, out, "fsck", "--strict")
	if config := gitSays(t, out, "config", "--local", "--list"); strings.Contains(config, "core.worktree") {
		t.Errorf("the repository names a working tree: %q", config)
	}
	// Imported again, every version is there with its author and time; what comes besides is today's text as the
	// importer brings it.
	before := versionsOf(t, first)
	second, secondURLs := database(t)
	t.Setenv("UNDERDOC_DATABASE_URL", secondURLs.App)
	t.Setenv("UNDERDOC_MIGRATE_DATABASE_URL", secondURLs.Migrate)
	if code, _, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", out, "Team"); code != 0 {
		t.Fatalf("import of the export: %q", errOut)
	}
	after := versionsOf(t, second)
	// The first import said today's text once more, as its own version: that is no change and makes no commit.
	restated := func(v string) bool {
		p := strings.SplitN(v, " | ", 4)
		return p[1] == "Anna" && slices.ContainsFunc(before, func(o string) bool {
			q := strings.SplitN(o, " | ", 4)
			return q[1] != "Anna" && q[0] == p[0] && q[3] == p[3]
		})
	}
	for _, v := range before {
		if !restated(v) && !slices.Contains(after, v) {
			t.Errorf("a version is lost: %s\nafter:\n%s", v, strings.Join(after, "\n"))
		}
	}
	for _, v := range after {
		if !slices.Contains(before, v) && !strings.Contains(v, " | Anna | ") {
			t.Errorf("a version is new: %s\nbefore:\n%s", v, strings.Join(before, "\n"))
		}
	}
}

// TestWikiHistoryKeepsToTheReader (T-123): a person who came later gets no version from before, one who may only read
// gets the current text and no history, a page somebody may not read is not there at all, and what the import kept
// beside the pages stays with who manages the space.
func TestWikiHistoryKeepsToTheReader(t *testing.T) {
	database_, urls := database(t)
	t.Setenv("UNDERDOC_DATABASE_URL", urls.App)
	t.Setenv("UNDERDOC_MIGRATE_DATABASE_URL", urls.Migrate)
	ctx := inMain()
	in := t.TempDir()
	day := func(d int) time.Time { return time.Date(2025, 3, d, 12, 0, 0, 0, time.UTC) }
	commitFiles(t, in, map[string]string{"Wiki/plan.md": "# Plan\n\nOLDDRAFT\n", "Wiki/hidden.md": "# Hidden\n\nBOSSONLY\n",
		".gitignore": "KEPTFILE\n"}, "Dora Doe", day(1))
	commitFiles(t, in, map[string]string{"Wiki/plan.md": "---\nunknownkey: FRONTONLY\n---\n# Plan\n\nBETWEEN\n"}, "Dora Doe", day(2))
	person(t, database_, "301", "bea", "Bea")
	person(t, database_, "302", "carl", "Carl")
	if code, _, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", in, "Team"); code != 0 {
		t.Fatalf("import: %q", errOut)
	}
	pages := allPages(t, database_)
	anna := accountOf(t, database_, "anna")
	// The page is anna's alone: it inherits nothing, so what is granted on the space afterwards does not reach it.
	if err := database_.SetInherit(ctx, pages["Hidden"].ID, db.Actor{ID: anna, Admin: true}, false); err != nil {
		t.Fatal(err)
	}
	// Renamed here: the name of the file it came as is kept beside it.
	if _, err := database_.Rename(ctx, pages["Plan"].ID, anna, "Roadmap"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	grant(t, database_, pages["Team"].ID, "bea", db.RoleEdit)
	grant(t, database_, pages["Team"].ID, "carl", db.RoleRead)
	time.Sleep(1100 * time.Millisecond)
	blocks, err := database_.Blocks(ctx, pages["Plan"].ID, anna)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database_.EditBlock(ctx, pages["Plan"].ID, blocks[0].ID, anna, "AFTERWARDS"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := database_.EditBlock(ctx, pages["Plan"].ID, blocks[0].ID, anna, "TODAY"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		login         string
		holds, misses []string
	}{
		{"anna", []string{"OLDDRAFT", "BETWEEN", "AFTERWARDS", "TODAY", "BOSSONLY", "hidden.md", "KEPTFILE", "FRONTONLY", "plan.md"}, nil},
		{"bea", []string{"AFTERWARDS", "TODAY", "Roadmap"}, []string{"OLDDRAFT", "BETWEEN", "BOSSONLY", "hidden", "KEPTFILE", "FRONTONLY", "plan.md"}},
		{"carl", []string{"TODAY", "Roadmap"}, []string{"OLDDRAFT", "BETWEEN", "AFTERWARDS", "BOSSONLY", "hidden", "KEPTFILE", "FRONTONLY", "plan.md"}},
	} {
		out := filepath.Join(t.TempDir(), c.login)
		if code, _, errOut := runCommand(t, "export", "--wiki", "--history", "--as", c.login, out); code != 0 {
			t.Fatalf("export as %s: %q", c.login, errOut)
		}
		all := everything(t, out)
		for _, s := range c.holds {
			if !strings.Contains(all, s) {
				t.Errorf("%s gets no %q", c.login, s)
			}
		}
		for _, s := range c.misses {
			if strings.Contains(all, s) {
				t.Errorf("%s gets %q", c.login, s)
			}
		}
	}
}

// TestWikiHistorySendsNoAddress (T-123): no mail address leaves, neither from the map of authors of the file of rights
// nor from a person whose name or login is one, even for an administrator who gets everything.
func TestWikiHistorySendsNoAddress(t *testing.T) {
	database_, urls := database(t)
	t.Setenv("UNDERDOC_DATABASE_URL", urls.App)
	t.Setenv("UNDERDOC_MIGRATE_DATABASE_URL", urls.Migrate)
	ctx := inMain()
	in := t.TempDir()
	repo := filepath.Join(in, "spaces", "team", "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	commitFiles(t, repo, map[string]string{"Wiki/x.md": "# X\n\none\n"}, "Dora Doe", time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC))
	content := t.TempDir()
	t.Setenv("UNDERDOC_STORE_DIR", content)
	writeFiles(t, in, map[string]string{
		"spaces/team/store/meta.json":        `[{"ordner":"dateien","name":"plan.png","groesse":4,"sha256":"` + sha("plan") + `","von":"AN","erstellt":"2025-03-01 09:05"}]`,
		"spaces/team/store/dateien/plan.png": "plan",
		"underdoc-wiki.yaml":                 "format: 1\nspaces:\n    - dir: team\n      ref: team\n      title: Team\n",
		"underdoc-rights.yaml":               "format: 1\npeople:\n    AN: {id: \"400\"}\n    EV: {id: \"303\"}\nauthors:\n    mapped@private.example: AN\nspaces:\n    team:\n        owner: AN\n        read: [EV]\n",
	})
	person(t, database_, "303", "eve@private.example", "Eve <eve@private.example>")
	// An administrator of the tenant, who gets everything, the file of rights included.
	person(t, database_, "400", "boss", "Boss")
	if code, _, errOut := runCommand(t, "admin", "grant", "400"); code != 0 {
		t.Fatalf("admin: %q", errOut)
	}
	// The grant names the account by its ID until its first sign-in.
	if code, _, errOut := runCommand(t, "import", "--wiki", "--owner", "400", in); code != 0 {
		t.Fatalf("import: %q", errOut)
	}
	pages := allPages(t, database_)
	if err := database_.SetGrant(ctx, pages["Team"].ID, db.Actor{ID: accountOf(t, database_, "400"), Admin: true}, db.ToPerson,
		accountOf(t, database_, "eve@private.example"), db.RoleEdit); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := database_.AddBlock(ctx, pages["X"].ID, accountOf(t, database_, "eve@private.example"), "", "from eve"); err != nil {
		t.Fatal(err)
	}
	// Eve saves a new version of a file and a file of her own.
	roots, _, err := database_.AllFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var folder, plan string
	var find func(n *db.FileNode)
	find = func(n *db.FileNode) {
		for _, k := range n.Kids {
			if k.Title == "plan.png" {
				folder, plan = n.ID, k.ID
				grant := db.Actor{ID: accountOf(t, database_, "400"), Admin: true}
				if err := database_.SetGrant(ctx, roots[0].ID, grant, db.ToPerson, accountOf(t, database_, "eve@private.example"), db.RoleEdit); err != nil {
					t.Fatal(err)
				}
			}
			find(k)
		}
	}
	for _, r := range roots {
		find(r)
	}
	if plan == "" {
		t.Fatalf("no file came in: %v", roots)
	}
	blobs, err := store.Open(content)
	if err != nil {
		t.Fatal(err)
	}
	eve := accountOf(t, database_, "eve@private.example")
	put := func(text string) (string, int64) {
		t.Helper()
		hash, size, err := blobs.Put(tenant.Main, strings.NewReader(text), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		return hash, size
	}
	hash, size := put("plan of eve")
	if _, err := database_.ShareNewVersion(ctx, eve, plan, hash, size, "image/png"); err != nil {
		t.Fatal(err)
	}
	hash, size = put("notes")
	if _, err := database_.ShareNewFile(ctx, eve, folder, "eve.txt", hash, size, "text/plain"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	code, _, errOut := runCommand(t, "export", "--wiki", "--history", "--as", "400", out)
	if code != 0 {
		t.Fatalf("export: %q", errOut)
	}
	exported := files(t, out)
	var named bool
	for name, text := range exported {
		if strings.Contains(strings.ToLower(name+text), "private.example") {
			t.Errorf("an address leaves in %s:\n%s", name, text)
		}
		named = named || strings.HasSuffix(name, "store/meta.json") && strings.Contains(text, "eve.txt")
	}
	if !named {
		t.Errorf("the file of eve is not listed: %v", exported)
	}
	// Her right is in the file of rights, under a code made without the address.
	if r := exported["underdoc-rights.yaml"]; !strings.Contains(r, "[EV]") && !strings.Contains(r, "- EV") {
		t.Errorf("the right of eve is lost:\n%s", r)
	}
	rights := files(t, out)["underdoc-rights.yaml"]
	if rights == "" || strings.Contains(rights, "@") {
		t.Errorf("the file of rights: %q %q", rights, errOut)
	}
	history := filepath.Join(out, "spaces", "team", "repo")
	all := everything(t, history)
	if strings.Contains(all, "private.example") || !strings.Contains(all, "Eve") {
		t.Errorf("an address leaves or the name is lost:\n%s", all)
	}
	for _, c := range commitLog(t, history) {
		if strings.Contains(c, "@") {
			t.Errorf("an address as a name: %s", c)
		}
	}
}
