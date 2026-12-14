// SPDX-License-Identifier: MIT

package transfer

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// WikiWritten says what WriteWiki wrote and what it left out.
type WikiWritten struct {
	Spaces, Pages, Files int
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
	dir   string
	nodes []*wikiNode
}

// WriteWiki writes the spaces among spaces that came from a Git Markdown wiki back as that wiki (T-28): each space as
// its repository, beside a WikiManifest where there are several or where the import had one. What nobody changed comes
// back byte for byte; something new gets a name as the wiki names its files. Spaces that did not come from a wiki are
// left out and named. Folders and pages keep the name of their file; a page with children gets a directory of its name
// for them. Where a page now lies elsewhere than it came from, a line of the moves of its space says so.
func WriteWiki(spaces []*db.Node, put Put) (WikiWritten, error) {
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
			a.dir = dir
		}
		if err := a.place(a.space.Kids, "", index); err != nil {
			return done, err
		}
	}
	if !single && len(areas) > 0 {
		m := wikiManifest{Format: 1}
		for _, a := range areas {
			m.Areas = append(m.Areas, wikiAreaMeta{Dir: a.dir, Ref: a.src.Ref, Title: a.space.Title, Archived: a.space.Archived})
		}
		data, err := yaml.Marshal(m)
		if err != nil {
			return done, err
		}
		if err := put(WikiManifest, data); err != nil {
			return done, err
		}
	}
	for _, a := range areas {
		rd := &renderer{index: index}
		written := map[string]bool{}
		var moves []string
		for _, w := range a.nodes {
			written[strings.ToLower(w.path)] = true
			if w.n.Kind != db.KindPage {
				continue
			}
			if w.src.Path != "" && w.src.Path != w.path {
				moves = append(moves, w.src.Path+"\t"+w.path)
			}
			if err := put(path.Join(a.dir, w.path), rd.page(w.n, w.src.Page, w.target, w.src.Title)); err != nil {
				return done, err
			}
			done.Pages++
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
			if err := put(path.Join(a.dir, name), files[name]); err != nil {
				return done, err
			}
			done.Files++
		}
		done.Spaces++
		done.Warnings = append(done.Warnings, rd.warnings...)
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
				w.target = &wikiTarget{ID: k.ID, Ref: a.src.Ref, Path: w.path, WikiID: wikiID, Moved: src.Path != w.path}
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
