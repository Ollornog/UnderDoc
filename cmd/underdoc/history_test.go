// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// TestWikiHistoryCommand: import --wiki reads the Git history of the repository it is given from its .git, without git
// installed (T-109): the dry run counts the versions, the import brings them and says whose they are.
func TestWikiHistoryCommand(t *testing.T) {
	_, url := database(t)
	t.Setenv("UNDERDOC_DATABASE_URL", url)
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for i, text := range []string{"# P\n\none\n", "# P\n\none\n\n## More\n\ntwo\n"} {
		if err := os.WriteFile(filepath.Join(dir, "p.md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := wt.Add("p.md"); err != nil {
			t.Fatal(err)
		}
		sig := &object.Signature{Name: "Dora Doe", Email: "dora@example.org", When: time.Date(2025, 1, 1+i, 0, 0, 0, 0, time.UTC)}
		if _, err := wt.Commit("change", &git.CommitOptions{Author: sig, Committer: sig}); err != nil {
			t.Fatal(err)
		}
	}
	code, stdout, errOut := runCommand(t, "import", "--wiki", "--dry-run", "--owner", "anna", dir, "Team")
	if code != 0 || !strings.Contains(stdout, "would bring 2 versions of the Git history\n") {
		t.Errorf("dry run: exit %d, %q %q", code, stdout, errOut)
	}
	code, stdout, errOut = runCommand(t, "import", "--wiki", "--owner", "anna", dir, "Team")
	if code != 0 || !strings.Contains(stdout, "brought 2 versions of the Git history; they belong to anna and name their authors, who get no right from them\n") {
		t.Errorf("import: exit %d, %q %q", code, stdout, errOut)
	}
	// The backup of the command line carries the versions and when each account began to read.
	out := filepath.Join(t.TempDir(), "backup")
	if code, _, errOut := runCommand(t, "export", out); code != 0 {
		t.Fatalf("export: %q", errOut)
	}
	got := files(t, out)
	if !strings.Contains(got["Team/.underdoc-history.json"], `"origin_author":"Dora Doe"`) || got[".underdoc-readers.json"] == "" {
		t.Errorf("the backup lacks the history: %q", got)
	}
}
