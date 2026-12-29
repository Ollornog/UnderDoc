// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// fileMarks are the marks of agents' writes in the files of a database: per file its notes, its summary and each
// version, and each attachment.
func fileMarks(t *testing.T, database *db.DB) map[string]bool {
	t.Helper()
	roots, attachments, err := database.AllFiles(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	var walk func(n *db.FileNode)
	walk = func(n *db.FileNode) {
		if n.Notes != nil {
			out[n.Title+" notes"], out[n.Title+" summary"] = n.Notes.NotesWider, n.Notes.SummaryWider
		}
		for _, v := range n.Versions {
			out[n.Title+" version "+v.Name] = v.Wider
		}
		if n.Kind != db.KindFile {
			out[n.Title+" reviewed"] = n.Reviewed
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	for _, a := range attachments {
		out["attachment "+a.Name] = a.Wider
	}
	return out
}

// TestFileMarksThroughBackup: the marks of agents' writes on files go through UnderDoc's own backup of the files
// (T-122): the notes and the summary of a file an agent wrote after reading narrower content (T-88), a version and an
// attachment it uploaded so (T-40); and a reviewed folder of files (T-35). Each comes back as it was, marked or not.
func TestFileMarksThroughBackup(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	_, person := peopleIn(t, first)
	importWikiWith(t, first, wikiCorpus(), person)
	roots, attachments, err := first.AllFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Two attachments on a page, with the blob of a file.
	page, blob := "", ""
	for _, o := range objectsByPlace(t, first) {
		if o.Kind == db.KindPage {
			page = o.ID
		}
	}
	for sha := range testBlobs {
		blob = sha
	}
	for i, name := range []string{"marked.pdf", "plain.pdf"} {
		attachments = append(attachments, db.AttachmentRecord{Attachment: db.Attachment{Page: page, ID: fmt.Sprintf("a%d", 90+i), Blob: blob,
			Size: int64(len(testBlobs[blob])), Name: name, ContentType: "application/pdf", At: time.Now(), Wider: i == 0}, AuthorLogin: "anna"})
	}
	// Some marked, some not, so a restore that marks all or none is seen.
	marked := 0
	var walk func(n *db.FileNode)
	folders := 0
	walk = func(n *db.FileNode) {
		// One folder of files reviewed (T-35), one not.
		if n.Kind == db.KindFolder {
			n.Reviewed = folders == 0
			folders++
		}
		if n.Kind == db.KindFile {
			switch marked {
			case 0:
				n.Notes = &db.FileNotes{Notes: "From the chat.", Summary: "Salaries.", NotesWider: false, SummaryWider: true}
			case 1:
				n.Notes = &db.FileNotes{Notes: "5000.", NotesWider: true}
			}
			if marked%2 == 0 && len(n.Versions) > 0 {
				n.Versions[len(n.Versions)-1].Wider = true
			}
			marked++
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	// The backup of the command line, its files written anew with the marks.
	dir := backup(t, first, true)
	if err := os.RemoveAll(filepath.Join(dir, FilesDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, FilesDir), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.OpenRoot(filepath.Join(dir, FilesDir))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	if _, err := WriteFiles(out, roots, attachments, nil, func(sha string) (io.ReadCloser, error) {
		data, ok := testBlobs[sha]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return io.NopCloser(bytes.NewReader(data)), nil
	}); err != nil {
		t.Fatal(err)
	}
	second := open(t)
	peopleIn(t, second)
	restore(t, second, dir, nil)
	// The marks the first database would hold after such writes.
	want := map[string]bool{}
	var mark func(n *db.FileNode)
	mark = func(n *db.FileNode) {
		if n.Notes != nil {
			want[n.Title+" notes"], want[n.Title+" summary"] = n.Notes.NotesWider, n.Notes.SummaryWider
		}
		for _, v := range n.Versions {
			want[n.Title+" version "+v.Name] = v.Wider
		}
		if n.Kind != db.KindFile {
			want[n.Title+" reviewed"] = n.Reviewed
		}
		for _, k := range n.Kids {
			mark(k)
		}
	}
	for _, r := range roots {
		mark(r)
	}
	for _, a := range attachments {
		want["attachment "+a.Name] = a.Wider
	}
	got := fileMarks(t, second)
	trues := 0
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: marked %v after the restore, want %v", k, got[k], w)
		}
		if w {
			trues++
		}
	}
	if trues < 5 || folders < 2 || len(got) != len(want) {
		t.Errorf("%d marks of %d, after the restore %d", trues, len(want), len(got))
	}
}
