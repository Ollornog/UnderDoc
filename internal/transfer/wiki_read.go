// SPDX-License-Identifier: MIT

package transfer

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/document"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

var (
	autoHeading = regexp.MustCompile(`^ {0,3}##[ \t]+(.*?)[ \t#]*$`)
	upToH2      = regexp.MustCompile(`^ {0,3}#{1,2}([ \t]|$)`)
	tagsLine    = regexp.MustCompile(`^Tags:((?:[ \t]+#[^\s#]+)*)[ \t]*$`)
	// anyLink is every link a page of a wiki may hold that the import may turn into a link to an object: a wiki link
	// [[…]], or the address of a Markdown link, in angle brackets or without spaces. Which ones are, the import decides.
	anyLink = regexp.MustCompile(`\[\[[^\]\n]*\]\]|\]\((?:<[^<>\n]+>|[^()\s<>]+)\)`)
	wikiRef = regexp.MustCompile(`(:embed\{ref=")([^"#]+)((?:#t[0-9]+)?)"`)
	// partMark finds the opening marker of a part, for the block an embedding of it names.
	partMark = regexp.MustCompile(`<!-- part (t[0-9]+)(?: name="[^"]*")? -->`)
)

// WikiOptions names a single space for ReadWiki, where the directory has no WikiManifest: its title, by which name other
// spaces link to it, and whether it is archived. Person finds the account bound to a lasting ID of the gate, for the
// rights of a wiki with a manifest.
type WikiOptions struct {
	Title    string
	Ref      string
	Archived bool
	Person   Person
	// Git is where a repository of a space lies on the disk, by its directory in the file system read (T-109): its Git
	// history becomes the versions of its pages. Nil, or "" for a repository, reads no history.
	Git func(repo string) string
	// Now is the time of the import, which no version from the history comes after; zero is now.
	Now time.Time
	// Versions is how many states of its history a page brings at most, the newest (T-189): 0 is MaxPageVersions, less
	// than 0 all of them.
	Versions int
	// Refs are the keys of the front matter that name other pages (T-195), for a wiki without a manifest; a manifest
	// names its own.
	Refs []WikiRefField
	// Participants are the person pages (T-200), for a wiki without a manifest likewise.
	Participants []WikiParticipants
}

// WikiImport is a wiki read for db.ImportAll, with what the import names: warnings, the accounts the rights lock, and the
// lasting IDs they name administrators, which only a person makes so (underdoc admin grant).
type WikiImport struct {
	Set      db.ImportSet
	Warnings []string
	Locked   []string
	Admins   []string
	// Broken are the warnings of links and embeddings that find nothing, or less than they name (T-22a: the dry run).
	Broken []string
	// Blobs are the contents of the stores, which go into the content store before the import.
	Blobs []Blob
	// Refs are the names the spaces of the wiki are linked by, where they have one: a space of the same name here
	// already stops the import (T-189).
	Refs []string
	// Expected is each page as the export gives it back after the import, by its path in the file system read: as the
	// wiki holds it without its automatic sections (T-190, CompareWiki).
	Expected map[string][]byte
}

// wikiArea is a space while it is read.
type wikiArea struct {
	meta  wikiSpaceMeta
	src   areaSource
	top   *db.Node
	repo  string
	pages map[string]*wikiPage // by path, lower case
	nodes map[string]*db.Node  // folders and pages by path, lower case, for the rules of the rights
	moves map[string]string
	// root is the root of the files of its store, files its folders and files by ablage/<path>, lower case, store its
	// files by their path in the store.
	root  *db.FileNode
	files map[string]*db.FileNode
	store map[string]*storeFile
	// tools are the web tools of its store (T-60, wiki_tools.go).
	tools []db.ImportedTool
}

type wikiPage struct {
	area *wikiArea
	path string
	node *db.Node
	src  *pageSource
	// text is the page as the wiki holds it after its automatic sections were left out: what the export must give back.
	text  string
	title string
	// values are the values of its front matter.
	values map[string]string
}

type wikiReader struct {
	fsys     fs.FS
	areas    []*wikiArea
	byRef    map[string]*wikiArea
	byWikiID map[string][]*wikiPage
	// rights are the rights of the wiki, nil without them; the history names its authors by them (T-109).
	rights *rightsReader
	// refs are the keys of the front matter that name other pages (T-195).
	refs []WikiRefField
	// participants are the person pages that list their cases (T-200).
	participants []WikiParticipants
	pages        []*wikiPage
	// anchors are the headings of each page, for the anchors of links (T-57).
	anchors  map[*wikiPage]headingAnchors
	warnings []string
	broke    []string
	kept     int
	// blobs are the contents of the stores by their hash, each with one place it lies.
	blobs map[string]string
}

func (r *wikiReader) warn(name, message string) {
	r.warnings = append(r.warnings, name+": "+message)
}

// broken warns of a link or embedding that finds nothing, or less than it names.
func (r *wikiReader) broken(name, message string) {
	r.warn(name, message)
	r.broke = append(r.broke, r.warnings[len(r.warnings)-1])
}

// ReadWiki reads a Git Markdown wiki (T-28) into new spaces for db.ImportMany: the spaces its WikiManifest names, or the
// directory itself as one space as opts says. Directories become folders and Markdown files pages; everything else of
// the repository, the directory .git aside, is kept as it is in the record of its space. Each page keeps the record of how
// it was written, and the import checks that the export would write it back the same; the warnings name each page where
// not, and every link and embedding that finds nothing.
func ReadWiki(fsys fs.FS, opts WikiOptions) (WikiImport, error) {
	var out WikiImport
	r := &wikiReader{fsys: fsys, byRef: map[string]*wikiArea{}, byWikiID: map[string][]*wikiPage{}, blobs: map[string]string{},
		anchors: map[*wikiPage]headingAnchors{}}
	var rights *rightsReader
	data, err := fs.ReadFile(fsys, WikiManifest)
	switch {
	case err == nil:
		var m wikiManifest
		if err := yaml.Unmarshal(data, &m); err != nil {
			return out, fmt.Errorf("%s: %w", WikiManifest, err)
		}
		if m.Format != 1 {
			return out, fmt.Errorf("%s: format %d is not known, only 1", WikiManifest, m.Format)
		}
		if len(m.Spaces) == 0 {
			return out, fmt.Errorf("%s names no space", WikiManifest)
		}
		r.refs, r.participants = m.Refs, m.Participants
		if data, err := fs.ReadFile(fsys, WikiRights); err == nil {
			if rights, err = readRights(data, opts.Person); err != nil {
				return out, err
			}
			r.rights = rights
		} else if !errors.Is(err, fs.ErrNotExist) {
			return out, err
		}
		for _, s := range m.Spaces {
			if !fs.ValidPath(s.Dir) || s.Dir == "." || strings.HasPrefix(s.Dir, ".") || strings.Contains(s.Dir, "/") {
				return out, fmt.Errorf("%s: %q is not a directory of a space", WikiManifest, s.Dir)
			}
			r.areas = append(r.areas, &wikiArea{meta: s, repo: path.Join(SpacesDir, s.Dir, spaceRepo),
				src: areaSource{Ref: s.Ref, Dir: s.Dir, Tab: s.Tab, Created: s.Created, Archived: s.Archived, Refs: m.Refs,
					Participants: m.Participants}})
		}
	case errors.Is(err, fs.ErrNotExist):
		r.refs, r.participants = opts.Refs, opts.Participants
		archived := ""
		if opts.Archived {
			archived = "yes"
		}
		r.areas = append(r.areas, &wikiArea{meta: wikiSpaceMeta{Dir: ".", Ref: opts.Ref, Title: opts.Title, Archived: archived}, repo: ".",
			src: areaSource{Ref: opts.Ref, Single: true}})
	default:
		return out, err
	}
	if err := checkRefFields(r.refs); err != nil {
		return out, err
	}
	if err := checkParticipants(r.participants); err != nil {
		return out, err
	}
	var areas []*wikiArea
	for _, a := range r.areas {
		a.meta.Title = cleanTitle(a.meta.Title)
		if a.meta.Title == "" {
			return out, fmt.Errorf("the space in %q has no title", a.meta.Dir)
		}
		if a.meta.Private && (rights == nil || rights.rights.Spaces[a.meta.Ref].Owner == "") {
			// A private space without its owner would show someone's notes to whoever imports: it stays out.
			r.warn(a.meta.Dir, "a private space whose owner the rights do not name, it was left out")
			continue
		}
		if a.meta.Ref != "" {
			if r.byRef[a.meta.Ref] != nil {
				return out, fmt.Errorf("two spaces are named %q", a.meta.Ref)
			}
			r.byRef[a.meta.Ref] = a
		}
		a.pages, a.nodes, a.moves, a.files = map[string]*wikiPage{}, map[string]*db.Node{}, map[string]string{}, map[string]*db.FileNode{}
		// Visible to its owner only until rights are given: nothing is made wider to read than the wiki was.
		a.top = &db.Node{Object: db.Object{Kind: db.KindCollection, Title: a.meta.Title, Description: strings.TrimSpace(a.meta.Description),
			Access: db.AccessNone, Archived: a.meta.Archived != "" && !a.meta.Private, Private: a.meta.Private}}
		kids, err := r.dir(a, a.repo, "")
		if err != nil {
			return out, err
		}
		a.top.Kids = kids
		if moves, ok := a.src.Files[wikiMoves]; ok {
			a.readMoves(string(moves))
		}
		if store := path.Join(SpacesDir, a.meta.Dir, spaceStore); a.repo != "." {
			if info, err := fs.Stat(fsys, store); err == nil && info.IsDir() {
				// The files of the store, their authors by the codes of the wiki.
				login := func(code string) string {
					if rights == nil || code == "" {
						return ""
					}
					login, _, _ := rights.quietAccount(code)
					return login
				}
				if a.root, err = r.readStore(a, store, login); err != nil {
					return out, err
				}
			}
		}
		areas = append(areas, a)
	}
	r.areas = areas
	if len(r.areas) == 0 {
		return out, errors.New("no space to import")
	}
	// The history of each repository, onto the blocks as the files hold them today (T-109).
	if opts.Git != nil {
		now := opts.Now
		if now.IsZero() {
			now = time.Now()
		}
		limit := opts.Versions
		if limit == 0 {
			limit = MaxPageVersions
		}
		for _, a := range r.areas {
			if dir := opts.Git(a.repo); dir != "" {
				if err := r.history(a, dir, now, limit); err != nil {
					return out, fmt.Errorf("the history of %s: %w", a.meta.Dir, err)
				}
			}
		}
	}
	// The tables of the front matter, once the stores are read, so they find their files.
	for _, p := range r.pages {
		r.dataBlocks(p, p.values)
		r.fields(p)
	}
	r.indexIDs()
	// The pages the reference fields name, once every page has its key (T-195).
	for _, p := range r.pages {
		r.pageRefs(p)
		r.participation(p)
	}
	r.refLists()
	// The headings of every page as the wiki wrote them, before the links in them become links to objects.
	for _, p := range r.pages {
		heading := ""
		if m := titleLine.FindStringSubmatch(p.src.TitleLine); m != nil {
			heading = m[1]
		}
		r.anchors[p] = anchorsOf(heading, p.node.Blocks)
	}
	for _, p := range r.pages {
		r.relink(p)
	}
	r.check()
	for _, a := range r.areas {
		if rights != nil {
			a.src.Rights = rights.kept()
		}
		source, err := json.Marshal(wikiSource{Area: &a.src})
		if err != nil {
			return out, err
		}
		a.top.Source = source
		top := db.Top{Title: a.meta.Title, Node: a.top, Files: a.root, Tools: a.tools}
		if rights != nil {
			rights.space(a.meta.Ref, &top, a.meta.Private, a.meta.Archived != "", a.nodes, a.files)
		}
		if a.root != nil {
			// The files of a space are read and changed by whom the space gives it.
			a.root.Access, a.root.Entries = top.Node.Access, slices.Clone(top.Node.Entries)
		}
		out.Set.Tops = append(out.Set.Tops, top)
	}
	out.Expected = make(map[string][]byte, len(r.pages))
	for _, p := range r.pages {
		source, err := json.Marshal(wikiSource{Name: path.Base(p.path), Path: p.path, Title: p.title, Page: p.src})
		if err != nil {
			return out, err
		}
		p.node.Source = source
		out.Expected[path.Join(p.area.repo, p.path)] = encodeWiki(p.text, p.src)
	}
	for _, a := range r.areas {
		if a.meta.Ref != "" {
			out.Refs = append(out.Refs, a.meta.Ref)
		}
	}
	// The addresses the spaces had, before the accounts are planned: one may hold for a person the import makes (T-192).
	if out.Set.Addresses, err = r.addresses(); err != nil {
		return out, err
	}
	for _, sha := range slices.Sorted(mapKeys(r.blobs)) {
		out.Blobs = append(out.Blobs, Blob{SHA256: sha, Path: r.blobs[sha]})
	}
	out.Warnings, out.Broken = r.warnings, r.broke
	if rights != nil {
		out.Set.Groups = rights.groups()
		out.Warnings = append(out.Warnings, rights.warnings...)
		out.Locked, out.Admins = rights.Locked, rights.Admins
		out.Set.Locked = rights.Locked
		// The accounts of persons with a login and none yet, made first in the import (T-189).
		out.Set.NewAccounts = rights.newAccounts()
	}
	return out, nil
}

// dir reads a directory of a space: dir is its place in fsys, rel its path in the space.
func (r *wikiReader) dir(a *wikiArea, dir, rel string) ([]*db.Node, error) {
	entries, err := fs.ReadDir(r.fsys, dir)
	if err != nil {
		return nil, err
	}
	var kids []*db.Node
	names := map[*db.Node]string{}
	for _, e := range entries {
		name := e.Name()
		full, inArea := path.Join(dir, name), path.Join(rel, name)
		switch {
		case name == ".git":
			continue
		case e.IsDir():
			if strings.HasPrefix(name, ".") {
				if err := r.keepAll(a, full, inArea); err != nil {
					return nil, err
				}
				continue
			}
			sub, err := r.dir(a, full, inArea)
			if err != nil {
				return nil, err
			}
			title := cleanTitle(name)
			if title == "" {
				title = "Untitled"
			}
			source, err := json.Marshal(wikiSource{Name: name, Path: inArea, Title: title})
			if err != nil {
				return nil, err
			}
			n := &db.Node{Object: db.Object{Kind: db.KindFolder, Title: title}, Kids: sub, Source: source}
			kids, names[n] = append(kids, n), name
			a.nodes[strings.ToLower(inArea)] = n
		case e.Type().IsRegular() && path.Ext(name) == ".md" && !strings.HasPrefix(name, "."):
			n, err := r.page(a, full, inArea)
			if err != nil {
				return nil, err
			}
			kids, names[n] = append(kids, n), name
			a.nodes[strings.ToLower(inArea)] = n
		case e.Type().IsRegular():
			if err := r.keep(a, full, inArea); err != nil {
				return nil, err
			}
		default:
			r.warn(full, "left out, only regular files and directories are read")
		}
	}
	// The page of a folder first, then by name.
	slices.SortStableFunc(kids, func(x, y *db.Node) int {
		nx, ny := names[x], names[y]
		return cmp.Or(cmp.Compare(boolRank(ny == wikiOverview), boolRank(nx == wikiOverview)),
			cmp.Compare(strings.ToLower(nx), strings.ToLower(ny)), cmp.Compare(nx, ny))
	})
	return kids, nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// keepAll keeps every file below a directory whose name starts with a dot, such as .github.
func (r *wikiReader) keepAll(a *wikiArea, dir, rel string) error {
	return fs.WalkDir(r.fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		inArea := path.Join(rel, strings.TrimPrefix(strings.TrimPrefix(p, dir), "/"))
		switch {
		case d.IsDir():
			return nil
		case d.Type().IsRegular():
			return r.keep(a, p, inArea)
		}
		r.warn(p, "left out, only regular files and directories are read")
		return nil
	})
}

// keep holds a file that is not a page as it is, in the record of its space, within the bounds of a record.
func (r *wikiReader) keep(a *wikiArea, full, rel string) error {
	data, err := fs.ReadFile(r.fsys, full)
	if err != nil {
		return err
	}
	if len(data) > maxKeptFile || r.kept+len(data) > maxKept {
		r.warn(full, fmt.Sprintf("left out: files that are not pages are kept up to %d MiB each and %d MiB in all", maxKeptFile>>20, maxKept>>20))
		return nil
	}
	if a.src.Files == nil {
		a.src.Files = map[string][]byte{}
	}
	a.src.Files[rel] = data
	r.kept += len(data)
	return nil
}

// readMoves reads the file of moves: `old<TAB>new` per line, for files and folders.
func (a *wikiArea) readMoves(text string) {
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		from, to, ok := strings.Cut(line, "\t")
		if ok && strings.TrimSpace(from) != "" && strings.TrimSpace(to) != "" {
			a.moves[strings.ToLower(path.Clean(strings.TrimSpace(from)))] = path.Clean(strings.TrimSpace(to))
		}
	}
}

// moved follows the moves of a space from a path, at most ten steps, a folder moving what lies in it.
func (a *wikiArea) moved(p string) (string, bool) {
	changed := false
	for range 10 {
		key := strings.ToLower(p)
		if to, ok := a.moves[key]; ok {
			p, changed = to, true
			continue
		}
		found := false
		for dir := path.Dir(key); dir != "." && dir != "/"; dir = path.Dir(dir) {
			if to, ok := a.moves[dir]; ok {
				p, changed, found = to+p[len(dir):], true, true
				break
			}
		}
		if !found {
			break
		}
	}
	return p, changed
}

// page reads a Markdown file of a wiki.
func (r *wikiReader) page(a *wikiArea, full, rel string) (*db.Node, error) {
	f, err := r.fsys.Open(full)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, MaxPageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) > MaxPageBytes {
		return nil, fmt.Errorf("%s: larger than %d MiB, a page of a wiki is read whole or not at all", full, MaxPageBytes>>20)
	}
	return r.pageOf(a, full, rel, content), nil
}

// pageOf reads the content of a Markdown file of a wiki as a page.
func (r *wikiReader) pageOf(a *wikiArea, full, rel string, content []byte) *db.Node {
	src := &pageSource{}
	text, warnings := decodeWiki(content, src)
	for _, w := range warnings {
		r.warn(full, w)
	}
	n := &db.Node{Object: db.Object{Kind: db.KindPage}}
	body := text
	values := map[string]string{}
	if front, rest, ok := splitWikiFront(text); ok {
		src.Front, body, values = front, rest, frontValues(front)
	}
	src.WikiID = values["id"]
	src.Type, src.Art = values["type"], values["art"]
	n.PageKind, src.Overview = kindOf(src.Type, src.Art, rel)
	if d := values["description"]; len([]rune(d)) <= 1000 && d == strings.TrimSpace(d) && !strings.ContainsAny(d, "\n\r") {
		src.Description, n.Description = d, d
	} else {
		r.warn(full, "description is longer than 1000 characters or not one line, it is kept in the front matter only")
	}
	if checked := values["geprüft"]; checked != "" {
		if who, day, ok := pagekind.ParseChecked(checked); ok {
			n.CheckedName, n.CheckedAt = who, day
		} else {
			r.warn(full, fmt.Sprintf("geprüft %q is not `<KÜRZEL> <JJJJ-MM-TT>`, the page comes in unchecked", checked))
		}
	}
	body = r.dropAuto(full, body)
	p := &wikiPage{area: a, path: rel, node: n, src: src, values: values}
	p.text = src.Front + body
	if t := values["title"]; t != "" && cleanTitle(t) == t {
		src.FrontTitle, n.Title = true, t
	}
	rest := r.head(p, body)
	r.blocks(p, full, body, rest)
	if n.Title == "" {
		n.Title = cleanTitle(strings.TrimSuffix(path.Base(rel), ".md"))
	}
	if n.Title == "" {
		n.Title = "Untitled"
	}
	p.title = n.Title
	r.pages = append(r.pages, p)
	a.pages[strings.ToLower(rel)] = p
	// The id names the page as written by NFKC, so one that looks the same finds it; one that mixes Latin with Cyrillic
	// or Greek letters names no page (review of T-22a).
	if key := document.NormalID(src.WikiID); key != "" {
		if scripts := document.MixedScript(key); scripts != "" {
			r.warn(rel, fmt.Sprintf("its id %q mixes letters of %s that look alike, embeddings of it find no page", src.WikiID, scripts))
		} else {
			r.byWikiID[key] = append(r.byWikiID[key], p)
		}
	}
	return n
}

// history reads the Git history of the repository of a space, in dir on the disk, into the versions of its pages
// (T-109). A state of a page in a commit is read as the page is read today, with nothing named; one that is not a page
// (larger than a page may be) is left out.
func (r *wikiReader) history(a *wikiArea, dir string, now time.Time, limit int) error {
	pages := slices.SortedFunc(maps.Values(a.pages), func(x, y *wikiPage) int { return strings.Compare(x.path, y.path) })
	paths := make([]string, len(pages))
	for i, p := range pages {
		paths[i] = p.path
	}
	// .umzuege as the wiki wrote it, by the path a page moved to: where it came from.
	came := map[string][]string{}
	for line := range strings.SplitSeq(strings.ReplaceAll(string(a.src.Files[wikiMoves]), "\r\n", "\n"), "\n") {
		from, to, ok := strings.Cut(line, "\t")
		if from, to = path.Clean(strings.TrimSpace(from)), path.Clean(strings.TrimSpace(to)); ok && from != "." && to != "." {
			came[strings.ToLower(to)] = append(came[strings.ToLower(to)], from)
		}
	}
	h, err := readGitHistory(context.Background(), dir, limit, paths, func(to string) []string { return came[strings.ToLower(to)] }, r.rights.sameRules(a.meta.Ref))
	if err != nil || h == nil {
		return err
	}
	for _, w := range h.warnings {
		r.warn(a.meta.Dir, w)
	}
	for _, p := range pages {
		versions := h.versions[p.path]
		if len(versions) == 0 {
			continue
		}
		var states []historyState
		left := 0
		unreadable := 0
		for i := len(versions) - 1; i >= 0; i-- {
			content, err := h.content(versions[i])
			if err != nil {
				// A blob that is not there (a partial clone) or broken: that state is left out.
				unreadable++
				continue
			}
			if len(content) > MaxPageBytes {
				left++
				continue
			}
			quiet := &wikiReader{byWikiID: map[string][]*wikiPage{}}
			n := quiet.pageOf(&wikiArea{pages: map[string]*wikiPage{}}, p.path, p.path, content)
			blocks := make([]string, len(n.Blocks))
			for j, b := range n.Blocks {
				blocks[j] = b.Body
			}
			states = append(states, historyState{blocks: blocks, author: r.rights.authorName(versions[i].author, versions[i].mail), at: versions[i].at})
		}
		raw := make([]string, len(p.node.Blocks))
		for i, b := range p.node.Blocks {
			raw[i] = b.Body
		}
		p.node.History, p.node.NextBlock = blockHistory(p.node.Blocks, raw, states, p.node.NextBlock, now)
		if d := h.dropped[p.path]; d > 0 {
			r.warn(p.path, fmt.Sprintf("%d older versions of its history were left out, a page brings its newest %d (--versions)", d, limit))
		}
		if left > 0 {
			r.warn(p.path, fmt.Sprintf("%d versions of its history were left out, larger than %d MiB", left, MaxPageBytes>>20))
		}
		if unreadable > 0 {
			r.warn(p.path, fmt.Sprintf("%d versions of its history were left out, their content is not in the repository", unreadable))
		}
	}
	return nil
}

// splitWikiFront cuts front matter off a page: a first line `---` up to the next line `---`, both included with their
// line ends.
func splitWikiFront(text string) (front, body string, ok bool) {
	if !strings.HasPrefix(text, "---\n") {
		return "", text, false
	}
	at := 4
	for at <= len(text) {
		end := strings.IndexByte(text[at:], '\n')
		line := text[at:]
		if end >= 0 {
			line = text[at : at+end]
		}
		if line == "---" {
			if end < 0 {
				return text, "", true
			}
			return text[:at+end+1], text[at+end+1:], true
		}
		if end < 0 {
			break
		}
		at += end + 1
	}
	return "", text, false
}

// dropAuto leaves out every section whose heading of level 2 ends on " (automatisch)", up to the next heading of level 1
// or 2: the wiki computes it when the page is shown, and UnderDoc keeps none of it.
func (r *wikiReader) dropAuto(file, body string) string {
	lines := strings.Split(body, "\n")
	out := lines[:0:0]
	f := &fences{}
	dropping := false
	for _, line := range lines {
		code := f.inside(line)
		if !code {
			if m := autoHeading.FindStringSubmatch(line); m != nil && strings.HasSuffix(m[1], wikiAuto) {
				dropping = true
				r.warn(file, fmt.Sprintf("the automatic section %q was left out", m[1]))
				continue
			}
			if dropping && upToH2.MatchString(line) {
				dropping = false
			}
		}
		if !dropping {
			out = append(out, line)
		}
	}
	// A section runs from the start of its heading to the start of the next heading or the end: one that ends the file
	// leaves the line end before it.
	if dropping {
		out = append(out, "")
	}
	return strings.Join(out, "\n")
}

// head reads the lines that open a page: the heading of level 1 that gives the title, and after it the line of tags.
// It returns where the body goes on after them.
func (r *wikiReader) head(p *wikiPage, body string) int {
	at := 0
	pre := 0
	for strings.HasPrefix(body[at:], "\n") {
		at++
		pre++
	}
	line, next := lineAt(body, at)
	if !p.src.FrontTitle {
		if m := titleLine.FindStringSubmatch(line); m != nil && cleanTitle(m[1]) != "" && next > at {
			p.node.Title = cleanTitle(m[1])
			p.src.TitleLine = line
			at = next - 1
			p.src.TitleGap, at = countLF(body, at)
			line, next = lineAt(body, at)
		}
	}
	if m := tagsLine.FindStringSubmatch(line); m != nil && (p.src.TitleLine != "" || p.src.FrontTitle || at == pre) {
		tags := strings.Fields(strings.ReplaceAll(m[1], "#", " "))
		if clean, err := db.CleanTags(tags); err == nil && equalTags(clean, tags) && len(tags) > 0 {
			p.node.Tags, p.src.Tags, p.src.TagsLine = tags, tags, line
			at = next - 1
			p.src.TagsGap, at = countLF(body, at)
		}
	}
	if p.src.TitleLine == "" && p.src.TagsLine == "" {
		return 0
	}
	p.src.Pre = pre
	return at
}

// lineAt is the line that starts at at, and where the line after it starts (len+1 past the end for the last line).
func lineAt(s string, at int) (string, int) {
	if at >= len(s) {
		return "", at
	}
	end := strings.IndexByte(s[at:], '\n')
	if end < 0 {
		return s[at:], len(s) + 1
	}
	return s[at : at+end], at + end + 1
}

// countLF counts the line ends from at on, and says where the text goes on after them.
func countLF(s string, at int) (int, int) {
	n := 0
	for at < len(s) && s[at] == '\n' {
		n++
		at++
	}
	return n, at
}

// blocks splits the rest of the body as any import does (before each heading of level 1 to 3 outside fenced code), and
// keeps the line ends between the blocks, so they come back as they were.
func (r *wikiReader) blocks(p *wikiPage, file, body string, from int) {
	rest := body[from:]
	var blocks []db.Block
	for _, c := range splitHeadings(strings.Split(rest, "\n")) {
		text := trimBody(strings.Join(c.lines, "\n"))
		if text == "" {
			continue
		}
		for _, piece := range fit(text, db.MaxBlock) {
			blocks = append(blocks, db.Block{Body: piece})
		}
	}
	pg := page{Blocks: blocks}
	pg.numberBlocks()
	p.node.Blocks, p.node.NextBlock = pg.Blocks, pg.Next
	p.src.Blocks = map[string]blockSource{}
	at := 0
	if p.src.TitleLine == "" && p.src.TagsLine == "" {
		p.src.Pre, at = countLF(rest, 0)
	}
	for i, b := range p.node.Blocks {
		start := strings.Index(rest[at:], b.Body)
		if start < 0 || strings.Trim(rest[at:at+start], "\n") != "" {
			r.warn(file, "a block does not come back exactly, the export writes it after a blank line")
			continue
		}
		at += start + len(b.Body)
		gap, end := countLF(rest, at)
		next := ""
		if i+1 < len(p.node.Blocks) {
			next = p.node.Blocks[i+1].ID
		}
		p.src.Blocks[b.ID] = blockSource{Gap: gap, Next: next}
		at = end
	}
}

// indexIDs makes every page known by its `id:` once; a second page with the same one makes it ambiguous.
func (r *wikiReader) indexIDs() {
	for i, p := range r.pages {
		p.node.Key = fmt.Sprintf("wiki-%d", i+1)
	}
	for id, ps := range r.byWikiID {
		if len(ps) > 1 {
			r.broken(ps[1].path, fmt.Sprintf("id %q is used by %d pages, embeddings of it find none", id, len(ps)))
		}
	}
}

// find is the page a link from a page of a space names by path: relative to the page, or from the root of the space
// with a slash in front; a folder means its page; the moves of the space are followed.
func (a *wikiArea) find(from, target string) *wikiPage {
	var p string
	if strings.HasPrefix(target, "/") {
		p = path.Clean(strings.TrimPrefix(target, "/"))
	} else {
		p = path.Join(path.Dir(from), target)
	}
	if strings.HasPrefix(p, "../") || p == ".." {
		return nil
	}
	for _, candidate := range []string{p, path.Join(p, wikiOverview)} {
		if page := a.pages[strings.ToLower(candidate)]; page != nil {
			return page
		}
	}
	if to, ok := a.moved(p); ok {
		for _, candidate := range []string{to, path.Join(to, wikiOverview)} {
			if page := a.pages[strings.ToLower(candidate)]; page != nil {
				return page
			}
		}
	}
	return nil
}

// relink turns the links of a page into links to the objects they name, and its embeddings by `id:` into embeddings of
// the objects, keeping each link as written in the record of its block.
func (r *wikiReader) relink(p *wikiPage) {
	for i, b := range p.node.Blocks {
		var links []linkSource
		var f fences
		lines := strings.Split(b.Body, "\n")
		for k, line := range lines {
			if f.inside(line) {
				continue
			}
			var b strings.Builder
			last := 0
			for _, at := range anyLink.FindAllStringIndex(line, -1) {
				m := line[at[0]:at[1]]
				// An image: the text before the address opens with ![.
				open := strings.LastIndex(line[:at[0]], "[")
				image := !strings.HasPrefix(m, "[[") && open > 0 && line[open-1] == '!'
				out, to := r.link(p, m, image)
				b.WriteString(line[last:at[0]])
				last = at[1]
				if to == nil {
					b.WriteString(m)
					continue
				}
				links = append(links, linkSource{In: m, Out: strings.Replace(out, to.key, keyMark, 1), Ref: to.ref, Path: to.path})
				b.WriteString(out)
			}
			line = b.String() + line[last:]
			line = wikiRef.ReplaceAllStringFunc(line, func(m string) string {
				parts := wikiRef.FindStringSubmatch(m)
				targets := r.byWikiID[document.NormalID(parts[2])]
				if len(targets) != 1 {
					r.broken(p.path, fmt.Sprintf("embedding of %q finds no page with that id, it stays as written", parts[2]))
					return m
				}
				to := targets[0]
				anchor := parts[3]
				if anchor != "" {
					if block := blockOfPart(to.node.Blocks, anchor[1:]); block != "" {
						anchor = "#" + block + "." + anchor[1:]
					} else {
						r.broken(p.path, fmt.Sprintf("embedding of %q%s finds no such part, it embeds the page", parts[2], anchor))
					}
				}
				return parts[1] + to.node.Key + anchor + `"`
			})
			lines[k] = line
		}
		p.node.Blocks[i].Body = strings.Join(lines, "\n")
		if len(links) > 0 {
			bs := p.src.Blocks[b.ID]
			bs.Links = links
			p.src.Blocks[b.ID] = bs
		}
	}
}

// blockOfPart is the block of a page that opens the part.
func blockOfPart(blocks []db.Block, part string) string {
	for _, b := range blocks {
		for _, m := range partMark.FindAllStringSubmatch(b.Body, -1) {
			if m[1] == part {
				return b.ID
			}
		}
	}
	return ""
}

// linkTarget is what a link of a wiki names: a page by the key of the import, or a file of a store by its ID; its space,
// and its path there (ablage/<path> for a file).
type linkTarget struct {
	key, ref, path string
}

func pageTarget(p *wikiPage) *linkTarget {
	return &linkTarget{key: p.node.Key, ref: p.area.meta.Ref, path: p.path}
}

// link reads one link of a page and says what it becomes and what it names, or nil where it stays as written: a link
// that leaves the wiki and a link that finds nothing. A link to a file of the store, `datei:<name>`, becomes a link to the
// file, an image its content.
func (r *wikiReader) link(p *wikiPage, m string, image bool) (string, *linkTarget) {
	if strings.HasPrefix(m, "[[") {
		inner := strings.TrimSuffix(strings.TrimPrefix(m, "[["), "]]")
		target, label, _ := strings.Cut(inner, "|")
		target, anchor, _ := strings.Cut(target, "#")
		to := r.wikiLinkTarget(p, strings.TrimSpace(target))
		if to == nil {
			r.broken(p.path, fmt.Sprintf("link %s finds no page, it stays as written", m))
			return m, nil
		}
		if label = strings.TrimSpace(label); label == "" {
			label = to.node.Title
		}
		if anchor != "" {
			if own := r.anchors[to].headingOf(anchor); own != "" {
				anchor = "#" + own
			} else {
				anchor = ""
			}
		}
		return "[" + label + "](/o/" + to.node.Key + anchor + ")", pageTarget(to)
	}
	address := strings.TrimSuffix(strings.TrimPrefix(m, "]("), ")")
	address = strings.TrimSuffix(strings.TrimPrefix(address, "<"), ">")
	target, anchor, hasAnchor := strings.Cut(address, "#")
	if hasAnchor {
		anchor = "#" + anchor
	}
	if name, ok := strings.CutPrefix(target, "datei:"); ok {
		f := p.area.storeFile(name)
		if f == nil {
			r.broken(p.path, fmt.Sprintf("link to %s finds no file in the store of the space, it stays as written", target))
			return m, nil
		}
		to := &linkTarget{key: f.node.ID, ref: p.area.meta.Ref, path: path.Join("ablage", f.path)}
		if image {
			return "](" + db.FilePath(f.node.ID) + anchor + ")", to
		}
		return "](/o/" + f.node.ID + anchor + ")", to
	}
	if target == "" && len(anchor) > 1 {
		// A link to a heading of the page itself.
		own, ok := r.headingAnchor(p, p, anchor)
		if !ok || own == anchor || own == "" {
			// A link to the title of the page itself stays as written: the page is where it is.
			return m, nil
		}
		return "](" + own + ")", pageTarget(p)
	}
	if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "/o/") {
		return m, nil
	}
	area, rest := p.area, target
	from := p.path
	if ref, path, ok := r.refOf(target); ok {
		area, rest, from = r.byRef[ref], path, ""
		rest = "/" + strings.TrimPrefix(rest, "/")
	} else if !strings.HasSuffix(target, ".md") && !strings.HasSuffix(target, "/") {
		return m, nil
	}
	unescaped, err := url.PathUnescape(rest)
	if err != nil {
		unescaped = rest
	}
	to := area.find(from, unescaped)
	if to == nil {
		r.broken(p.path, fmt.Sprintf("link to %s finds no page, it stays as written", target))
		return m, nil
	}
	if len(anchor) > 1 {
		if own, ok := r.headingAnchor(p, to, anchor); ok {
			// The title is no heading here: a link to it links the page.
			anchor = own
		}
	}
	return "](/o/" + to.node.Key + anchor + ")", pageTarget(to)
}

// headingAnchor is the anchor (with its #) a link from a page gives a heading of the page to: GitHub's slug of the
// heading, which the wiki links by, becomes the anchor of UnderDoc (T-57). An anchor that names no heading stays as it
// is, and the warnings name it.
func (r *wikiReader) headingAnchor(from, to *wikiPage, anchor string) (string, bool) {
	own, ok := r.anchors[to].resolve(anchor[1:])
	if !ok {
		r.broken(from.path, fmt.Sprintf("the anchor %s finds no heading of %s, it stays as written", anchor, to.path))
		return anchor, false
	}
	if own == "" {
		return "", true
	}
	return "#" + own, true
}

// storeFile finds the file of a link `datei:<name>` in the store of the space: in dateien/ first, else the only one of
// that name anywhere in the store.
func (a *wikiArea) storeFile(name string) *storeFile {
	if f := a.store["dateien/"+name]; f != nil {
		return f
	}
	var found *storeFile
	for p, f := range a.store {
		if path.Base(p) == name {
			if found != nil {
				return nil
			}
			found = f
		}
	}
	return found
}

// refOf reads a link with the name of a space in front, such as `team:Wiki/x.md` or `abt:XY:Wiki/x.md`: the longest name
// of a space of this import that the address starts with, followed by a colon.
func (r *wikiReader) refOf(target string) (string, string, bool) {
	best := ""
	for ref := range r.byRef {
		if strings.HasPrefix(target, ref+":") && len(ref) > len(best) {
			best = ref
		}
	}
	if best == "" {
		return "", "", false
	}
	return best, target[len(best)+1:], true
}

// wikiLinkTarget finds the page of a link [[…]]: by `id:`, by path in the space, by file name or by title, where only one
// page of the space has it.
func (r *wikiReader) wikiLinkTarget(p *wikiPage, target string) *wikiPage {
	if target == "" {
		return nil
	}
	if ps := r.byWikiID[document.NormalID(target)]; len(ps) == 1 {
		return ps[0]
	}
	if to := p.area.find(p.path, target); to != nil {
		return to
	}
	if to := p.area.find(p.path, target+".md"); to != nil {
		return to
	}
	var found []*wikiPage
	for _, q := range p.area.pages {
		base := strings.TrimSuffix(path.Base(q.path), ".md")
		if strings.EqualFold(base, target) || strings.EqualFold(q.node.Title, target) {
			found = append(found, q)
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return nil
}

// check writes every page back as the export would and names each that would not come back the same.
func (r *wikiReader) check() {
	index := newWikiIndex()
	for _, p := range r.pages {
		t := &wikiTarget{ID: p.node.Key, Ref: p.area.meta.Ref, Path: p.path, WikiID: p.src.WikiID, page: p.node,
			title: titleHeading(p.node, p.src, p.title)}
		index.byID[t.ID] = t
		index.byImport[placeKey(t.Ref, t.Path)] = t
	}
	for _, a := range r.areas {
		for rel, f := range a.store {
			t := &wikiTarget{ID: f.node.ID, Ref: a.meta.Ref, Path: path.Join("ablage", rel), File: true}
			index.byID[t.ID] = t
			index.byImport[placeKey(t.Ref, t.Path)] = t
		}
	}
	for _, p := range r.pages {
		rd := &renderer{index: index}
		self := index.byID[p.node.Key]
		got := rd.page(p.node, p.src, self, p.title)
		want := encodeWiki(p.text, p.src)
		if string(got) != string(want) {
			r.warn(p.path, "would not be written back exactly by the export: "+firstDifference(string(want), string(got)))
		}
	}
}

// firstDifference names the first line where two texts differ.
func firstDifference(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b || i >= len(w) || i >= len(g) {
			return fmt.Sprintf("line %d is %q, it would be %q", i+1, a, b)
		}
	}
	return "they differ"
}
