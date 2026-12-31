// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// backup writes everything of a database as `underdoc export` does: the collections with where their objects came from,
// and the files below FilesDir.
func backup(t *testing.T, database *db.DB, sources bool) string {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	shared, private, err := database.Everything(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Write(Tree{Shared: shared, Private: private, Sources: sources}, func(name string, data []byte) error {
		if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
			return err
		}
		return root.WriteFile(name, data, 0o644)
	}); err != nil {
		t.Fatal(err)
	}
	roots, attachments, err := database.AllFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Mkdir(FilesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := root.OpenRoot(FilesDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = files.Close() }()
	tools, err := database.AllTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := WriteFiles(files, roots, attachments, tools, func(sha string) (io.ReadCloser, error) {
		data, ok := testBlobs[sha]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

// restore reads a backup into a database as the command line does: the collections first, in the order of the root
// MetaFile, each for its owner, then the files.
func restore(t *testing.T, database *db.DB, dir string, owners map[string]string) {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	collection := func(sub, login string) {
		tree, warnings, err := Read(os.DirFS(sub))
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range warnings {
			if !strings.Contains(w, "is not Markdown") {
				t.Errorf("%s: %s", sub, w)
			}
		}
		if _, err := database.Import(ctx, login, tree.Title, tree); err != nil {
			t.Fatal(err)
		}
	}
	var top dirMeta
	data, err := os.ReadFile(filepath.Join(dir, MetaFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(data, &top); err != nil {
		t.Fatal(err)
	}
	names := []string{PrivateDir}
	for _, e := range top.Order {
		names = append(names, e.Name)
	}
	for _, name := range names {
		switch info, err := os.Stat(filepath.Join(dir, name)); {
		case err != nil || !info.IsDir():
		case name == PrivateDir:
			logins, err := os.ReadDir(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			for _, l := range logins {
				spaces, err := os.ReadDir(filepath.Join(dir, name, l.Name()))
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range spaces {
					if s.IsDir() {
						collection(filepath.Join(dir, name, l.Name(), s.Name()), l.Name())
					}
				}
			}
		default:
			login := owners[name]
			if login == "" {
				login = "anna"
			}
			collection(filepath.Join(dir, name), login)
		}
	}
	root, err := os.OpenRoot(filepath.Join(dir, FilesDir))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	in, err := ReadFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	done, err := database.ImportFiles(ctx, "anna", in.Roots, in.Attachments, func(sha string) bool { _, ok := testBlobs[sha]; return ok })
	if err != nil {
		t.Fatal(err)
	}
	if len(done.Warnings) > 0 {
		t.Errorf("warnings of the files: %q", done.Warnings)
	}
	tools, err := database.ImportTools(ctx, "anna", in.Tools, func(sha string) bool { _, ok := testBlobs[sha]; return ok })
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Skipped) > 0 {
		t.Errorf("web tools left out: %q", tools.Skipped)
	}
}

// TestWikiAfterBackup: UnderDoc's own export carries where its objects came from and which files belong to which space
// (T-56), so a team wiki backed up and restored into an empty database comes back out byte for byte: its pages, the kept
// files of its repositories, its stores with meta.json and archived versions, a private space; and the rules on its
// paths and files hold again. Without the records, the wiki would come back in UnderDoc's own form.
func TestWikiAfterBackup(t *testing.T) {
	first := open(t)
	_, person := peopleIn(t, first)
	importWikiWith(t, first, rightsCorpus(), person)
	before, _ := exportWiki(t, first)
	dir := backup(t, first, true)
	second := open(t)
	peopleIn(t, second)
	// Each space comes back to the owner it had (the command line: --owner).
	restore(t, second, dir, map[string]string{"Team": "uab", "Department_ XY": "ucd"})
	after, written := exportWiki(t, second)
	if slices.ContainsFunc(written.Left, func(title string) bool { return title != "My notes" }) {
		t.Errorf("spaces left out after the backup: %v", written.Left)
	}
	// The groups do not travel with a backup, so the file of rights differs in them; every other file is the same.
	delete(before, WikiRights)
	delete(after, WikiRights)
	// No backup carries the trash, so a file the wiki had deleted (B-23: in the trash of its store) is not back.
	for name := range before {
		if strings.Contains(name, "/.archiv/dateien/") && strings.Contains(name, "-gone.pdf") {
			delete(before, name)
		}
	}
	compareFiles(t, after, before)
	// The rule on a file of the store holds again: only AB sees the manual.
	ctx := tenant.With(context.Background(), tenant.Main)
	ids := map[string]string{}
	for _, code := range []string{"AB", "GH"} {
		a, err := second.AccountByRemoteID(ctx, wikiPeople[code])
		if err != nil {
			t.Fatal(err)
		}
		ids[code] = a.ID
	}
	manual := places(t, second)["files:Company/dateien/manual.pdf"]
	for code, want := range map[string]bool{"AB": true, "GH": false} {
		if got, err := second.May(ctx, manual, ids[code], db.ActRead); err != nil || got != want {
			t.Errorf("%s reads the manual after the backup: %v %v", code, got, err)
		}
	}
	// A backup without the records gives no wiki back: that is what they carry.
	third := open(t)
	peopleIn(t, third)
	restore(t, third, backup(t, first, false), map[string]string{"Team": "uab", "Department_ XY": "ucd"})
	if got, written := exportWiki(t, third); len(got) != 0 || len(written.Left) == 0 {
		t.Errorf("without the records %d files came out, %d spaces were left", len(got), len(written.Left))
	}
	// The record of a space names where its store lay; its files are the files of the space again.
	links, err := second.AllSpaceFiles(tenant.With(context.Background(), tenant.Main))
	if err != nil || len(links) == 0 {
		t.Errorf("links of spaces to their files after the backup: %v %v", links, err)
	}
}

// TestWikiAfterBackupLinkNamed: files whose space is not there come back unlinked and are named, never linked to
// something else.
func TestWikiAfterBackupLinkNamed(t *testing.T) {
	first := open(t)
	_, person := peopleIn(t, first)
	importWikiWith(t, first, wikiCorpus(), person)
	dir := backup(t, first, true)
	second := open(t)
	root, err := os.OpenRoot(filepath.Join(dir, FilesDir))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	in, err := ReadFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	done, err := second.ImportFiles(tenant.With(context.Background(), tenant.Main), "anna", in.Roots, in.Attachments,
		func(sha string) bool { _, ok := testBlobs[sha]; return ok })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(done.Warnings, func(w string) bool { return strings.Contains(w, "the files of the space") }) {
		t.Errorf("warnings %q", done.Warnings)
	}
	if links, err := second.AllSpaceFiles(tenant.With(context.Background(), tenant.Main)); err != nil || len(links) > 0 {
		t.Errorf("links %v %v", links, err)
	}
}
