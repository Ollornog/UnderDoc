// SPDX-License-Identifier: MIT

package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/store"
)

// TestImportZip (T-111): a zip becomes a folder of pages with its pictures under an object the owner may create in;
// someone who may not, a password typed as text, and pictures without a content store import nothing.
func TestImportZip(t *testing.T) {
	ctx := inMain()
	database, url := database(t)
	anna := account.User{ID: "u-anna", Login: "anna"}
	if err := database.SeeAccount(ctx, account.User{ID: "u-bob", Login: "bob", Name: "Bob"}); err != nil {
		t.Fatal(err)
	}
	team, err := database.CreateCollection(ctx, anna, "Team", "")
	if err != nil {
		t.Fatal(err)
	}
	write := func(files map[string]string) string {
		t.Helper()
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for name, content := range files {
			w, _ := z.Create(name)
			_, _ = w.Write([]byte(content))
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(t.TempDir(), "docs.zip")
		if err := os.WriteFile(name, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	pictured := write(map[string]string{"Docs/A.md": "# A\n\n![x](x.png)\n", "Docs/x.png": "\x89PNG\r\n\x1a\nx"})
	stored := t.TempDir()
	t.Setenv("UNDERDOC_DATABASE_URL", url)

	t.Setenv("UNDERDOC_STORE_DIR", "")
	if code, _, errOut := runCommand(t, "import", "--into", team.ID, "--owner", "anna", pictured); code != 1 || !strings.Contains(errOut, "UNDERDOC_STORE_DIR") {
		t.Errorf("pictures without a store: %d %q", code, errOut)
	}
	t.Setenv("UNDERDOC_STORE_DIR", stored)
	// Bob reads the team but may not create in it.
	if _, err := database.SetAccess(ctx, team.ID, db.Actor{ID: anna.ID, Admin: true}, "read"); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCommand(t, "import", "--into", team.ID, "--owner", "bob", pictured); code != 1 || !strings.Contains(errOut, "may not change") {
		t.Errorf("who may not create there: %d %q", code, errOut)
	}
	typed := write(map[string]string{"R.md": "# R\n\nRouter password: Sommer2026x\n"})
	if code, _, errOut := runCommand(t, "import", "--into", team.ID, "--owner", "anna", typed, "Net"); code != 1 || !strings.Contains(errOut, "R.md") || strings.Contains(errOut, "Sommer2026x") {
		t.Errorf("a password typed as text: %d %q", code, errOut)
	}
	kids, err := database.Children(ctx, team.ID, anna.ID)
	if err != nil || len(kids) != 0 {
		t.Fatalf("something came in: %v %v", kids, err)
	}
	if code, _, errOut := runCommand(t, "import", "--into", team.ID, "--plain", "--owner", "anna", typed, "Net"); code != 0 {
		t.Errorf("named plain: %d %q", code, errOut)
	}
	code, stdout, errOut := runCommand(t, "import", "--into="+team.ID, "--owner", "anna", pictured)
	if code != 0 || !strings.Contains(stdout, `2 objects and 1 pictures into "Docs"`) {
		t.Fatalf("import: %d %q %q", code, stdout, errOut)
	}
	kids, err = database.Children(ctx, team.ID, anna.ID)
	if err != nil || len(kids) != 2 {
		t.Fatalf("the folders: %v %v", kids, err)
	}
	pages, err := database.Children(ctx, kids[1].ID, anna.ID)
	if err != nil || len(pages) != 1 {
		t.Fatalf("the page: %v %v", pages, err)
	}
	list, err := database.Attachments(ctx, pages[0].ID, anna.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("the picture: %v %v", list, err)
	}
	s, _ := store.Open(stored)
	if !s.Has("main", list[0].Blob) {
		t.Error("the picture is not in the store")
	}
	if code, _, errOut := runCommand(t, "import", "--into", team.ID, "--owner", "anna"); code != 2 || !strings.Contains(errOut, "usage:") {
		t.Errorf("no zip: %d %q", code, errOut)
	}
}

// A large import brings the statistics up to date at most once in ten minutes (review of T-80): the second large
// import right after the first holds and says why the statistics follow later, as a warning, with exit code 0.
func TestASecondLargeImportWarns(t *testing.T) {
	ctx := inMain()
	database, url := database(t)
	anna := account.User{ID: "u-anna", Login: "anna"}
	team, err := database.CreateCollection(ctx, anna, "Team", "")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := range db.AnalyzeAfter {
		w, _ := z.Create(fmt.Sprintf("Many/P%d.md", i))
		_, _ = fmt.Fprintf(w, "# P%d\n", i)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "many.zip")
	if err := os.WriteFile(name, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNDERDOC_DATABASE_URL", url)
	t.Setenv("UNDERDOC_STORE_DIR", t.TempDir())
	if code, _, errOut := runCommand(t, "import", "--into", team.ID, "--owner", "anna", name, "One"); code != 0 || strings.Contains(errOut, "statistics") {
		t.Fatalf("the first large import: %d %q", code, errOut)
	}
	if code, _, errOut := runCommand(t, "import", "--into", team.ID, "--owner", "anna", name, "Two"); code != 0 || !strings.Contains(errOut, "warning: the statistics of the database were brought up to date less than 10 minutes ago") {
		t.Errorf("the second large import: %d %q", code, errOut)
	}
}
