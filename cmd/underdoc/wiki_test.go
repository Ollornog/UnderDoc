// SPDX-License-Identifier: MIT

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestWikiCommands: a Git Markdown wiki of one space comes in with import --wiki and goes out again with export --wiki
// as it was, without its automatic sections (T-28); what the command line needs is asked for.
func TestWikiCommands(t *testing.T) {
	_, url := database(t)
	t.Setenv("UNDERDOC_DATABASE_URL", url)
	wiki := map[string]string{
		"README.md":         "Our wiki.\n",
		".umzuege":          "Wiki/a.md\tWiki/b.md\n",
		"Wiki/übersicht.md": "---\ntype: Thema\ndescription: \"All: of it\"\n---\n# Overview\n\nTags: #wiki\n\nSee [b](b.md) and [moved](a.md).\n",
		"Wiki/b.md":         "# B\r\n\r\nText.\r\n",
	}
	in := t.TempDir()
	writeFiles(t, in, wiki)
	if code, _, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", in); code != 1 || !strings.Contains(errOut, "needs a title") {
		t.Errorf("one space without a title: exit %d, %q", code, errOut)
	}
	for _, args := range [][]string{{"import", "--wiki", in, "T"}, {"import", "--wiki", "--owner", "anna", "--ref"}, {"export", "--wiki"}, {"import", "--wiki", "--owner", "anna", in, "T", "x"}} {
		if code, _, errOut := runCommand(t, args...); code != 2 || !strings.Contains(errOut, "usage:") {
			t.Errorf("%v: exit %d, %q", args, code, errOut)
		}
	}
	// The automatic section is never kept.
	writeFiles(t, in, map[string]string{"Wiki/b.md": "# B\r\n\r\nText.\r\n\r\n## Verweise hierher (automatisch)\r\n\r\n- x\r\n"})
	code, stdout, errOut := runCommand(t, "import", "--wiki", "--ref", "team", "--archived", "--owner", "anna", in, "Team")
	if code != 0 || !strings.Contains(stdout, `imported the space "Team"`) || !strings.Contains(stdout, ", archived)") ||
		!strings.Contains(stdout, "nothing is wider to read than in the wiki") || !strings.Contains(errOut, "automatic section") {
		t.Fatalf("import: exit %d, %q %q", code, stdout, errOut)
	}
	wiki["Wiki/b.md"] = "# B\r\n\r\nText.\r\n\r\n"
	out := filepath.Join(t.TempDir(), "out")
	code, stdout, errOut = runCommand(t, "export", "--wiki", out)
	if code != 0 || !strings.Contains(stdout, "exported 1 spaces of a wiki with 3 pages and 1 other files") || errOut != "" {
		t.Fatalf("export: exit %d, %q %q", code, stdout, errOut)
	}
	got := files(t, out)
	for name, want := range wiki {
		if got[name] != want {
			t.Errorf("%s:\n%q\nwant\n%q", name, got[name], want)
		}
	}
	if len(got) != len(wiki) {
		t.Errorf("files %v", got)
	}
	if code, _, errOut := runCommand(t, "export", "--wiki", out); code != 1 || !strings.Contains(errOut, "not empty") {
		t.Errorf("a second export into the same folder: exit %d, %q", code, errOut)
	}
	// A backup keeps where the pages came from (T-56).
	backup := filepath.Join(t.TempDir(), "backup")
	if code, _, errOut := runCommand(t, "export", backup); code != 0 {
		t.Fatalf("backup: exit %d, %q", code, errOut)
	}
	if sources := files(t, backup)["Team/.underdoc-sources.json"]; !strings.Contains(sources, `"area":`) {
		t.Errorf("the backup keeps no sources: %q", sources)
	}
	// A wiki with a manifest names its spaces itself.
	writeFiles(t, in, map[string]string{"underdoc-wiki.yaml": "format: 1\nspaces:\n    - dir: x\n      title: X\n"})
	if code, _, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", in, "Title"); code != 1 || !strings.Contains(errOut, "give no title") {
		t.Errorf("a manifest and a title: exit %d, %q", code, errOut)
	}
	// Its rights lie beside it: an administrator of the wiki is named, never made; a locked person is locked.
	second, secondURL := database(t)
	for _, a := range [][3]string{{"201", "ab", "AB"}, {"202", "cd", "CD"}} {
		if _, _, err := second.AddAccount(inMain(), a[0], a[1], a[2], ""); err != nil {
			t.Fatal(err)
		}
	}
	many := t.TempDir()
	moved := map[string]string{
		"underdoc-wiki.yaml":                 "format: 1\nspaces:\n    - dir: team\n      ref: team\n      title: Team\n",
		"spaces/team/repo/Wiki/x.md":         "# X\n\n![A plan](datei:plan.png)\n",
		"spaces/team/store/meta.json":        `[{"ordner":"dateien","name":"plan.png","groesse":4,"sha256":"` + sha("plan") + `","von":"AB","erstellt":"2026-12-01 09:05"}]`,
		"spaces/team/store/dateien/plan.png": "plan",
		"spaces/team/repo/.gitignore":        "*.tmp\n",
	}
	writeFiles(t, many, moved)
	writeFiles(t, many, map[string]string{
		"underdoc-rights.yaml": "format: 1\npeople:\n    AB: {id: \"201\", admin: true}\n    CD: {id: \"202\", locked: true}\nspaces:\n    team:\n        owner: AB\n        read: [CD]\n",
	})
	t.Setenv("UNDERDOC_DATABASE_URL", secondURL)
	// The files of the store need the content store.
	t.Setenv("UNDERDOC_STORE_DIR", "")
	if code, _, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", many); code != 1 || !strings.Contains(errOut, "set UNDERDOC_STORE_DIR") {
		t.Errorf("files without a content store: exit %d, %q", code, errOut)
	}
	t.Setenv("UNDERDOC_STORE_DIR", t.TempDir())
	code, stdout, errOut = runCommand(t, "import", "--wiki", "--owner", "anna", many)
	if code != 0 || !strings.Contains(stdout, "locked 1 accounts") || !strings.Contains(errOut, "underdoc admin grant 201") {
		t.Fatalf("import with rights: exit %d, %q %q", code, stdout, errOut)
	}
	// Out again as it came, with the rights as UnderDoc holds them (T-58): AB is no administrator here.
	back := filepath.Join(t.TempDir(), "back")
	if code, stdout, errOut := runCommand(t, "export", "--wiki", back); code != 0 || errOut != "" || !strings.Contains(stdout, "wrote their rights to underdoc-rights.yaml") {
		t.Fatalf("export: exit %d, %q %q", code, stdout, errOut)
	}
	exported := files(t, back)
	moved["underdoc-rights.yaml"] = "format: 1\npeople:\n    AB:\n        id: \"201\"\n        name: AB\n    CD:\n        id: \"202\"\n        name: CD\n        locked: true\n" +
		"spaces:\n    team:\n        owner: AB\n        read:\n            - CD\n"
	for name, want := range moved {
		if exported[name] != want {
			t.Errorf("%s:\n%q\nwant\n%q", name, exported[name], want)
		}
	}
	if len(exported) != len(moved) {
		t.Errorf("files %v", exported)
	}
	if a, err := second.AccountByRemoteID(inMain(), "202"); err != nil || !a.Locked {
		t.Errorf("CD is not locked: %+v %v", a, err)
	}
	if a, err := second.AccountByRemoteID(inMain(), "201"); err != nil || a.Admin {
		t.Errorf("AB is an administrator: %+v %v", a, err)
	}
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
