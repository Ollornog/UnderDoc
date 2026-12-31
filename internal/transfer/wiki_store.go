// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/id"
	"github.com/Ollornog/UnderDoc/internal/plain"
)

// The file store of a space of a team wiki (T-28, docs/export.md#the-file-store-of-a-wiki): spaces/<dir>/store/ holds
// meta.json, the files in their folders (dateien, rohdaten, skripte, tmp), earlier versions in .archiv/<folder>/ named
// <YYYYMMDD-hhmmss>[a-z]-<name> with a sidecar <same>.json, and the web tools in tools/. It becomes a root of the view
// Files, linked as the files of the space: each folder a folder, each file a file with its earlier versions, its
// description and tags from meta.json. Everything else of the store comes in as files at its path. meta.json and the
// sidecars are kept as they came, and the export writes them back as they were where nothing changed, else as the wiki
// writes them: encoding/json with the fields below, in their order.

const (
	storeMeta    = "meta.json"
	storeArchive = ".archiv"
	storeText    = ".text"
	// metaTime is how the wiki writes when a file was made, in the time of its server.
	metaTime = "2006-01-02 15:04"
	// stampTime is how the wiki names an archived version.
	stampTime = "20060102-150405"
)

// storeFolders are the folders of a store that meta.json describes.
var storeFolders = []string{"dateien", "rohdaten", "skripte", "tmp"}

// archived reads the name of an archived version: its stamp, a letter where two came in the same second, its name.
var archived = regexp.MustCompile(`^([0-9]{8}-[0-9]{6})([a-z]?)-(.+)$`)

// wikiFileMeta is an entry of meta.json: the fields in the order and with the names the wiki writes, so that
// encoding/json writes the same bytes.
type wikiFileMeta struct {
	Folder      string   `json:"ordner"`
	Name        string   `json:"name"`
	Size        int64    `json:"groesse"`
	SHA256      string   `json:"sha256"`
	By          string   `json:"von"`
	Created     string   `json:"erstellt"`
	Expires     string   `json:"ablauf,omitempty"`
	Description string   `json:"beschreibung,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Notes       string   `json:"notizen,omitempty"`
	Summary     string   `json:"zusammenfassung,omitempty"`
	SummaryAI   bool     `json:"zus_ki,omitempty"`
	SummaryFor  string   `json:"zus_fuer,omitempty"`
	Profile     string   `json:"steckbrief,omitempty"`
	Parts       int      `json:"teile,omitempty"`
	TextError   string   `json:"text_fehler,omitempty"`
}

func (m wikiFileMeta) key() string { return m.Folder + "/" + m.Name }

// storeSource is the record of the root of a store: meta.json as it came, and its entries as read.
type storeSource struct {
	Store   bool           `json:"store"`
	Meta    []byte         `json:"meta,omitempty"`
	HasMeta bool           `json:"has_meta,omitempty"`
	Entries []wikiFileMeta `json:"entries,omitempty"`
}

// fileSource is the record of a file or folder of a store: its path there, its entry, and its versions from .archiv.
type fileSource struct {
	Path    string           `json:"path"`
	Entry   *wikiFileMeta    `json:"entry,omitempty"`
	Archive []archiveVersion `json:"archive,omitempty"`
}

// archiveVersion is an earlier version that came from .archiv: its number among the versions of the file, the name it had
// there, and its sidecar as it came (none where it had none).
type archiveVersion struct {
	Number  int    `json:"number"`
	Name    string `json:"name"`
	Sidecar []byte `json:"sidecar,omitempty"`
	SHA256  string `json:"sha256"`
}

// Blob is a content of the store a wiki brings: its hash and where it lies in the directory of the import.
type Blob struct {
	SHA256, Path string
}

// storeFile is a file of a store while it is read.
type storeFile struct {
	path    string // in the store
	node    *db.FileNode
	src     fileSource
	archive []archivedFile
}

type archivedFile struct {
	name, stamp, letter string
	full                string
	sidecar             []byte
}

// storeLeftOut tells why the import leaves a path of a store out (relative to the store; dir for a directory), "" where
// it reads it. It is the one rule for the import and for the comparison with the source (B-22), so the comparison never
// counts as missing what the import leaves out on purpose.
func storeLeftOut(rel string, dir bool) string {
	if dir && (rel == storeText || strings.HasPrefix(rel, storeText+"/")) {
		return "derived text is drawn anew here, it was left out"
	}
	return ""
}

// readStore reads the store of a space into a root of the view Files, with the IDs its links need given here.
func (r *wikiReader) readStore(a *wikiArea, dir string, login func(code string) string) (*db.FileNode, error) {
	root := &db.FileNode{Object: db.Object{ID: id.New(), Kind: db.KindCollection, Title: a.meta.Title}}
	src := storeSource{Store: true}
	folders := map[string]*db.FileNode{"": root}
	byPath := map[string]*storeFile{}
	var archive []archivedFile
	// folder is the folder at a path of the store, made with the folders above it where it is not there yet.
	var folder func(p string) *db.FileNode
	folder = func(p string) *db.FileNode {
		if p == "." || p == "" {
			return root
		}
		if f := folders[p]; f != nil {
			return f
		}
		parent := folder(path.Dir(p))
		source, _ := json.Marshal(fileSource{Path: p})
		f := &db.FileNode{Object: db.Object{ID: id.New(), Kind: db.KindFolder, Title: path.Base(p)}, Source: source}
		parent.Kids = append(parent.Kids, f)
		folders[p] = f
		a.files[strings.ToLower(path.Join("ablage", p))] = f
		return f
	}
	// file reads a file of the store at its path.
	file := func(full, rel string) error {
		f, err := r.storeFile(full, rel)
		if err != nil {
			return err
		}
		parent := folder(path.Dir(rel))
		parent.Kids = append(parent.Kids, f.node)
		byPath[rel] = f
		a.files[strings.ToLower(path.Join("ablage", rel))] = f.node
		return nil
	}
	var toolPaths []string
	err := fs.WalkDir(r.fsys, dir, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(full, dir), "/")
		switch {
		case rel == "":
			return nil
		case d.IsDir():
			if why := storeLeftOut(rel, true); why != "" {
				r.warn(full, why)
				return fs.SkipDir
			}
			return nil
		case !d.Type().IsRegular():
			r.warn(full, "left out, only regular files and directories are read")
			return nil
		case rel == storeMeta:
			data, err := fs.ReadFile(r.fsys, full)
			if err != nil {
				return err
			}
			src.Meta, src.HasMeta = data, true
			if err := json.Unmarshal(data, &src.Entries); err != nil {
				r.warn(full, "not readable as the list of the store, it is kept as it is: "+err.Error())
				src.Entries = nil
			}
			return nil
		}
		if parts := strings.SplitN(rel, "/", 3); len(parts) == 3 && parts[0] == storeArchive {
			if m := archived.FindStringSubmatch(parts[2]); m != nil && !strings.HasSuffix(parts[2], ".json") {
				archive = append(archive, archivedFile{name: path.Join(parts[1], m[3]), stamp: m[1], letter: m[2], full: full})
				return nil
			}
		}
		// The web tools are read once every path below tools/ is known (wiki_tools.go).
		if strings.HasPrefix(rel, storeTools+"/") {
			toolPaths = append(toolPaths, rel)
			return nil
		}
		return file(full, rel)
	})
	if err != nil {
		return nil, err
	}
	tools, left, err := r.readTools(dir, toolPaths)
	if err != nil {
		return nil, err
	}
	a.tools = tools
	for _, rel := range left {
		if err := file(path.Join(dir, rel), rel); err != nil {
			return nil, err
		}
	}
	// An archived version is an earlier version of the file of its name where there is one. Else the wiki deleted that
	// file, which keeps what it deletes: its versions come in as one file in the trash of the store, at its place, so it
	// can be brought back and is not seen again (B-23). Either way its sidecar goes with it, out of the tree.
	slices.SortFunc(archive, func(x, y archivedFile) int {
		return cmp.Or(cmp.Compare(x.stamp, y.stamp), cmp.Compare(x.letter, y.letter))
	})
	deleted := map[string]*storeFile{}
	for _, v := range archive {
		sidecarPath := v.full + ".json"
		sidecarRel := strings.TrimPrefix(strings.TrimPrefix(sidecarPath, dir), "/")
		sidecar, err := fs.ReadFile(r.fsys, sidecarPath)
		if err != nil {
			sidecar = nil
		}
		v.sidecar = sidecar
		if sidecar != nil {
			delete(byPath, sidecarRel)
			r.dropStoreFile(root, sidecarRel)
		} else {
			r.warn(v.full, "an archived version without its sidecar, it comes in dated by its name and by whoever imports")
		}
		if f := byPath[v.name]; f != nil {
			f.archive = append(f.archive, v)
			continue
		}
		f := deleted[v.name]
		if f == nil {
			f = &storeFile{path: v.name, src: fileSource{Path: v.name}}
			deleted[v.name] = f
		}
		f.archive = append(f.archive, v)
	}
	r.dropEmptyArchive(a, root)
	entries := map[string]*wikiFileMeta{}
	for i := range src.Entries {
		entries[src.Entries[i].key()] = &src.Entries[i]
	}
	for _, rel := range slices.Sorted(mapKeys(byPath)) {
		f := byPath[rel]
		folderName, _, nested := strings.Cut(rel, "/")
		described := slices.Contains(storeFolders, folderName) && !strings.Contains(strings.TrimPrefix(rel, folderName+"/"), "/") && nested
		if e := entries[rel]; e != nil {
			f.src.Entry = e
			r.describe(f.node, rel, e)
			if e.SHA256 != "" && e.SHA256 != f.node.Versions[0].Blob {
				r.warn(rel, "the hash in the list of the store is not the one of the file")
			}
			f.node.Versions[0].Author = login(e.By)
			if at, err := time.ParseInLocation(metaTime, e.Created, berlin()); err == nil {
				f.node.Versions[0].At = at
			}
			if f.node.Notes != nil {
				f.node.Notes.ChangedBy, f.node.Notes.Changed = f.node.Versions[0].Author, f.node.Versions[0].At
			}
			delete(entries, rel)
		} else if described && src.HasMeta {
			r.warn(rel, "a file the list of the store does not name")
		}
		// Earlier versions first, the file as it is last.
		current := f.node.Versions[0]
		versions, err := r.archivedVersions(f, dir, login)
		if err != nil {
			return nil, err
		}
		current.Number = len(versions) + 1
		f.node.Versions = append(versions, current)
		source, err := json.Marshal(f.src)
		if err != nil {
			return nil, err
		}
		f.node.Source = source
	}
	// The files the wiki deleted, each with every version it kept, in the trash at their place; the owner of the space
	// deleted them, and the time of the trash runs from the import (importFilesIn).
	for _, name := range slices.Sorted(mapKeys(deleted)) {
		f := deleted[name]
		versions, err := r.archivedVersions(f, dir, login)
		if err != nil {
			return nil, err
		}
		f.node = &db.FileNode{Object: db.Object{ID: id.New(), Kind: db.KindFile, Title: path.Base(name)}, Versions: versions,
			Trashed: true}
		if _, err := db.CleanFileName(f.node.Title); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		// What its last sidecar says of it comes along, so it comes back from the trash as the wiki had it (B-26): its
		// description, tags, notes and summary. The sidecars themselves stay in its record, for the export.
		var meta wikiFileMeta
		if last := f.archive[len(f.archive)-1]; last.sidecar != nil && json.Unmarshal(last.sidecar, &meta) == nil {
			r.describe(f.node, name, &meta)
			if f.node.Notes != nil {
				v := versions[len(versions)-1]
				f.node.Notes.ChangedBy, f.node.Notes.Changed = v.Author, v.At
			}
		}
		if f.node.Source, err = json.Marshal(f.src); err != nil {
			return nil, err
		}
		parent := folder(path.Dir(name))
		parent.Kids = append(parent.Kids, f.node)
		r.warn(path.Join(dir, name), fmt.Sprintf("deleted in the wiki, it comes in the trash of the store with %d versions", len(versions)))
	}
	for _, key := range slices.Sorted(mapKeys(entries)) {
		r.warn(key, "the list of the store names a file that is not there")
	}
	source, err := json.Marshal(src)
	if err != nil {
		return nil, err
	}
	root.Source = source
	a.store = byPath
	return root, nil
}

// describe gives a file of a store what an entry of its list (or a sidecar, the same form) says of it: its description,
// its tags where UnderDoc can keep them as they are, its notes and summary.
func (r *wikiReader) describe(n *db.FileNode, rel string, e *wikiFileMeta) {
	n.Description = e.Description
	if clean, err := db.CleanTags(e.Tags); err == nil && slices.Equal(clean, e.Tags) {
		n.Tags = e.Tags
	} else if len(e.Tags) > 0 {
		r.warn(rel, "its tags are kept in the store only, UnderDoc cannot keep them as they are")
	}
	n.Notes = r.storeNotes(rel, e)
}

// storeNotes are the notes and the summary of a file from its entry in the list of the store (T-59), nil where it has
// none. A field that looks like a password stays in the record of the store only and is never shown (kept), as does a
// summary whose version is named in a way UnderDoc cannot keep.
func (r *wikiReader) storeNotes(rel string, e *wikiFileMeta) *db.FileNotes {
	n := &db.FileNotes{Notes: e.Notes, Summary: e.Summary, SummaryAI: e.SummaryAI, SummaryFor: e.SummaryFor}
	if looksLikePassword(n.Notes) {
		n.Notes, n.NotesKept = "", true
		r.warn(rel, "its notes hold what looks like a password; they stay in the record of the store only, never shown")
	}
	if looksLikePassword(n.Summary) || len(n.SummaryFor) > maxSummaryFor {
		n.Summary, n.SummaryAI, n.SummaryFor, n.SummaryKept = "", false, "", true
		r.warn(rel, "its summary holds what looks like a password or names its version in a way UnderDoc cannot keep; it stays in the record of the store only, never shown")
	}
	if n.Empty() {
		return nil
	}
	return n
}

// maxSummaryFor is the longest name of the version of a summary that UnderDoc keeps (migration 064).
const maxSummaryFor = 200

// notesOut puts the notes and the summary of a file as UnderDoc has them into its entry in the list of the store (T-59):
// a field kept in the record of the store only stays as it came.
func notesOut(e *wikiFileMeta, n *db.FileNotes) {
	if n == nil {
		return
	}
	if !n.NotesKept {
		e.Notes = n.Notes
	}
	if !n.SummaryKept {
		e.Summary, e.SummaryAI, e.SummaryFor = n.Summary, n.SummaryAI, n.SummaryFor
	}
}

// dropStoreFile takes a file read as a file of its own out of the tree again: a sidecar that turned out to belong to an
// archived version.
// archivedVersions are the versions a file brings from the archive of its store, oldest first, numbered from 1; each is
// by whom and when its sidecar says, else by whoever imports at the time of its name. They go into the record of the file
// with the names they had, so an export writes them back there.
func (r *wikiReader) archivedVersions(f *storeFile, dir string, login func(code string) string) ([]db.FileVersion, error) {
	var versions []db.FileVersion
	for i, v := range f.archive {
		g, err := r.storeFile(v.full, v.name)
		if err != nil {
			return nil, err
		}
		version := g.node.Versions[0]
		version.Number, version.Name = i+1, path.Base(v.name)
		var meta wikiFileMeta
		if v.sidecar != nil && json.Unmarshal(v.sidecar, &meta) == nil {
			version.Author = login(meta.By)
			if at, err := time.ParseInLocation(metaTime, meta.Created, berlin()); err == nil {
				version.At = at
			}
		}
		if version.At.IsZero() {
			version.At, _ = time.ParseInLocation(stampTime, v.stamp, berlin())
		}
		versions = append(versions, version)
		f.src.Archive = append(f.src.Archive, archiveVersion{Number: i + 1, Name: strings.TrimPrefix(strings.TrimPrefix(v.full, dir), "/"),
			Sidecar: v.sidecar, SHA256: version.Blob})
	}
	return versions, nil
}

// dropEmptyArchive takes the folders of the archive of a store out that hold nothing once its versions went to their
// files (B-23): the archive is no folder to see, only what lies in it beside the versions stays one.
func (r *wikiReader) dropEmptyArchive(a *wikiArea, root *db.FileNode) {
	var prune func(n *db.FileNode, at string) bool
	prune = func(n *db.FileNode, at string) bool {
		kept := n.Kids[:0]
		for _, k := range n.Kids {
			p := path.Join(at, k.Title)
			if k.Kind == db.KindFolder && prune(k, p) {
				delete(a.files, strings.ToLower(path.Join("ablage", p)))
				continue
			}
			kept = append(kept, k)
		}
		n.Kids = kept
		return len(kept) == 0
	}
	for i, k := range root.Kids {
		if k.Kind == db.KindFolder && k.Title == storeArchive {
			if prune(k, storeArchive) {
				delete(a.files, strings.ToLower(path.Join("ablage", storeArchive)))
				root.Kids = append(root.Kids[:i], root.Kids[i+1:]...)
			}
			return
		}
	}
}

func (r *wikiReader) dropStoreFile(root *db.FileNode, rel string) {
	var walk func(n *db.FileNode) bool
	walk = func(n *db.FileNode) bool {
		for i, k := range n.Kids {
			var s fileSource
			if json.Unmarshal(k.Source, &s) == nil && s.Path == rel && k.Kind == db.KindFile {
				n.Kids = append(n.Kids[:i], n.Kids[i+1:]...)
				return true
			}
			if walk(k) {
				return true
			}
		}
		return false
	}
	walk(root)
}

// storeFile reads one file of a store: its content goes to the content store by its hash.
func (r *wikiReader) storeFile(full, rel string) (*storeFile, error) {
	f, err := r.fsys.Open(full)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	h.Write(head)
	size, err := io.Copy(h, f)
	if err != nil {
		return nil, err
	}
	size += int64(n)
	sha := hex.EncodeToString(h.Sum(nil))
	name := path.Base(rel)
	if _, err := db.CleanFileName(name); err != nil {
		return nil, fmt.Errorf("%s: %w", full, err)
	}
	r.blobs[sha] = full
	sf := &storeFile{path: rel, src: fileSource{Path: rel}}
	sf.node = &db.FileNode{Object: db.Object{ID: id.New(), Kind: db.KindFile, Title: name},
		Versions: []db.FileVersion{{Number: 1, Blob: sha, Size: size, Name: name, ContentType: files.Detect(name, head)}}}
	source, err := json.Marshal(sf.src)
	if err != nil {
		return nil, err
	}
	sf.node.Source = source
	return sf, nil
}

// storeOut writes the store of a space back: every file at its place, earlier versions in .archiv with their sidecars,
// and meta.json as it came where nothing it says changed, else written anew as the wiki writes it.
func storeOut(root *db.FileNode, dir string, open func(sha string) (io.ReadCloser, error), put Put, code func(login string) string) (int, []string, error) {
	var src storeSource
	_ = json.Unmarshal(root.Source, &src)
	var warnings []string
	written := 0
	recorded := map[string]wikiFileMeta{}
	for _, e := range src.Entries {
		recorded[e.key()] = e
	}
	var entries []wikiFileMeta
	content := func(sha string) ([]byte, error) {
		rc, err := open(sha)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rc.Close() }()
		return io.ReadAll(rc)
	}
	var walk func(n *db.FileNode, at string) error
	walk = func(n *db.FileNode, at string) error {
		for _, k := range n.Kids {
			var rec fileSource
			_ = json.Unmarshal(k.Source, &rec)
			name := k.Title
			p := path.Join(at, name)
			if k.Kind != db.KindFile {
				if err := walk(k, p); err != nil {
					return err
				}
				continue
			}
			if len(k.Versions) == 0 {
				continue
			}
			folderName, rest, nested := strings.Cut(p, "/")
			described := nested && slices.Contains(storeFolders, folderName) && !strings.Contains(rest, "/")
			// archive writes a version to the archive of the store: under the name it came with, else under its time.
			archive := func(v db.FileVersion) error {
				name, sidecar := "", []byte(nil)
				for _, a := range rec.Archive {
					if a.Number == v.Number && a.SHA256 == v.Blob {
						name, sidecar = a.Name, a.Sidecar
					}
				}
				if name == "" {
					name = path.Join(storeArchive, path.Dir(p), v.At.In(berlin()).Format(stampTime)+"-"+path.Base(p))
					if described {
						e := entryOf(rec.Entry, folderName, path.Base(p), code(v.Author), v.At)
						e.Size, e.SHA256 = v.Size, v.Blob
						sidecar, _ = marshalWiki(e, "")
					}
				}
				old, err := content(v.Blob)
				if err != nil {
					return err
				}
				if err := put(path.Join(dir, name), old); err != nil {
					return err
				}
				if sidecar != nil {
					return put(path.Join(dir, name+".json"), sidecar)
				}
				return nil
			}
			// A file in the trash goes back to the archive of the store, every version of it, where the wiki keeps what
			// it deleted (B-23); it has no place there and no entry in the list.
			if k.Trashed {
				for _, v := range k.Versions {
					if err := archive(v); err != nil {
						return err
					}
				}
				continue
			}
			current := k.Versions[len(k.Versions)-1]
			data, err := content(current.Blob)
			if err != nil {
				return err
			}
			if err := put(path.Join(dir, p), data); err != nil {
				return err
			}
			written++
			for _, v := range k.Versions[:len(k.Versions)-1] {
				if err := archive(v); err != nil {
					return err
				}
			}
			// A file the list did not name stays unnamed; a file new in UnderDoc gets an entry.
			if !described || rec.Path != "" && rec.Entry == nil {
				continue
			}
			e := entryOf(rec.Entry, folderName, path.Base(p), code(current.Author), current.At)
			if rec.Entry != nil && rec.Entry.SHA256 != current.Blob {
				// A new version is by whom made it, when; a summary written for the old one stays and shows as old.
				e.By, e.Created = code(current.Author), current.At.In(berlin()).Format(metaTime)
			}
			e.Name, e.Size, e.SHA256, e.Description = path.Base(p), current.Size, current.Blob, k.Description
			notesOut(&e, k.Notes)
			e.Tags = nil
			if len(k.Tags) > 0 {
				e.Tags = slices.Clone(k.Tags)
			}
			if rec.Entry != nil && len(k.Tags) == 0 && len(rec.Entry.Tags) > 0 {
				if _, err := db.CleanTags(rec.Entry.Tags); err != nil {
					e.Tags = rec.Entry.Tags // tags UnderDoc could not keep stay as they were
				}
			}
			entries = append(entries, e)
			delete(recorded, e.key())
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return written, warnings, err
	}
	// Entries the wiki had without their file stay as they were: they are the wiki's.
	for _, e := range src.Entries {
		if _, left := recorded[e.key()]; left {
			entries = append(entries, e)
		}
	}
	slices.SortFunc(entries, func(x, y wikiFileMeta) int { return bytes.Compare([]byte(x.key()), []byte(y.key())) })
	if !src.HasMeta && len(entries) == 0 {
		return written, warnings, nil
	}
	data := src.Meta
	if !src.HasMeta || !sameEntries(entries, src.Entries) {
		var err error
		if data, err = marshalWiki(entries, " "); err != nil {
			return written, warnings, err
		}
	}
	return written + 1, warnings, put(path.Join(dir, storeMeta), data)
}

// entryOf is the entry of a file: the one it came with, else a new one.
func entryOf(e *wikiFileMeta, folder, name, by string, at time.Time) wikiFileMeta {
	if e != nil {
		out := *e
		out.Tags = slices.Clone(e.Tags)
		return out
	}
	created := ""
	if !at.IsZero() {
		created = at.In(berlin()).Format(metaTime)
	}
	return wikiFileMeta{Folder: folder, Name: name, By: by, Created: created}
}

// sameEntries tells whether the entries to write say what the entries read said, in the same order.
func sameEntries(a, b []wikiFileMeta) bool {
	sorted := slices.Clone(b)
	slices.SortFunc(sorted, func(x, y wikiFileMeta) int { return bytes.Compare([]byte(x.key()), []byte(y.key())) })
	if len(a) != len(sorted) {
		return false
	}
	for i := range a {
		x, y := a[i], sorted[i]
		if len(x.Tags) == 0 && len(y.Tags) == 0 {
			x.Tags, y.Tags = nil, nil
		}
		if !reflect.DeepEqual(x, y) {
			return false
		}
	}
	return true
}

// marshalWiki writes JSON as the wiki does: encoding/json, an empty list as [], indented by indent, no line end at the
// end.
func marshalWiki(v any, indent string) ([]byte, error) {
	if list, ok := v.([]wikiFileMeta); ok && list == nil {
		v = []wikiFileMeta{}
	}
	if indent == "" {
		return json.Marshal(v)
	}
	return json.MarshalIndent(v, "", indent)
}

// looksLikePassword tells whether a text holds a line such as `Router password: hunter2`, by the rule of the editor
// (internal/plain, T-49).
func looksLikePassword(text string) bool {
	return len(plain.Values(text)) > 0
}
