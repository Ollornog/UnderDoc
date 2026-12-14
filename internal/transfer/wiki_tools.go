// SPDX-License-Identifier: MIT

package transfer

import (
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The web tools of the store of a space (T-60, docs/export.md#the-file-store-of-a-wiki): tools/<name>/… holds the
// files of a tool as they are now, tools/.meta/<name>.json what the wiki knows of it (its title), and
// tools/.archiv/<name>/<YYYYMMDD-hhmmss>/… each earlier version with its own .meta.json. Each tool becomes a web tool of
// the collection of the space, its earlier versions oldest first, and the export writes them back where they came from,
// the records as they came. A tool that cannot be a web tool (no index.html, a name or path UnderDoc does not take, too
// large) comes in as files of the store at its paths, as before, and is named.

const (
	storeTools  = "tools"
	toolsMeta   = ".meta"
	toolsArchiv = ".archiv"
	// toolVersionMeta is the record of an earlier version in its folder.
	toolVersionMeta = ".meta.json"
	toolStart       = "index.html"
)

// toolSource is the record of a tool that came from a wiki: tools/.meta/<name>.json as it came.
type toolSource struct {
	Meta    []byte `json:"meta,omitempty"`
	HasMeta bool   `json:"has_meta,omitempty"`
	// Title and Description are what the record said, so the export knows whether they changed since.
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}

// toolVersionSource is the record of a version of a tool that came from a wiki: the folder of an earlier version in
// tools/.archiv and its .meta.json as it came; the version that was the tool as it was is Current.
type toolVersionSource struct {
	Dir     string `json:"dir,omitempty"`
	Meta    []byte `json:"meta,omitempty"`
	HasMeta bool   `json:"has_meta,omitempty"`
	Current bool   `json:"current,omitempty"`
}

// wikiToolMeta is what UnderDoc reads of the record of a tool; the record itself is kept as it came.
type wikiToolMeta struct {
	Name        string `json:"name"`
	Title       string `json:"titel"`
	Description string `json:"beschreibung,omitempty"`
	Version     int    `json:"version"`
}

// wikiToolVersionMeta is the record of an earlier version as the export writes it anew.
type wikiToolVersionMeta struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
}

// wikiTool is a tool of a store while it is read: its files now, its record, and its earlier versions by their folder.
type wikiTool struct {
	name    string
	current []string // paths in the store
	meta    string   // path of its record, empty for none
	archive map[string][]string
}

// readTools makes web tools of the paths of a store below tools/ (relative to the store, dir the store). It returns the
// paths that stay files of the store.
func (r *wikiReader) readTools(dir string, paths []string) ([]db.ImportedTool, []string, error) {
	tools := map[string]*wikiTool{}
	tool := func(name string) *wikiTool {
		if tools[name] == nil {
			tools[name] = &wikiTool{name: name, archive: map[string][]string{}}
		}
		return tools[name]
	}
	var files []string
	for _, rel := range paths {
		parts := strings.Split(strings.TrimPrefix(rel, storeTools+"/"), "/")
		switch {
		case len(parts) == 2 && parts[0] == toolsMeta && strings.HasSuffix(parts[1], ".json") && parts[1] != ".json":
			tool(strings.TrimSuffix(parts[1], ".json")).meta = rel
		case len(parts) >= 4 && parts[0] == toolsArchiv:
			t := tool(parts[1])
			t.archive[parts[2]] = append(t.archive[parts[2]], rel)
		case len(parts) >= 2 && !strings.HasPrefix(parts[0], "."):
			t := tool(parts[0])
			t.current = append(t.current, rel)
		default:
			files = append(files, rel)
		}
	}
	var out []db.ImportedTool
	for _, name := range slices.Sorted(mapKeys(tools)) {
		t := tools[name]
		imported, why, err := r.readTool(dir, t)
		if err != nil {
			return nil, nil, err
		}
		if why != "" {
			r.warn(path.Join(storeTools, name), "comes in as files of the store, not as a web tool: "+why)
			files = append(files, t.all()...)
			continue
		}
		out = append(out, imported)
	}
	slices.Sort(files)
	return out, files, nil
}

// all are the paths of a tool.
func (t *wikiTool) all() []string {
	all := slices.Clone(t.current)
	if t.meta != "" {
		all = append(all, t.meta)
	}
	for _, v := range t.archive {
		all = append(all, v...)
	}
	return all
}

// readTool reads one tool; why says why it cannot be a web tool.
func (r *wikiReader) readTool(dir string, t *wikiTool) (db.ImportedTool, string, error) {
	in := db.ImportedTool{Name: t.name, Title: t.name}
	if len(t.current) == 0 {
		return in, "it has no files as it is now, only a record or earlier versions", nil
	}
	src := toolSource{}
	if t.meta != "" {
		data, err := r.readAll(path.Join(dir, t.meta))
		if errors.Is(err, errRecordTooLarge) {
			return in, err.Error(), nil
		} else if err != nil {
			return in, "", err
		}
		src.Meta, src.HasMeta = data, true
		var m wikiToolMeta
		if err := json.Unmarshal(data, &m); err != nil {
			return in, "its record is not readable: " + err.Error(), nil
		}
		if m.Title != "" {
			in.Title = m.Title
		}
		in.Description = m.Description
		src.Title, src.Description = m.Title, m.Description
	}
	// Earlier versions first, by the time of their folder; the tool as it is last.
	for _, stamp := range slices.Sorted(mapKeys(t.archive)) {
		at, err := time.ParseInLocation(stampTime, stamp, berlin())
		if err != nil {
			return in, "the folder of an earlier version is not named by its time: " + stamp, nil
		}
		folder := path.Join(storeTools, toolsArchiv, t.name, stamp)
		v := db.ImportedToolVersion{Start: toolStart, At: at}
		vs := toolVersionSource{Dir: folder}
		var paths []string
		for _, rel := range t.archive[stamp] {
			if rel == path.Join(folder, toolVersionMeta) {
				data, err := r.readAll(path.Join(dir, rel))
				if errors.Is(err, errRecordTooLarge) {
					return in, err.Error(), nil
				} else if err != nil {
					return in, "", err
				}
				vs.Meta, vs.HasMeta = data, true
				continue
			}
			paths = append(paths, rel)
		}
		if why, err := r.toolFiles(dir, folder, paths, &v); err != nil || why != "" {
			return in, why, err
		}
		v.Source, _ = json.Marshal(vs)
		in.Versions = append(in.Versions, v)
	}
	v := db.ImportedToolVersion{Start: toolStart}
	if why, err := r.toolFiles(dir, path.Join(storeTools, t.name), t.current, &v); err != nil || why != "" {
		return in, why, err
	}
	v.Source, _ = json.Marshal(toolVersionSource{Current: true})
	in.Versions = append(in.Versions, v)
	in.Source, _ = json.Marshal(src)
	if err := db.CheckImportedTool(in); err != nil {
		return in, "it breaks the rules of a web tool (docs/web-tools.md): a name of letters, digits, . _ and -, an index.html, " +
			"at most 200 files, 10 MiB a file and 25 MiB in all", nil
	}
	return in, "", nil
}

// toolFiles reads the files of a version of a tool, below folder, into v; their contents go to the content store.
func (r *wikiReader) toolFiles(dir, folder string, paths []string, v *db.ImportedToolVersion) (string, error) {
	slices.Sort(paths)
	for _, rel := range paths {
		p := strings.TrimPrefix(rel, folder+"/")
		if !db.ToolPath(p) {
			return "a path in it UnderDoc does not take: " + p, nil
		}
		f, err := r.storeFile(path.Join(dir, rel), rel)
		if err != nil {
			return "", err
		}
		got := f.node.Versions[0]
		v.Files = append(v.Files, db.ToolFile{Path: p, Blob: got.Blob, Size: got.Size, Type: db.ToolType(p)})
	}
	return "", nil
}

// errRecordTooLarge is a record of a tool larger than a record of a source may be.
var errRecordTooLarge = errors.New("its record is larger than a record of where something came from may be")

// readAll reads the record of a tool or of one of its versions, at most db.MaxSource.
func (r *wikiReader) readAll(full string) ([]byte, error) {
	f, err := r.fsys.Open(full)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, db.MaxSource+1))
	if err == nil && len(data) > db.MaxSource/2 {
		// The record goes into the record of the tool as JSON-escaped bytes, which can be larger than they were.
		err = errRecordTooLarge
	}
	return data, err
}

// unknownFields tells whether the record of a tool holds more than UnderDoc writes back (wikiToolMeta).
func unknownFields(raw []byte) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return true
	}
	for k := range m {
		if k != "name" && k != "titel" && k != "beschreibung" && k != "version" {
			return true
		}
	}
	return false
}

// toolsOut writes the web tools of a space into its store, dir: each tool as it is now at tools/<name>/, its record at
// tools/.meta/<name>.json and its earlier versions in tools/.archiv/<name>/<time>/, with the records as they came where
// nothing they say changed, else written anew as the wiki writes them (encoding/json, indented by two spaces).
func toolsOut(tools []db.ToolRecord, dir string, open func(sha string) (io.ReadCloser, error), put Put) (int, []string, error) {
	written := 0
	var warnings []string
	content := func(sha string) ([]byte, error) {
		rc, err := open(sha)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rc.Close() }()
		return io.ReadAll(rc)
	}
	files := func(folder string, fs []db.ToolFile) error {
		for _, f := range fs {
			data, err := content(f.Blob)
			if err != nil {
				return err
			}
			if err := put(path.Join(dir, folder, f.Path), data); err != nil {
				return err
			}
			written++
		}
		return nil
	}
	for _, t := range tools {
		if len(t.Versions) == 0 {
			continue
		}
		newest := t.Versions[len(t.Versions)-1]
		if err := files(path.Join(storeTools, t.Name), newest.Files); err != nil {
			return written, warnings, err
		}
		var src toolSource
		_ = json.Unmarshal(t.Source, &src)
		var newestSrc toolVersionSource
		_ = json.Unmarshal(newest.Source, &newestSrc)
		same := len(t.Source) > 0 && newestSrc.Current && src.Description == t.Description &&
			(src.Title == t.Title || src.Title == "" && t.Title == t.Name)
		meta := src.Meta
		if !same || !src.HasMeta {
			if same && !src.HasMeta {
				meta = nil
			} else {
				m := wikiToolMeta{Name: t.Name, Title: t.Title, Description: t.Description, Version: newest.Number}
				data, err := json.MarshalIndent(m, "", "  ")
				if err != nil {
					return written, warnings, err
				}
				if src.HasMeta && unknownFields(src.Meta) {
					warnings = append(warnings, path.Join(storeTools, t.Name)+": its record is written anew, fields UnderDoc does not know are left out")
				}
				meta = data
			}
		}
		if meta != nil {
			if err := put(path.Join(dir, storeTools, toolsMeta, t.Name+".json"), meta); err != nil {
				return written, warnings, err
			}
			written++
		}
		for _, v := range t.Versions[:len(t.Versions)-1] {
			var vs toolVersionSource
			_ = json.Unmarshal(v.Source, &vs)
			folder, vmeta := vs.Dir, vs.Meta
			if folder == "" {
				folder = path.Join(storeTools, toolsArchiv, t.Name, v.At.In(berlin()).Format(stampTime))
				vmeta, _ = json.MarshalIndent(wikiToolVersionMeta{Name: t.Name, Version: v.Number}, "", "  ")
			} else if !vs.HasMeta {
				vmeta = nil
			}
			if err := files(folder, v.Files); err != nil {
				return written, warnings, err
			}
			if vmeta != nil {
				if err := put(path.Join(dir, folder, toolVersionMeta), vmeta); err != nil {
					return written, warnings, err
				}
				written++
			}
		}
	}
	return written, warnings, nil
}
