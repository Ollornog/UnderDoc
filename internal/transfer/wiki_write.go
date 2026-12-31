// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// WikiStore gives WriteWiki the files of the spaces: the root of the files of each space by the ID of the space
// (space_files), and the content of a blob; and the rights, where they go out too (T-58, db.RightsOut), else nil.
type WikiStore struct {
	Roots  map[string]*db.FileNode
	Open   func(sha string) (io.ReadCloser, error)
	Rights *db.RightsOut
	// Tools are the web tools by the collection they belong to (db.AllTools, T-60).
	Tools map[string][]db.ToolRecord
	// History, where set, gives the versions of a page as the person of the export may read them (db.PageHistoryOut): each
	// space then goes out with a .git that holds them (T-123).
	History func(pageID string) (db.PageHistory, error)
	// noAddresses keeps every mail address out of what is written of persons (RestrictWiki).
	noAddresses bool
}

// WikiWritten says what WriteWiki wrote and what it left out.
type WikiWritten struct {
	Spaces, Pages, Files int
	// Rights tells that the file of rights was written.
	Rights bool
	// Left names the spaces that did not come from a wiki and were left out.
	Left     []string
	Warnings []string
}

// wikiNode is an object of a space on its way out: its record and where it goes.
type wikiNode struct {
	n      *db.Node
	src    wikiSource
	area   *wikiOut
	path   string
	target *wikiTarget
}

type wikiOut struct {
	space *db.Node
	src   areaSource
	// dir is the directory of the space below SpacesDir, root where its repository goes ("" for a wiki of one space).
	dir, root string
	nodes     []*wikiNode
	// files is the root of the files of the space, if it has one.
	files *db.FileNode
	// warnings name what the wiki has no place for, such as the objects of the kinds of modules (ADR-38).
	warnings []string
}

// indexStore makes the files of the store of a space known to links: by ID, and by the path they came from.
func indexStore(root *db.FileNode, ref string, index *wikiIndex) {
	var walk func(n *db.FileNode, at string)
	walk = func(n *db.FileNode, at string) {
		for _, k := range n.Kids {
			p := path.Join(at, k.Title)
			if k.Kind != db.KindFile {
				walk(k, p)
				continue
			}
			t := &wikiTarget{ID: k.ID, Ref: ref, Path: path.Join("ablage", p), File: true}
			index.byID[k.ID] = t
			var src fileSource
			if json.Unmarshal(k.Source, &src) == nil && src.Path != "" {
				index.byImport[placeKey(ref, path.Join("ablage", src.Path))] = t
			}
		}
	}
	walk(root, "")
}

// berlin is the zone the day of an archive is told in; without zone data it is UTC.
func berlin() *time.Location {
	if loc, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return loc
	}
	return time.UTC
}

// WriteWiki writes the spaces among spaces that came from a Git Markdown wiki back as that wiki (T-28): each space as
// its repository, beside a WikiManifest where there are several or where the import had one. What nobody changed comes
// back byte for byte; something new gets a name as the wiki names its files. Spaces that did not come from a wiki are
// left out and named. Folders and pages keep the name of their file; a page with children gets a directory of its name
// for them. Where a page now lies elsewhere than it came from, a line of the moves of its space says so. Where the
// store holds the rights, they go into WikiRights beside the manifest (wiki_rights_out.go).
func WriteWiki(spaces []*db.Node, store WikiStore, put Put) (WikiWritten, error) {
	var done WikiWritten
	var areas []*wikiOut
	for _, s := range spaces {
		var src wikiSource
		if len(s.Source) > 0 {
			if err := json.Unmarshal(s.Source, &src); err != nil {
				return done, fmt.Errorf("%s: the record of its source is not readable: %w", s.Title, err)
			}
		}
		if src.Area == nil {
			done.Left = append(done.Left, s.Title)
			continue
		}
		areas = append(areas, &wikiOut{space: s, src: *src.Area})
		// A wiki has no reviewed places and no proposals of agents (T-35): the export names what it leaves out, so after
		// an import nobody takes the place for reviewed (T-122).
		var walk func(n *db.Node)
		walk = func(n *db.Node) {
			if n.Reviewed {
				done.Warnings = append(done.Warnings, fmt.Sprintf("%s: it is reviewed, a wiki has no such mode: after an import agents change it at once, until a person switches it again", n.Title))
			}
			if n.Writing == db.WritingPeople || n.Writing == db.WritingAgents {
				done.Warnings = append(done.Warnings, fmt.Sprintf("%s: only %s write it, a wiki has no such mode: after an import people and agents write it together, until a person switches it again", n.Title, n.Writing))
			}
			if n.Waiting > 0 {
				done.Warnings = append(done.Warnings, fmt.Sprintf("%s: %d proposals of agents wait on it, a wiki has none, they stay out", n.Title, n.Waiting))
			}
			for _, k := range n.Kids {
				walk(k)
			}
		}
		walk(s)
	}
	single := len(areas) == 1 && areas[0].src.Single
	dirs := newNamer()
	index := newWikiIndex()
	for _, a := range areas {
		if !single {
			dir := a.src.Dir
			if dir == "" || !dirs.free(dir) {
				dir = dirs.take(wikiName(a.space.Title))
			} else {
				dirs.keep(dir)
			}
			a.dir, a.root = dir, path.Join(SpacesDir, dir, spaceRepo)
		}
		if err := a.place(a.space.Kids, "", index); err != nil {
			return done, err
		}
		if files := store.Roots[a.space.ID]; files != nil {
			a.files = files
			indexStore(files, a.src.Ref, index)
		}
	}
	if !single && len(areas) > 0 {
		m := wikiManifest{Format: 1}
		for _, a := range areas {
			archived := ""
			if a.space.Archived {
				// The day it was archived in the wiki, else today: archived in UnderDoc since.
				if archived = a.src.Archived; archived == "" {
					archived = time.Now().In(berlin()).Format(time.DateOnly)
				}
			}
			m.Spaces = append(m.Spaces, wikiSpaceMeta{Dir: a.dir, Ref: a.src.Ref, Title: a.space.Title, Description: a.space.Description,
				Tab: a.src.Tab, Created: a.src.Created, Archived: archived, Private: a.space.Private})
			// The reference fields as the manifest of the import named them (T-195), once.
			if m.Refs == nil {
				m.Refs = a.src.Refs
			}
			if m.Participants == nil {
				m.Participants = a.src.Participants
			}
		}
		data, err := yaml.Marshal(m)
		if err != nil {
			return done, err
		}
		if err := put(WikiManifest, data); err != nil {
			return done, err
		}
	}
	// The authors of files by the codes of the wiki, where the rights give them; else their logins in capitals.
	clean := func(s string) string { return s }
	if store.noAddresses {
		clean = noAddress
	}
	code := func(login string) string { return strings.ToUpper(clean(login)) }
	if store.Rights != nil {
		w, data, err := writeRights(store.Rights, areas, single, clean)
		if err != nil {
			return done, err
		}
		if data != nil {
			if err := put(WikiRights, data); err != nil {
				return done, err
			}
			done.Rights = true
		}
		done.Warnings = append(done.Warnings, w.warnings...)
		code = func(login string) string {
			if c := w.codeOfLogin(login); c != "" {
				return c
			}
			return strings.ToUpper(clean(login))
		}
	}
	now, secrets, agents := time.Now(), 0, 0
	for _, a := range areas {
		rd := &renderer{index: index}
		written := map[string]bool{}
		var moves []string
		// What lies in the repository, and the changes of its pages over time, for its history.
		repo := map[string][]byte{}
		var changes []pageChange
		for _, w := range a.nodes {
			written[strings.ToLower(w.path)] = true
			if w.n.Kind != db.KindPage {
				continue
			}
			if w.src.Path != "" && w.src.Path != w.path {
				moves = append(moves, w.src.Path+"\t"+w.path)
			}
			data := rd.page(w.n, w.src.Page, w.target, w.src.Title)
			if err := put(path.Join(a.root, w.path), data); err != nil {
				return done, err
			}
			repo[w.path] = data
			done.Pages++
			if store.History == nil {
				continue
			}
			h, err := store.History(w.n.ID)
			if err != nil {
				return done, err
			}
			states, hidden, byAgents := pageStates(w.n.Blocks, h)
			secrets, agents = secrets+hidden, agents+byAgents
			// The warnings of the past states are those of the page today, or about text that is gone.
			past := &renderer{index: index}
			var last []byte
			for _, s := range states {
				page := *w.n
				page.Blocks = s.blocks
				if content := past.page(&page, w.src.Page, w.target, w.src.Title); !bytes.Equal(content, last) {
					changes = append(changes, pageChange{at: s.at, author: s.author, path: w.path, content: content})
					last = content
				}
			}
		}
		files := a.src.Files
		if len(moves) > 0 {
			kept := string(files[wikiMoves])
			if kept != "" && !strings.HasSuffix(kept, "\n") {
				kept += "\n"
			}
			if files == nil {
				files = map[string][]byte{}
			}
			files[wikiMoves] = []byte(kept + strings.Join(moves, "\n") + "\n")
		}
		for _, name := range slices.Sorted(mapKeys(files)) {
			if written[strings.ToLower(name)] || !safeKept(name) {
				rd.warnings = append(rd.warnings, name+": a file kept from the wiki is left out, a page lies there now or its name is not safe")
				continue
			}
			if err := put(path.Join(a.root, name), files[name]); err != nil {
				return done, err
			}
			repo[name] = files[name]
			done.Files++
		}
		if store.History != nil {
			if err := writeHistory(a.root, changes, repo, now, put); err != nil {
				return done, fmt.Errorf("the history of %s: %w", a.space.Title, err)
			}
		}
		if a.files != nil {
			if store.Open == nil {
				return done, fmt.Errorf("%s has files, but there is no content store to read them from", a.space.Title)
			}
			dir := path.Join(SpacesDir, a.dir, spaceStore)
			if single {
				dir = spaceStore
			}
			n, warnings, err := storeOut(a.files, dir, store.Open, put, code)
			if err != nil {
				return done, err
			}
			done.Files += n
			done.Warnings = append(done.Warnings, warnings...)
		}
		// The web tools of the space go into its store as the wiki keeps them (T-60).
		if tools := store.Tools[a.space.ID]; len(tools) > 0 {
			if store.Open == nil {
				return done, fmt.Errorf("%s has web tools, but there is no content store to read them from", a.space.Title)
			}
			dir := path.Join(SpacesDir, a.dir, spaceStore)
			if single {
				dir = spaceStore
			}
			n, warnings, err := toolsOut(tools, dir, store.Open, put)
			if err != nil {
				return done, err
			}
			done.Files += n
			done.Warnings = append(done.Warnings, warnings...)
		}
		done.Spaces++
		done.Warnings = append(done.Warnings, rd.warnings...)
		done.Warnings = append(done.Warnings, a.warnings...)
	}
	if secrets > 0 {
		done.Warnings = append(done.Warnings, fmt.Sprintf("%d old versions looked like a password typed as text, the history leaves them out", secrets))
	}
	if agents > 0 {
		done.Warnings = append(done.Warnings, fmt.Sprintf("%d versions were written by agents: Git cannot hold that mark, after an import they are not marked", agents))
	}
	return done, nil
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// safeKept tells that the name of a kept file stays inside its space.
func safeKept(name string) bool {
	return name != "" && !strings.HasPrefix(name, "/") && path.Clean(name) == name && !strings.HasPrefix(name, "../") && name != ".."
}

// place gives the folders and pages below a space or folder their paths: the name they came with where it is free in
// their directory, else a new one.
func (a *wikiOut) place(kids []*db.Node, dir string, index *wikiIndex) error {
	names := wikiNamer{}
	// What brings its name takes it first, so something new never takes the name of something that came from the wiki.
	for _, pass := range []bool{true, false} {
		for _, k := range kids {
			if k.Kind != db.KindPage && k.Kind != db.KindFolder {
				// The wiki has no place for an object of a module: it is left out, and said so (ADR-38).
				if pass && !db.IsCoreKind(k.Kind) {
					a.warnings = append(a.warnings, fmt.Sprintf("%s (%s): an object of a module is left out, the wiki has no place for it", k.Title, k.Kind))
				}
				continue
			}
			var src wikiSource
			if len(k.Source) > 0 {
				if err := json.Unmarshal(k.Source, &src); err != nil {
					return fmt.Errorf("%s: the record of its source is not readable: %w", k.Title, err)
				}
			}
			if (src.Name != "") != pass {
				continue
			}
			// A page takes its file name, and for children the directory of its stem; a folder its directory.
			page := k.Kind == db.KindPage
			stem := strings.TrimSuffix(src.Name, ".md")
			if page && !strings.HasSuffix(src.Name, ".md") || !page && src.Name != stem {
				stem = ""
			}
			if stem == "" || strings.ContainsAny(stem, "/\\") || stem == "." || stem == ".." || !names.free(stem, page, page && len(k.Kids) > 0) {
				stem = names.take(wikiName(k.Title), page, page && len(k.Kids) > 0)
			} else {
				names.keep(stem, page, page && len(k.Kids) > 0)
			}
			w := &wikiNode{n: k, src: src, area: a}
			if page {
				w.path = path.Join(dir, stem+".md")
				var wikiID string
				if src.Page != nil {
					wikiID = src.Page.WikiID
				}
				w.target = &wikiTarget{ID: k.ID, Ref: a.src.Ref, Path: w.path, WikiID: wikiID, Moved: src.Path != w.path,
					page: k, title: titleHeading(k, src.Page, src.Title)}
				index.byID[k.ID] = w.target
				if src.Path != "" {
					index.byImport[placeKey(a.src.Ref, src.Path)] = w.target
				}
			} else {
				w.path = path.Join(dir, stem)
			}
			a.nodes = append(a.nodes, w)
			if len(k.Kids) > 0 {
				if err := a.place(k.Kids, path.Join(dir, stem), index); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// wikiNamer hands out names in one directory of a wiki without regard to case: a file `x.md` and a directory `x` may
// stand side by side, as they do in a wiki; a page with children needs both.
type wikiNamer struct{ files, dirs map[string]bool }

func (n *wikiNamer) free(stem string, file, dir bool) bool {
	key := strings.ToLower(stem)
	return !(file && n.files[key]) && !((dir || !file) && n.dirs[key])
}

func (n *wikiNamer) keep(stem string, file, dir bool) {
	if n.files == nil {
		n.files, n.dirs = map[string]bool{}, map[string]bool{}
	}
	key := strings.ToLower(stem)
	if file {
		n.files[key] = true
	}
	if dir || !file {
		n.dirs[key] = true
	}
}

func (n *wikiNamer) take(stem string, file, dir bool) string {
	name := stem
	for i := 2; !n.free(name, file, dir); i++ {
		name = fmt.Sprintf("%s-%d", stem, i)
	}
	n.keep(name, file, dir)
	return name
}
