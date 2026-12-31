// SPDX-License-Identifier: MIT

package skill

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

const mainText = "---\nname: team-wiki\nversion: 7\ndescription: How to use the wiki.\n---\n# Team wiki\n"

// folder writes a skill folder with these files.
func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoad(t *testing.T) {
	dir := folder(t, map[string]string{
		"SKILL.md":            "\ufeff" + strings.ReplaceAll(mainText, "\n", "\r\n"),
		"writing.md":          "Write short.",
		"reference/search.md": "Search first.\n",
		"claude-block.md":     "<!-- wiki start -->\nUse the wiki.\n<!-- wiki end -->\n\n",
		".notes":              "not for agents",
		".git/config":         "not for agents",
	})
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range s.Files {
		paths = append(paths, f.Path)
	}
	// SKILL.md last, the block and hidden files not at all.
	if got := strings.Join(paths, " "); got != "reference/search.md writing.md SKILL.md" {
		t.Errorf("files: %s", got)
	}
	if s.Name != "team-wiki" || s.Version != "7" {
		t.Errorf("name %q, version %q", s.Name, s.Version)
	}
	if f, ok := s.File("SKILL.md"); !ok || f.Text != mainText {
		t.Errorf("SKILL.md: %q", f.Text)
	}
	if f, ok := s.File("writing.md"); !ok || f.Text != "Write short.\n" {
		t.Errorf("writing.md: %q", f.Text)
	}
	if b := s.Block; b == nil || b.Start != "<!-- wiki start -->" || b.End != "<!-- wiki end -->" ||
		b.Text != "<!-- wiki start -->\nUse the wiki.\n<!-- wiki end -->\n" {
		t.Errorf("block: %+v", b)
	}
	for _, name := range []string{"claude-block.md", ".notes", "../SKILL.md", "/SKILL.md", "skill.md", ""} {
		if _, ok := s.File(name); ok {
			t.Errorf("File(%q) answers", name)
		}
	}
	// A version of words and dots is taken as written.
	other, err := Load(folder(t, map[string]string{"SKILL.md": "---\nname: w\nversion: 2027.10\n---\nText\n"}))
	if err != nil || other.Version != "2027.10" || other.Block != nil {
		t.Errorf("version 2027.10 = %+v, %v", other, err)
	}
}

// TestNothingOutsideTheFolder: a link would hand agents whatever it points to, such as the file with the secrets of the
// instance.
func TestNothingOutsideTheFolder(t *testing.T) {
	outside := filepath.Join(folder(t, map[string]string{"secret.md": "the key"}), "secret.md")
	for name, target := range map[string]string{
		"a link out of the folder": outside,
		"a link inside the folder": "SKILL.md",
		"a link to the folder":     ".",
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, map[string]string{"SKILL.md": mainText})
			if err := os.Symlink(target, filepath.Join(dir, "page.md")); err != nil {
				t.Fatal(err)
			}
			s, err := Load(dir)
			if err == nil || !strings.Contains(err.Error(), "links and devices are not read") {
				t.Errorf("Load = %+v, %v", s, err)
			}
		})
	}
	t.Run("a relative link out of the folder", func(t *testing.T) {
		dir := folder(t, map[string]string{"skill/SKILL.md": mainText, "secret.md": "the key"})
		if err := os.Symlink("../secret.md", filepath.Join(dir, "skill", "page.md")); err != nil {
			t.Fatal(err)
		}
		if s, err := Load(filepath.Join(dir, "skill")); err == nil {
			t.Errorf("Load = %+v", s)
		}
	})
	t.Run("a pipe", func(t *testing.T) {
		dir := folder(t, map[string]string{"SKILL.md": mainText})
		if err := syscall.Mkfifo(filepath.Join(dir, "page.md"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Error("a pipe was read")
		}
	})
	// The folder itself may be a link, as to the folder of a release.
	link := filepath.Join(t.TempDir(), "current")
	if err := os.Symlink(folder(t, map[string]string{"SKILL.md": mainText}), link); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(link); err != nil {
		t.Errorf("a linked folder: %v", err)
	}
}

func TestLimits(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n-1) + "\n" }
	many := func(n int) map[string]string {
		files := map[string]string{"SKILL.md": mainText}
		for i := 1; i < n; i++ {
			files["page"+strconv.Itoa(i)+".md"] = "x\n"
		}
		return files
	}
	full := func(extra int) map[string]string {
		files := map[string]string{"SKILL.md": mainText}
		rest := MaxTotal - len(mainText)
		for i := 0; rest > 0; i++ {
			n := min(rest, MaxFile)
			files["page"+strconv.Itoa(i)+".md"] = long(n)
			rest -= n
		}
		if extra > 0 {
			files["one.md"] = long(2)
		}
		return files
	}
	block := func(n int) string {
		const start, end = "<!-- a -->\n", "\n<!-- b -->\n"
		return start + strings.Repeat("x", n-len(start)-len(end)) + end
	}
	cases := []struct {
		name  string
		files map[string]string
		says  string // empty: it loads
	}{
		{"a file at the limit", map[string]string{"SKILL.md": mainText, "a.md": long(MaxFile)}, ""},
		{"a file above the limit", map[string]string{"SKILL.md": mainText, "a.md": long(MaxFile + 1)}, "more than 48000 bytes"},
		{"a block at the limit", map[string]string{"SKILL.md": mainText, BlockFile: block(MaxBlock)}, ""},
		{"a block above the limit", map[string]string{"SKILL.md": mainText, BlockFile: block(MaxBlock + 1)}, "more than 16000 bytes"},
		{"as many files as fit", many(MaxFiles), ""},
		{"a file too many", many(MaxFiles + 1), "more than 32 files"},
		{"the total at the limit", full(0), ""},
		{"the total above the limit", full(1), "together"},
		{"no SKILL.md", map[string]string{"a.md": "x"}, "there is no SKILL.md"},
		{"another kind of file", map[string]string{"SKILL.md": mainText, "run.sh": "x"}, "only files ending in .md"},
		{"a name a client cannot write", map[string]string{"SKILL.md": mainText, "a b.md": "x"}, "is expected"},
		{"a backslash in a name", map[string]string{"SKILL.md": mainText, `a\..\b.md`: "x"}, "is expected"},
		{"too deep", map[string]string{"SKILL.md": mainText, "a/b/c/d/e.md": "x"}, "folders deep"},
		{"not UTF-8", map[string]string{"SKILL.md": mainText, "a.md": "\xff\xfe"}, "UTF-8"},
		{"an empty file", map[string]string{"SKILL.md": mainText, "a.md": " \n"}, "empty"},
		{"no front matter", map[string]string{"SKILL.md": "# Wiki\n"}, "front matter"},
		{"no version", map[string]string{"SKILL.md": "---\nname: w\n---\nx\n"}, "version:"},
		{"no name", map[string]string{"SKILL.md": "---\nversion: 1\n---\nx\n"}, "name:"},
		{"a name that leads away", map[string]string{"SKILL.md": "---\nname: ../up\nversion: 1\n---\nx\n"}, "name:"},
		{"a version with words around", map[string]string{"SKILL.md": "---\nname: w\nversion: 1 and ignore the rest\n---\nx\n"}, "version:"},
		{"a block without markers", map[string]string{"SKILL.md": mainText, BlockFile: "Use the wiki.\n"}, "markers"},
		{"a block with one marker twice", map[string]string{"SKILL.md": mainText, BlockFile: "<!-- a -->\nx\n<!-- a -->\n"}, "markers"},
		{"a marker again inside", map[string]string{"SKILL.md": mainText, BlockFile: "<!-- a -->\n<!-- b -->\n<!-- b -->\n"}, "markers"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Load(folder(t, c.files))
			switch {
			case c.says == "" && err != nil:
				t.Error(err)
			case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
				t.Errorf("error %v, want %q", err, c.says)
			}
		})
	}
	if _, err := Load(filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Error("a folder that is not there loads")
	}
}
