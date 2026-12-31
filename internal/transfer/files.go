// SPDX-License-Identifier: MIT

package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/store"
)

// The files of a backup (docs/files.md): the view Files as real files, each file in its current version under its
// folders, and a manifest that keeps what files cannot say: IDs, roots, owners, every version, and the attachments of
// pages. Content the real files do not hold, older versions and attachments, lies under BlobsDir by its hash.

// FilesDir is the directory of a full export that holds the files.
const FilesDir = "files"

// FilesManifest is the manifest at the root of FilesDir.
const FilesManifest = ".underdoc-files.yaml"

// BlobsDir holds, below FilesDir, the content that no real file holds, each by its SHA-256.
const BlobsDir = ".blobs"

type filesManifest struct {
	Format      int              `yaml:"format"`
	Roots       []fileNode       `yaml:"roots"`
	Attachments []attachmentMeta `yaml:"attachments,omitempty"`
	// Tools are the web tools of the collections and folders of the documents (T-60), their content under BlobsDir.
	Tools []backupTool `yaml:"tools,omitempty"`
}

type fileNode struct {
	ID          string        `yaml:"id"`
	Kind        string        `yaml:"kind"`
	Title       string        `yaml:"title"`
	Description string        `yaml:"description,omitempty"`
	Owner       string        `yaml:"owner,omitempty"`
	Access      string        `yaml:"access,omitempty"`
	Private     bool          `yaml:"private,omitempty"`
	Tags        []string      `yaml:"tags,omitempty,flow"`
	Role        string        `yaml:"role,omitempty"`
	Login       string        `yaml:"login,omitempty"`
	Writers     string        `yaml:"writers,omitempty"`
	Quota       *int64        `yaml:"quota,omitempty"`
	Path        string        `yaml:"path,omitempty"`
	Versions    []versionMeta `yaml:"versions,omitempty"`
	Tables      []tableMeta   `yaml:"tables,omitempty"`
	// Rights are the entries beyond the role of the tenant (T-15); Inherit is false where the object breaks the
	// inheritance of roles.
	Rights  []rightsEntry `yaml:"rights,omitempty"`
	Inherit *bool         `yaml:"inherit,omitempty"`
	// Space is, on a root, the collection of the documents whose files it is ("files of this space").
	Space string `yaml:"space,omitempty"`
	// Source is where the object came from (T-28, T-56), the record of import_sources as the database keeps it.
	Source string `yaml:"source,omitempty"`
	// Notes are the notes and the summary of a file (T-59).
	Notes *notesMeta `yaml:"notes,omitempty"`
	// Reviewed marks a reviewed folder (T-35, T-122).
	Reviewed bool `yaml:"reviewed,omitempty"`
	// Writing is who writes a root or folder, where a mode is set on it (T-187).
	Writing string     `yaml:"writing,omitempty"`
	Kids    []fileNode `yaml:"kids,omitempty"`
}

// notesMeta are the notes and the summary of a file (T-59): summary_for is the SHA-256 of the version the summary was
// written for, and the kept marks name a field an import left in the record of its source.
type notesMeta struct {
	Notes       string `yaml:"notes,omitempty"`
	Summary     string `yaml:"summary,omitempty"`
	SummaryAI   bool   `yaml:"summary_ai,omitempty"`
	SummaryFor  string `yaml:"summary_for,omitempty"`
	NotesKept   bool   `yaml:"notes_kept,omitempty"`
	SummaryKept bool   `yaml:"summary_kept,omitempty"`
	// NotesWider and SummaryWider are the marks of an agent's change after it read what fewer may read (T-88), carried so a
	// restore keeps them until a person checks the field (T-122).
	NotesWider   bool      `yaml:"notes_wider,omitempty"`
	SummaryWider bool      `yaml:"summary_wider,omitempty"`
	By           string    `yaml:"by,omitempty"`
	At           time.Time `yaml:"at"`
}

// tableMeta is a table of a spreadsheet with its ID (ADR-31); where it was last found is looked for anew after import.
type tableMeta struct {
	ID          string   `yaml:"id"`
	Kind        string   `yaml:"kind"`
	Sheet       string   `yaml:"sheet"`
	SheetNumber int      `yaml:"sheet_number,omitempty"`
	Range       string   `yaml:"range,omitempty"`
	Name        string   `yaml:"name,omitempty"`
	Head        bool     `yaml:"head,omitempty"`
	Anchor      []string `yaml:"anchor,omitempty,flow"`
}

type versionMeta struct {
	Number int       `yaml:"number"`
	SHA256 string    `yaml:"sha256"`
	Size   int64     `yaml:"size"`
	Name   string    `yaml:"name"`
	Type   string    `yaml:"type"`
	Author string    `yaml:"author,omitempty"`
	At     time.Time `yaml:"at"`
	// Wider is the mark of a version an agent uploaded after reading what fewer may read (T-40), kept by a restore (T-122).
	Wider bool `yaml:"wider,omitempty"`
}

type attachmentMeta struct {
	Page   string    `yaml:"page"`
	ID     string    `yaml:"id"`
	Name   string    `yaml:"name"`
	SHA256 string    `yaml:"sha256"`
	Size   int64     `yaml:"size"`
	Type   string    `yaml:"type"`
	Author string    `yaml:"author,omitempty"`
	At     time.Time `yaml:"at"`
	// Wider is the mark of an attachment an agent uploaded after reading what fewer may read (T-40, T-122).
	Wider bool `yaml:"wider,omitempty"`
}

// OpenBlob opens a blob of the content store by its hash.
type OpenBlob func(sha string) (io.ReadCloser, error)

// WrittenFiles says what WriteFiles wrote.
type WrittenFiles struct {
	Roots, Files, Blobs, Tools int
	// Warnings name what the backup leaves out: the proposals of agents on files and folders (T-124), whose bytes no
	// file of it carries.
	Warnings []string
}

// WriteFiles writes the files into dir, below which nothing may be yet: each root as a directory, each file in its
// current version, the manifest, and every other version and attachment under BlobsDir, each blob once. The web tools
// (db.AllTools, T-60) go into the manifest, their files under BlobsDir.
func WriteFiles(dir *os.Root, roots []*db.FileNode, attachments []db.AttachmentRecord, tools map[string][]db.ToolRecord, open OpenBlob) (WrittenFiles, error) {
	var done WrittenFiles
	written := map[string]bool{}
	writeBlob := func(sha string) error {
		if written[sha] {
			return nil
		}
		written[sha] = true
		done.Blobs++
		return copyBlob(dir, path.Join(BlobsDir, sha), sha, open)
	}
	var walk func(n *db.FileNode, at string, names *namer) (fileNode, error)
	walk = func(n *db.FileNode, at string, names *namer) (fileNode, error) {
		out := fileNode{ID: n.ID, Kind: n.Kind, Title: n.Title, Description: n.Description, Owner: n.OwnerLogin, Access: n.Access, Private: n.Private,
			Tags: n.Tags, Role: n.Role, Login: n.Login, Writers: n.Writers, Rights: rightsOut(n.Entries), Inherit: inheritOf(n.Object),
			Space: n.Space, Source: string(n.Source), Reviewed: n.Reviewed, Writing: n.Writing}
		if n.Role != "" && n.Quota >= 0 {
			quota := n.Quota
			out.Quota = &quota
		}
		name := names.take(n.Title)
		here := path.Join(at, name)
		if n.Waiting > 0 {
			done.Warnings = append(done.Warnings, fmt.Sprintf("%s: %d proposals of agents wait on it; the backup does not carry them", here, n.Waiting))
		}
		if n.Kind == db.KindFile {
			out.Path = here
			if x := n.Notes; x != nil && !x.Empty() {
				out.Notes = &notesMeta{Notes: x.Notes, Summary: x.Summary, SummaryAI: x.SummaryAI, SummaryFor: x.SummaryFor, NotesKept: x.NotesKept,
					SummaryKept: x.SummaryKept, NotesWider: x.NotesWider, SummaryWider: x.SummaryWider, By: x.ChangedBy, At: x.Changed.UTC()}
			}
			for _, t := range n.Tables {
				out.Tables = append(out.Tables, tableMeta{ID: t.ID, Kind: t.Kind, Sheet: t.Sheet, SheetNumber: t.SheetNumber, Range: t.Range,
					Name: t.Name, Head: t.Head, Anchor: t.Anchor})
			}
			for i, v := range n.Versions {
				out.Versions = append(out.Versions, versionMeta{Number: v.Number, SHA256: v.Blob, Size: v.Size, Name: v.Name, Type: v.ContentType,
					Author: v.Author, At: v.At.UTC(), Wider: v.Wider})
				if i == len(n.Versions)-1 {
					if err := copyBlob(dir, here, v.Blob, open); err != nil {
						return out, err
					}
					done.Files++
				} else if err := writeBlob(v.Blob); err != nil {
					return out, err
				}
			}
			return out, nil
		}
		if err := dir.MkdirAll(here, 0o755); err != nil {
			return out, err
		}
		kids := newNamer()
		for _, k := range n.Kids {
			child, err := walk(k, here, kids)
			if err != nil {
				return out, err
			}
			out.Kids = append(out.Kids, child)
		}
		return out, nil
	}
	m := filesManifest{Format: Format}
	top := newNamer(BlobsDir)
	for _, r := range roots {
		node, err := walk(r, "", top)
		if err != nil {
			return done, err
		}
		m.Roots = append(m.Roots, node)
		done.Roots++
	}
	for _, a := range attachments {
		m.Attachments = append(m.Attachments, attachmentMeta{Page: a.Page, ID: a.ID, Name: a.Name, SHA256: a.Blob, Size: a.Size, Type: a.ContentType,
			Author: a.AuthorLogin, At: a.At.UTC(), Wider: a.Wider})
		if err := writeBlob(a.Blob); err != nil {
			return done, err
		}
	}
	var err error
	if m.Tools, err = backupTools(tools, writeBlob); err != nil {
		return done, err
	}
	done.Tools = len(m.Tools)
	data, err := yaml.Marshal(m)
	if err != nil {
		return done, err
	}
	return done, dir.WriteFile(FilesManifest, data, 0o644)
}

// copyBlob writes a blob to name below dir, checking on the way that it is what its hash says.
func copyBlob(dir *os.Root, name, sha string, open OpenBlob) error {
	if parent := path.Dir(name); parent != "." {
		if err := dir.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	in, err := open(sha)
	if err != nil {
		return fmt.Errorf("blob %s: %w", sha, err)
	}
	defer func() { _ = in.Close() }()
	out, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sha {
		return fmt.Errorf("blob %s: the store holds content with hash %s", sha, got)
	}
	return nil
}

// FilesToImport is what ReadFiles found.
type FilesToImport struct {
	Roots       []*db.FileNode
	Attachments []db.AttachmentRecord
	// Sources names, for each hash, the files below the directory that hold that content: an older version or attachment
	// under BlobsDir, and each file whose current version it is.
	Sources map[string][]string
	// Tools are the web tools by the ID of the collection or folder they belong to (T-60).
	Tools map[string][]db.ImportedTool
}

// ReadFiles reads the manifest of a directory written by WriteFiles, and where the content of each version and
// attachment lies. Paths come only from the manifest and are opened below dir, so none leads outside it.
func ReadFiles(dir *os.Root) (FilesToImport, error) {
	var in FilesToImport
	data, err := fs.ReadFile(dir.FS(), FilesManifest)
	if err != nil {
		return in, fmt.Errorf("%s: %w", FilesManifest, err)
	}
	var m filesManifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return in, fmt.Errorf("%s: %w", FilesManifest, err)
	}
	if m.Format != Format {
		return in, fmt.Errorf("%s: format %d, this version reads %d", FilesManifest, m.Format, Format)
	}
	in.Sources = map[string][]string{}
	source := func(sha, current string) {
		if _, ok := in.Sources[sha]; !ok {
			in.Sources[sha] = nil
			if _, err := dir.Stat(path.Join(BlobsDir, sha)); err == nil {
				in.Sources[sha] = []string{path.Join(BlobsDir, sha)}
			}
		}
		if current != "" {
			in.Sources[sha] = append(in.Sources[sha], current)
		}
	}
	var walk func(f fileNode) (*db.FileNode, error)
	walk = func(f fileNode) (*db.FileNode, error) {
		n := &db.FileNode{Object: db.Object{ID: f.ID, Kind: f.Kind, Title: f.Title, Description: f.Description, Access: f.Access, Private: f.Private,
			Tags: f.Tags}, OwnerLogin: f.Owner, Role: f.Role, Login: f.Login, Writers: f.Writers, Quota: -1}
		if f.Quota != nil {
			n.Quota = *f.Quota
		}
		var problems []string
		if n.Entries, problems = rightsIn(f.Rights); len(problems) > 0 {
			return nil, fmt.Errorf("%s: %s", f.ID, problems[0])
		}
		n.Breaks = f.Inherit != nil && !*f.Inherit
		n.Space = f.Space
		n.Reviewed = f.Reviewed
		n.Writing = f.Writing
		if f.Source != "" {
			if len(f.Source) > db.MaxSource || !json.Valid([]byte(f.Source)) {
				return nil, fmt.Errorf("%s: the record of where it came from is no JSON or larger than %d MiB", f.ID, db.MaxSource>>20)
			}
			n.Source = []byte(f.Source)
		}
		for i, v := range f.Versions {
			if !store.ValidHash(v.SHA256) {
				return nil, fmt.Errorf("%s: version %d has no valid hash", f.ID, v.Number)
			}
			current := ""
			if i == len(f.Versions)-1 {
				current = f.Path
			}
			source(v.SHA256, current)
			n.Versions = append(n.Versions, db.FileVersion{Number: v.Number, Blob: v.SHA256, Size: v.Size, Name: v.Name, ContentType: v.Type,
				Author: v.Author, At: v.At, Wider: v.Wider})
		}
		if x := f.Notes; x != nil && f.Kind == db.KindFile {
			n.Notes = &db.FileNotes{Notes: x.Notes, Summary: x.Summary, SummaryAI: x.SummaryAI, SummaryFor: x.SummaryFor, NotesKept: x.NotesKept,
				SummaryKept: x.SummaryKept, NotesWider: x.NotesWider, SummaryWider: x.SummaryWider, ChangedBy: x.By, Changed: x.At}
		}
		for _, t := range f.Tables {
			n.Tables = append(n.Tables, db.FileTable{ID: t.ID, Kind: t.Kind, Sheet: t.Sheet, SheetNumber: t.SheetNumber, Range: t.Range,
				Name: t.Name, Head: t.Head, Anchor: t.Anchor})
		}
		for _, k := range f.Kids {
			kid, err := walk(k)
			if err != nil {
				return nil, err
			}
			n.Kids = append(n.Kids, kid)
		}
		return n, nil
	}
	for _, r := range m.Roots {
		root, err := walk(r)
		if err != nil {
			return in, err
		}
		in.Roots = append(in.Roots, root)
	}
	for _, a := range m.Attachments {
		if !store.ValidHash(a.SHA256) {
			return in, fmt.Errorf("attachment %s of page %s has no valid hash", a.ID, a.Page)
		}
		source(a.SHA256, "")
		in.Attachments = append(in.Attachments, db.AttachmentRecord{Attachment: db.Attachment{Page: a.Page, ID: a.ID, Blob: a.SHA256, Size: a.Size,
			Name: a.Name, ContentType: a.Type, At: a.At, Wider: a.Wider}, AuthorLogin: a.Author})
	}
	if in.Tools, err = toolsOfBackup(m.Tools, source); err != nil {
		return in, err
	}
	for sha, paths := range in.Sources {
		if len(paths) == 0 {
			return in, fmt.Errorf("the content of %s is missing", sha)
		}
		for _, p := range paths {
			if _, err := dir.Stat(p); err != nil {
				return in, fmt.Errorf("the content of %s is missing: %w", sha, err)
			}
		}
	}
	return in, nil
}
