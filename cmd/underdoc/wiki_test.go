// SPDX-License-Identifier: MIT

package main

import (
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
		!strings.Contains(stdout, "visible to their owner only") || !strings.Contains(errOut, "automatic section") {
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
	// A wiki with a manifest names its spaces itself.
	writeFiles(t, in, map[string]string{"underdoc-wiki.yaml": "format: 1\nareas:\n    - dir: Wiki\n      title: X\n"})
	if code, _, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", in, "Title"); code != 1 || !strings.Contains(errOut, "give no title") {
		t.Errorf("a manifest and a title: exit %d, %q", code, errOut)
	}
}
