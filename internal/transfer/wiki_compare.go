// SPDX-License-Identifier: MIT

package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The comparison of an import with its source (T-190, docs/export.md#compare-an-import-with-its-source): the instance
// writes its spaces of a wiki back with the export, and CompareWiki puts that next to the wiki as it was imported. Each
// page is compared with what the import kept of it (without its automatic sections), every other file byte for byte by
// its SHA-256, and the rights by what each person may do on each place of each space, as the reader of the import works
// it out from the file of rights on either side. A rehearsal of the move runs import and comparison on a fresh database.

// The kinds of files a comparison counts per space.
const (
	ComparePages    = "pages"
	CompareRepo     = "other files of the repository"
	CompareStore    = "files of the store"
	CompareArchive  = "earlier versions in the store"
	CompareTools    = "files of web tools"
	CompareMetaList = "lists of the store"
)

// CompareKinds is the order the kinds are named in.
var CompareKinds = []string{ComparePages, CompareRepo, CompareStore, CompareArchive, CompareTools, CompareMetaList}

// WikiComparison is what CompareWiki found: the counts of each space on either side, how much of the rights it compared,
// and every difference. No difference means the instance holds the wiki as it came.
type WikiComparison struct {
	Spaces []SpaceComparison
	// Persons, Places and Checks count the rights compared: the persons of either file, the places of all spaces, and
	// each person on each place.
	Persons, Places, Checks int
	Differences             []string
}

// SpaceComparison counts the files of each kind of a space in the source and here.
type SpaceComparison struct {
	Dir, Ref     string
	Source, Here map[string]int
}

// WikiHere reads from the records of the collections at the top (db.TopSources) which spaces of a wiki are here: the
// ID of each by the name others link it by (T-189).
func WikiHere(sources map[string][]byte) map[string]string {
	out := map[string]string{}
	for _, id := range slices.Sorted(mapKeys(sources)) {
		var src wikiSource
		if json.Unmarshal(sources[id], &src) != nil || src.Area == nil || src.Area.Ref == "" {
			continue
		}
		if _, ok := out[src.Area.Ref]; !ok {
			out[src.Area.Ref] = id
		}
	}
	return out
}

// CompareWiki compares a wiki (source, read with opts as the import read it) with what the export of this instance
// wrote of it (here). The directory .git of a repository is no part of either side.
func CompareWiki(source, here fs.FS, opts WikiOptions) (WikiComparison, error) {
	var out WikiComparison
	read, err := ReadWiki(source, WikiOptions{Title: opts.Title, Ref: opts.Ref, Archived: opts.Archived})
	if err != nil {
		return out, fmt.Errorf("the source: %w", err)
	}
	_, statErr := fs.Stat(source, WikiManifest)
	single := statErr != nil
	src, err := hashTree(source, read.Expected)
	if err != nil {
		return out, fmt.Errorf("the source: %w", err)
	}
	got, err := hashTree(here, nil)
	if err != nil {
		return out, fmt.Errorf("here: %w", err)
	}
	spaces := map[string]*SpaceComparison{}
	space := func(dir string) *SpaceComparison {
		if spaces[dir] == nil {
			spaces[dir] = &SpaceComparison{Dir: dir, Source: map[string]int{}, Here: map[string]int{}}
		}
		return spaces[dir]
	}
	differ := func(format string, args ...any) {
		out.Differences = append(out.Differences, fmt.Sprintf(format, args...))
	}
	for _, name := range slices.Sorted(mapKeys(src)) {
		dir, kind, ok := compareKind(name, single, read.Expected)
		if !ok {
			continue
		}
		space(dir).Source[kind]++
		switch h, there := got[name]; {
		case !there:
			differ("%s: missing here", name)
		case h != src[name]:
			differ("%s: differs, %s in the source and %s here", name, short(src[name]), short(h))
		}
	}
	for _, name := range slices.Sorted(mapKeys(got)) {
		dir, kind, ok := compareKind(name, single, read.Expected)
		if !ok {
			continue
		}
		space(dir).Here[kind]++
		if _, there := src[name]; !there {
			differ("%s: only here", name)
		}
	}
	// The spaces as the manifests name them, with their state.
	var metas, hereMetas map[string]wikiSpaceMeta
	if !single {
		if metas, err = readManifest(source); err != nil {
			return out, fmt.Errorf("the source: %w", err)
		}
		if hereMetas, err = readManifest(here); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return out, fmt.Errorf("here: %w", err)
		}
		for _, dir := range slices.Sorted(mapKeys(metas)) {
			m, h := metas[dir], hereMetas[dir]
			space(dir).Ref = m.Ref
			if _, ok := hereMetas[dir]; !ok {
				differ("space %s: missing here", dir)
				continue
			}
			m.Title = cleanTitle(m.Title)
			m.Description = strings.TrimSpace(m.Description)
			if m != h {
				differ("space %s: is %s in the source and %s here", dir, spaceState(m), spaceState(h))
			}
		}
		for _, dir := range slices.Sorted(mapKeys(hereMetas)) {
			if _, ok := metas[dir]; !ok {
				differ("space %s: only here", dir)
			}
		}
	}
	for _, dir := range slices.Sorted(mapKeys(spaces)) {
		out.Spaces = append(out.Spaces, *spaces[dir])
	}
	if err := compareRights(source, here, metas, hereMetas, src, single, &out); err != nil {
		return out, err
	}
	return out, nil
}

// hashTree hashes every file of a tree but its manifest, its rights and the directories .git; a page found in expected
// is hashed as it is given there.
func hashTree(fsys fs.FS, expected map[string][]byte) (map[string]string, error) {
	out := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		// What the import leaves out of a store is no difference: the same rule as the import (B-22).
		if parts := strings.SplitN(name, "/", 4); len(parts) == 4 && parts[0] == SpacesDir && parts[2] == spaceStore {
			if storeLeftOut(parts[3], d.IsDir()) != "" {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		// The old addresses go into the database alone, no export writes them back (T-192).
		if d.IsDir() || name == WikiManifest || name == WikiRights || name == WikiAddresses {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", name)
		}
		if data, ok := expected[name]; ok {
			sum := sha256.Sum256(data)
			out[name] = hex.EncodeToString(sum[:])
			return nil
		}
		f, err := fsys.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		out[name] = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	return out, err
}

// compareKind tells the space and the kind of a file of a wiki by its path; false for a file outside every space.
func compareKind(name string, single bool, expected map[string][]byte) (dir, kind string, ok bool) {
	rest := name
	part := spaceRepo
	if single {
		dir = "."
	} else {
		parts := strings.SplitN(name, "/", 4)
		if len(parts) < 4 || parts[0] != SpacesDir || (parts[2] != spaceRepo && parts[2] != spaceStore) {
			return "", "", false
		}
		dir, part, rest = parts[1], parts[2], parts[3]
	}
	switch {
	case part == spaceRepo:
		if _, page := expected[name]; page || strings.HasSuffix(strings.ToLower(rest), ".md") {
			return dir, ComparePages, true
		}
		return dir, CompareRepo, true
	case rest == storeMeta:
		return dir, CompareMetaList, true
	case strings.HasPrefix(rest, storeTools+"/"):
		return dir, CompareTools, true
	case strings.HasPrefix(rest, storeArchive+"/"):
		return dir, CompareArchive, true
	}
	return dir, CompareStore, true
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func readManifest(fsys fs.FS) (map[string]wikiSpaceMeta, error) {
	data, err := fs.ReadFile(fsys, WikiManifest)
	if err != nil {
		return nil, err
	}
	var m wikiManifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", WikiManifest, err)
	}
	out := map[string]wikiSpaceMeta{}
	for _, s := range m.Spaces {
		out[s.Dir] = s
	}
	return out, nil
}

func spaceState(m wikiSpaceMeta) string {
	s := fmt.Sprintf("ref %q, title %q", m.Ref, m.Title)
	if m.Description != "" {
		s += fmt.Sprintf(", description %q", m.Description)
	}
	if m.Archived != "" {
		s += ", archived " + m.Archived
	}
	if m.Private {
		s += ", private"
	}
	if m.Tab != "" || m.Created != "" {
		s += fmt.Sprintf(", tab %q, created %q", m.Tab, m.Created)
	}
	return s
}

// compareRights compares what each person of either file of rights may do on each place of each space: the space
// itself, each of its folders and pages, and each file of its store (ablage/<folder>/<name>), worked out by the reader
// of the import from either file. A private or an archived space is its owner's alone on either side, by the state its
// manifest gives it there, as the import reads it: in the wiki nobody else sees it. The owners and the locks of the
// persons are compared too. A file of rights missing on one side gives nobody anything there.
func compareRights(source, here fs.FS, metas, hereMetas map[string]wikiSpaceMeta, files map[string]string, single bool, out *WikiComparison) error {
	srcData, srcErr := fs.ReadFile(source, WikiRights)
	hereData, hereErr := fs.ReadFile(here, WikiRights)
	for _, err := range []error{srcErr, hereErr} {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if srcErr != nil && hereErr != nil {
		return nil
	}
	// Everyone the files name is taken as bound, so the rights are compared by the codes of the wiki.
	bound := func(remoteID string) (string, string, bool) { return remoteID, remoteID, true }
	read := func(data []byte) (*rightsReader, error) {
		if data == nil {
			return newRightsReader(wikiRights{Format: 1}, bound), nil
		}
		return readRights(data, bound)
	}
	src, err := read(srcData)
	if err != nil {
		return fmt.Errorf("the source: %w", err)
	}
	got, err := read(hereData)
	if err != nil {
		return fmt.Errorf("here: %w", err)
	}
	differ := func(format string, args ...any) {
		out.Differences = append(out.Differences, fmt.Sprintf(format, args...))
	}
	codes := slices.Sorted(mapKeys(src.rights.People))
	for _, code := range slices.Sorted(mapKeys(got.rights.People)) {
		if _, ok := src.rights.People[code]; !ok {
			codes = append(codes, code)
		}
	}
	out.Persons = len(codes)
	for _, code := range codes {
		s, h := src.rights.People[code], got.rights.People[code]
		if strings.TrimSpace(s.ID) != strings.TrimSpace(h.ID) {
			differ("rights: person %s has the id %q in the source and %q here", code, s.ID, h.ID)
		}
		if s.Locked != h.Locked {
			differ("rights: person %s is %s in the source and %s here", code, lockedWord(s.Locked), lockedWord(h.Locked))
		}
	}
	// The places of each space by its ref: the space, the folders and pages of its repository, the files of its store.
	places := map[string][]string{}
	dirRef := map[string]string{}
	for dir, m := range metas {
		dirRef[dir] = m.Ref
	}
	if single {
		dirRef["."] = ""
	}
	for name := range files {
		dir, kind, ok := compareKind(name, single, nil)
		if !ok {
			continue
		}
		rel := name
		if !single {
			rel = strings.SplitN(name, "/", 4)[3]
		}
		ref := dirRef[dir]
		switch kind {
		case ComparePages:
			for p := rel; p != "."; p = path.Dir(p) {
				places[ref] = append(places[ref], p)
			}
		case CompareStore:
			places[ref] = append(places[ref], path.Join("ablage", rel))
		}
	}
	for _, dir := range slices.Sorted(mapKeys(dirRef)) {
		ref := dirRef[dir]
		at := append([]string{""}, places[ref]...)
		slices.Sort(at)
		at = slices.Compact(at)
		out.Places += len(at)
		sOwner, hOwner := src.rights.Spaces[ref].Owner, got.rights.Spaces[ref].Owner
		if sOwner != hOwner {
			differ("rights: space %s is owned by %q in the source and by %q here", spaceName(dir, ref), sOwner, hOwner)
		}
		ownerOnly := func(m wikiSpaceMeta) bool { return m.Private || m.Archived != "" }
		sAt, hAt := src.mayAt(ref, at, codes, ownerOnly(metas[dir])), got.mayAt(ref, at, codes, ownerOnly(hereMetas[dir]))
		for _, code := range codes {
			// The differences of a person in a space, each kind once with the places it holds for.
			type pair struct{ s, h string }
			var order []pair
			where := map[pair][]string{}
			for i, place := range at {
				out.Checks++
				p := pair{sAt[code][i], hAt[code][i]}
				if p.s == p.h {
					continue
				}
				if where[p] == nil {
					order = append(order, p)
				}
				where[p] = append(where[p], placeName(place))
			}
			for _, p := range order {
				places := where[p]
				named := strings.Join(places[:min(len(places), 3)], ", ")
				if len(places) > 3 {
					named += fmt.Sprintf(" and %d more", len(places)-3)
				}
				differ("rights: %s in space %s on %s: %s in the source, %s here", code, spaceName(dir, ref), named, p.s, p.h)
			}
		}
	}
	return nil
}

func lockedWord(locked bool) string {
	if locked {
		return "locked"
	}
	return "not locked"
}

func spaceName(dir, ref string) string {
	if ref == "" || ref == dir {
		return dir
	}
	return dir + " (" + ref + ")"
}

func placeName(place string) string {
	if place == "" {
		return "the space"
	}
	return place
}

// mayAt works out what each person may do on each place of a space, by the file of rights: "owner", the actions it
// allows less the actions it denies, or "nothing". In a space of its owner alone everyone else may do nothing.
func (r *rightsReader) mayAt(ref string, places, codes []string, ownerOnly bool) map[string][]string {
	out := map[string][]string{}
	sr, ok := r.rights.Spaces[ref]
	if ok && ownerOnly {
		sr = wikiSpaceRights{Owner: sr.Owner}
	}
	if !ok {
		for _, code := range codes {
			out[code] = slices.Repeat([]string{"nothing"}, len(places))
		}
		return out
	}
	roles := r.roles(ref, sr)
	base := r.base(roles)
	var rules []wikiPathRule
	for _, rule := range sr.Paths {
		rule.Path = strings.ToLower(path.Clean(strings.Trim(rule.Path, "/")))
		rules = append(rules, rule)
	}
	for _, place := range places {
		lower := strings.ToLower(place)
		var found *wikiPathRule
		for i, rule := range rules {
			if (lower == rule.Path || strings.HasPrefix(lower, rule.Path+"/")) && (found == nil || len(rule.Path) > len(found.Path)) {
				found = &rules[i]
			}
		}
		persons, groups := base()
		everyone := roles.everyone
		if found != nil && lower != "" {
			persons, groups, everyone = r.rule(ref, *found, roles, base)
		}
		for _, code := range codes {
			if code == sr.Owner {
				out[code] = append(out[code], "owner")
				continue
			}
			var allow, deny []string
			take := func(g *grant) {
				if g.role != "" {
					allow = append(allow, db.PresetActions(g.role)...)
				}
				if g.deny {
					deny = append(deny, db.ActCreate, db.ActWrite, db.ActDelete)
				}
			}
			if g := persons[code]; g != nil {
				take(g)
			}
			for id, g := range groups {
				if r.inGroup(code, id, g.entry.Subgroups) {
					take(g)
				}
			}
			if everyone != "" {
				allow = append(allow, db.PresetActions(everyone)...)
			}
			allow = slices.DeleteFunc(allow, func(a string) bool { return slices.Contains(deny, a) })
			slices.Sort(allow)
			if allow = slices.Compact(allow); len(allow) == 0 {
				out[code] = append(out[code], "nothing")
				continue
			}
			out[code] = append(out[code], strings.Join(allow, "+"))
		}
	}
	return out
}
