// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"cmp"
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
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/markdown"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// MaxPageBytes is the largest Markdown file that is read, as in the folder source.
const MaxPageBytes = 8 << 20

// maxBlockNumber keeps block IDs within the form the database accepts, b1 to b999999999.
const maxBlockNumber = 999999999

var (
	markerLine  = regexp.MustCompile(`^ {0,3}<!-- block (b[0-9]+)(?: align=(center|right))? -->[ \t]*$`)
	headingLine = regexp.MustCompile(`^ {0,3}#{1,3}([ \t]|$)`)
	titleLine   = regexp.MustCompile(`^ {0,3}#[ \t]+(.*?)[ \t#]*$`)
	validBlock  = regexp.MustCompile(`^b[1-9][0-9]{0,8}$`)
)

// chunk is the text of one block before it is checked, with the ID of its marker if it had one.
type chunk struct {
	id    string
	align string
	lines []string
}

// page is a Markdown file as the import reads it.
type page struct {
	Meta     pageMeta
	Title    string
	Blocks   []db.Block
	Next     int
	Warnings []string
	// Marked tells that its blocks came from the markers of an export; TitleHeading is the text of the heading of level 1
	// that was left out as the title, or "". Anchors of links need both (T-57).
	Marked       bool
	TitleHeading string
}

// normalize accepts what editors write: a byte order mark, CRLF line ends and broken encodings.
func normalize(content []byte) []byte {
	content = bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))
	content = bytes.ToValidUTF8(content, []byte("�"))
	return bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
}

// fences follows fenced code line by line, so that a marker or heading inside code stays text.
type fences struct {
	char  byte
	count int
}

// inside reports whether a line is inside fenced code, the opening and closing lines included.
func (f *fences) inside(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return f.count > 0
	}
	run := 0
	if trimmed != "" && (trimmed[0] == '`' || trimmed[0] == '~') {
		for run < len(trimmed) && trimmed[run] == trimmed[0] {
			run++
		}
	}
	switch {
	case f.count == 0 && run >= 3:
		f.char, f.count = trimmed[0], run
		return true
	case f.count > 0 && run >= f.count && trimmed[0] == f.char && strings.TrimSpace(trimmed[run:]) == "":
		f.count = 0
		return true
	}
	return f.count > 0
}

// parsePage reads one Markdown file. Blocks come from the markers the export writes; a file without markers is split
// before each heading of level 1 to 3 outside fenced code, and a heading of level 1 that opens it and only repeats the
// title is left out. Block IDs from markers are kept where valid and not used before in the file; every other block gets
// the next free number after the highest, and never before the next_block in the front matter.
func parsePage(content []byte, fileName string) page {
	content = normalize(content)
	var p page
	yamlPart, body, found := markdown.SplitFrontMatter(content)
	if found {
		if err := yaml.Unmarshal(yamlPart, &p.Meta); err != nil {
			p.Warnings = append(p.Warnings, "front matter is not valid YAML, it was left out")
			p.Meta = pageMeta{}
		}
	}
	p.Title = cleanTitle(p.Meta.Title)
	if p.Title == "" {
		p.Title = cleanTitle(markdown.Parse(body).Heading)
	}
	if p.Title == "" {
		p.Title = cleanTitle(strings.TrimSuffix(fileName, path.Ext(fileName)))
	}
	if p.Title == "" {
		p.Title = "Untitled"
	}

	chunks := []chunk{{}}
	marked := false
	lines := strings.Split(string(body), "\n")
	f := &fences{}
	for _, line := range lines {
		if f.inside(line) {
			chunks[len(chunks)-1].lines = append(chunks[len(chunks)-1].lines, line)
			continue
		}
		if m := markerLine.FindStringSubmatch(line); m != nil {
			chunks = append(chunks, chunk{id: m[1], align: m[2]})
			marked = true
			continue
		}
		chunks[len(chunks)-1].lines = append(chunks[len(chunks)-1].lines, line)
	}
	p.Marked = marked
	if !marked {
		rest := dropTitle(lines, p.Title)
		if len(rest) < len(lines) {
			p.TitleHeading = titleLine.FindStringSubmatch(lines[len(lines)-len(rest)-1])[1]
		}
		chunks = splitHeadings(rest)
	}
	p.fill(chunks)
	return p
}

// fill makes the blocks of a page of its chunks and numbers them.
func (p *page) fill(chunks []chunk) {
	for _, c := range chunks {
		text := trimBody(strings.Join(c.lines, "\n"))
		if text == "" && c.id == "" {
			continue
		}
		for j, piece := range fit(text, db.MaxBlock) {
			b := db.Block{Body: piece, Align: c.align}
			if j == 0 {
				b.ID = c.id
			}
			p.Blocks = append(p.Blocks, b)
		}
	}
	p.numberBlocks()
}

// numberBlocks keeps the IDs that are valid and not taken earlier in the page, and numbers the rest after them.
func (p *page) numberBlocks() {
	used := map[string]bool{}
	highest := 0
	for i, b := range p.Blocks {
		if b.ID == "" {
			continue
		}
		if !validBlock.MatchString(b.ID) || used[b.ID] {
			p.Warnings = append(p.Warnings, fmt.Sprintf("block %s is not valid or used twice, it got a new ID", b.ID))
			p.Blocks[i].ID = ""
			continue
		}
		used[b.ID] = true
		number, _ := strconv.Atoi(b.ID[1:])
		highest = max(highest, number)
	}
	p.Next = highest + 1
	if p.Meta.NextBlock > p.Next && p.Meta.NextBlock <= maxBlockNumber {
		p.Next = p.Meta.NextBlock
	}
	for i := range p.Blocks {
		if p.Blocks[i].ID == "" {
			p.Blocks[i].ID = "b" + strconv.Itoa(p.Next)
			p.Next++
		}
	}
}

// nextAfter is the number after the highest block ID.
func nextAfter(blocks []db.Block) int {
	highest := 0
	for _, b := range blocks {
		if number, err := strconv.Atoi(strings.TrimPrefix(b.ID, "b")); err == nil {
			highest = max(highest, number)
		}
	}
	return highest + 1
}

// dropTitle leaves out a first heading of level 1 that only repeats the title, which the page shows anyway.
func dropTitle(lines []string, title string) []string {
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if m := titleLine.FindStringSubmatch(line); m != nil && cleanTitle(m[1]) == title {
			return lines[i+1:]
		}
		break
	}
	return lines
}

// splitHeadings cuts lines before each heading of level 1 to 3 outside fenced code.
func splitHeadings(lines []string) []chunk {
	out := []chunk{{}}
	f := &fences{}
	for _, line := range lines {
		if !f.inside(line) && headingLine.MatchString(line) {
			out = append(out, chunk{})
		}
		out[len(out)-1].lines = append(out[len(out)-1].lines, line)
	}
	return out
}

// fit cuts a text that is longer than limit characters into pieces that are not: at blank lines where it can, else at
// line ends, else anywhere.
func fit(text string, limit int) []string {
	if len([]rune(text)) <= limit {
		return []string{text}
	}
	var out []string
	var current []string
	size := 0
	flush := func() {
		if len(current) > 0 {
			out = append(out, strings.Join(current, "\n\n"))
			current, size = nil, 0
		}
	}
	for _, part := range strings.Split(text, "\n\n") {
		n := len([]rune(part))
		if n > limit {
			flush()
			out = append(out, fitLines(part, limit)...)
			continue
		}
		if size > 0 && size+2+n > limit {
			flush()
		}
		if size > 0 {
			size += 2
		}
		current = append(current, part)
		size += n
	}
	flush()
	return out
}

func fitLines(text string, limit int) []string {
	var out []string
	var b strings.Builder
	size := 0
	for _, line := range strings.Split(text, "\n") {
		r := []rune(line)
		for len(r) > limit {
			if size > 0 {
				out, size = append(out, b.String()), 0
				b.Reset()
			}
			out, r = append(out, string(r[:limit])), r[limit:]
		}
		if size > 0 && size+1+len(r) > limit {
			out, size = append(out, b.String()), 0
			b.Reset()
		}
		if size > 0 {
			b.WriteByte('\n')
			size++
		}
		b.WriteString(string(r))
		size += len(r)
	}
	if size > 0 || len(out) == 0 {
		out = append(out, b.String())
	}
	return out
}

// cleanTitle makes a title the database takes: one line, at most 200 characters.
func cleanTitle(title string) string {
	r := []rune(strings.Join(strings.Fields(title), " "))
	if len(r) > 200 {
		r = r[:200]
	}
	return strings.TrimSpace(string(r))
}

func cleanAccess(access string) (string, bool) {
	switch access {
	case "", "edit", "comment", "read", "manage", db.RoleMembers, db.AccessNone:
		return access, true
	}
	return "", false
}

type reader struct {
	fsys fs.FS
	// html reads HTML files as pages too (T-208), in a zip only: the folders a directory import reads stay as they were.
	html     bool
	warnings []string
	// pages are the pages read, by path, so links between them can point at the pages after the import.
	pages []readPage
}

type readPage struct {
	file string
	node *db.Node
	// title is the heading of level 1 left out as the title, marked that the blocks came from markers (page).
	title  string
	marked bool
}

// tags keeps the tags of a file as the database keeps them; tags it cannot keep are named in the warnings and left out.
func (r *reader) tags(name string, tags []string) []string {
	clean, err := db.CleanTags(tags)
	if err != nil {
		r.warn(name, "tags left out: "+err.Error())
		return nil
	}
	return clean
}

// rights reads the entries of rights of an object (T-15): each names one holder, and the import looks it up by that name.
// An entry that names none or more than one is left out with a warning; the import says which holders it does not know.
func (r *reader) rights(file string, in []rightsEntry) []db.RightsEntry {
	out, problems := rightsIn(in)
	for _, p := range problems {
		r.warn(file, p)
	}
	return out
}

// rightsIn turns the entries of rights of a file into those of the database, and says which it left out.
func rightsIn(in []rightsEntry) ([]db.RightsEntry, []string) {
	var out []db.RightsEntry
	var problems []string
	for i, e := range in {
		var got []db.RightsEntry
		if e.Person != "" {
			got = append(got, db.RightsEntry{Kind: db.ToPerson, Name: e.Person, Subgroups: true})
		}
		if e.Group != "" {
			got = append(got, db.RightsEntry{Kind: db.ToGroup, Name: e.Group, Subgroups: e.Subgroups == nil || *e.Subgroups, Synced: e.Synced})
		}
		if e.Everyone {
			got = append(got, db.RightsEntry{Kind: db.ToTenant, Subgroups: true})
		}
		if e.Agents {
			got = append(got, db.RightsEntry{Kind: db.ToAgents, Subgroups: true})
		}
		if len(got) != 1 {
			problems = append(problems, fmt.Sprintf("entry %d of the rights names %d holders, not one; it was left out", i+1, len(got)))
			continue
		}
		got[0].Allow, got[0].Deny = e.Allow, e.Deny
		out = append(out, got[0])
	}
	return out, problems
}

func (r *reader) warn(name, message string) {
	r.warnings = append(r.warnings, name+": "+message)
}

// Read reads a tree of files into a node for db.Import: an export of UnderDoc, or any folder of Markdown files like the
// folder source. The root directory becomes the collection; directories become folders, or collections if their MetaFile
// says so; a directory beside a page with the same name holds the children of that page. Entries starting with a dot
// and anything that is not a regular file or directory are left out, other files are named in the warnings.
func Read(fsys fs.FS) (*db.Node, []string, error) {
	r, root, err := read(fsys, false)
	if err != nil {
		return nil, nil, err
	}
	return root, r.warnings, nil
}

// read is Read with the reader, which knows the file of every page (zip.go); with html, HTML files are pages too.
func read(fsys fs.FS, html bool) (*reader, *db.Node, error) {
	r := &reader{fsys: fsys, html: html}
	root, err := r.dir(".", "")
	if err != nil {
		return nil, nil, err
	}
	root.Kind = db.KindCollection
	if err := r.sources(root); err != nil {
		return nil, nil, err
	}
	r.relink()
	return r, root, nil
}

// maxSources bounds the SourcesFile of a collection.
const maxSources = 256 << 20

// sources gives the objects read the records of where they came from that the SourcesFile of the collection holds (T-56),
// by the ID they were written with; a record that is no JSON, too large or of no object read is named and left out.
func (r *reader) sources(root *db.Node) error {
	f, err := r.fsys.Open(SourcesFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxSources+1))
	if err != nil {
		return err
	}
	if len(data) > maxSources {
		r.warn(SourcesFile, fmt.Sprintf("larger than %d MiB, where the objects came from was left out", maxSources>>20))
		return nil
	}
	var records map[string]json.RawMessage
	if err := json.Unmarshal(data, &records); err != nil {
		r.warn(SourcesFile, "not valid JSON, where the objects came from was left out")
		return nil
	}
	byID := map[string]*db.Node{}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		if n.ID != "" {
			byID[n.ID] = n
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(root)
	for _, id := range slices.Sorted(maps.Keys(records)) {
		record := records[id]
		switch n := byID[id]; {
		case n == nil:
			r.warn(SourcesFile, fmt.Sprintf("%s is no object of the collection, where it came from was left out", id))
		case len(record) > db.MaxSource || string(record) == "null":
			r.warn(SourcesFile, fmt.Sprintf("%s: the record of where it came from is empty or larger than %d MiB, it was left out", id, db.MaxSource>>20))
		default:
			n.Source = []byte(record)
		}
	}
	return nil
}

var (
	// fileLink is a link to a Markdown file, or to an HTML file, which a zip brings as a page too (T-208).
	fileLink = regexp.MustCompile(`\]\(<?([^()\s<>]+?\.(?:md|html?)|[^()<>]+?\.(?:md|html?))>?(#[^)\s]*)?\)`)
	wikiLink = regexp.MustCompile(`\[\[([^\]|#]*)(#[^\]|]*)?(?:\|([^\]]*))?\]\]`)
	// selfLink is a link to a heading of the page itself.
	selfLink = regexp.MustCompile(`\]\(#[^()\s<>]+\)`)
)

// relink turns the links between the pages read into links to the objects they become: a relative link to a Markdown file
// and a link [[page]] by ID, path, file name or title. Each page gets a key, which db.Import replaces with its new ID. A
// link that finds no page, and anything in fenced code, stays as written; the list of problems names what stays broken.
func (r *reader) relink() {
	byPath, byID, byName := map[string]*readPage{}, map[string]*readPage{}, map[string][]*readPage{}
	for i := range r.pages {
		p := &r.pages[i]
		p.node.Key = fmt.Sprintf("import-%d", i+1)
		byPath[strings.ToLower(p.file)] = p
		if p.node.ID != "" {
			byID[p.node.ID] = p
		}
		base := strings.ToLower(strings.TrimSuffix(path.Base(p.file), path.Ext(p.file)))
		byName[base] = append(byName[base], p)
		if title := strings.ToLower(p.node.Title); title != base {
			byName[title] = append(byName[title], p)
		}
	}
	find := func(from, target string) *readPage {
		target = strings.TrimSpace(target)
		if p, ok := byID[target]; ok {
			return p
		}
		for _, candidate := range []string{path.Join(path.Dir(from), target), path.Clean(strings.TrimPrefix(target, "/"))} {
			for _, ext := range []string{"", ".md"} {
				if p, ok := byPath[strings.ToLower(candidate+ext)]; ok {
					return p
				}
			}
		}
		if ps := byName[strings.ToLower(target)]; len(ps) == 1 {
			return ps[0]
		}
		return nil
	}
	// The headings of every page before its links change, for the anchors of links: GitHub's slugs of a Git wiki
	// become UnderDoc's (T-57), one that names no heading stays as written.
	anchors := map[*db.Node]headingAnchors{}
	for _, p := range r.pages {
		anchors[p.node] = anchorsOf(p.title, p.node.Blocks)
	}
	// headingAt is the anchor of a link to a heading of a page; to its title, no heading here, "" (T-22a).
	headingAt := func(to *readPage, a string) string {
		if len(a) > 1 {
			if own, ok := anchors[to.node].resolve(a[1:]); ok && own != "" {
				return "#" + own
			} else if ok {
				return ""
			}
		}
		return a
	}
	for _, p := range r.pages {
		for i, b := range p.node.Blocks {
			var f fences
			lines := strings.Split(b.Body, "\n")
			for k, line := range lines {
				if f.inside(line) {
					continue
				}
				line = fileLink.ReplaceAllStringFunc(line, func(m string) string {
					parts := fileLink.FindStringSubmatch(m)
					target, err := url.PathUnescape(parts[1])
					if err != nil || strings.Contains(target, "://") {
						return m
					}
					if to := find(p.file, target); to != nil {
						return "](/o/" + to.node.Key + headingAt(to, parts[2]) + ")"
					}
					return m
				})
				// A page of an export keeps its text: its links within it are UnderDoc's already.
				if !p.marked {
					line = selfLink.ReplaceAllStringFunc(line, func(m string) string {
						// A link to the title of the page itself stays as written: the page is where it is.
						if own := headingAt(&p, m[2:len(m)-1]); own != "" {
							return "](" + own + ")"
						}
						return m
					})
				}
				line = wikiLink.ReplaceAllStringFunc(line, func(m string) string {
					parts := wikiLink.FindStringSubmatch(m)
					if parts[1] == "" {
						return m
					}
					to := find(p.file, parts[1])
					if to == nil {
						return m
					}
					label := strings.TrimSpace(parts[3])
					if label == "" {
						label = to.node.Title
					}
					anchor := ""
					if parts[2] != "" {
						if own := anchors[to.node].headingOf(parts[2][1:]); own != "" {
							anchor = "#" + own
						}
					}
					return "[" + label + "](/o/" + to.node.Key + anchor + ")"
				})
				lines[k] = line
			}
			p.node.Blocks[i].Body = strings.Join(lines, "\n")
		}
	}
}

func (r *reader) meta(dir string) dirMeta {
	var m dirMeta
	data, err := fs.ReadFile(r.fsys, path.Join(dir, MetaFile))
	if err != nil {
		return m
	}
	if err := yaml.Unmarshal(data, &m); err != nil {
		r.warn(path.Join(dir, MetaFile), "not valid YAML, it was left out")
		return dirMeta{}
	}
	return m
}

func (r *reader) dir(dir, name string) (*db.Node, error) {
	m := r.meta(dir)
	n := &db.Node{Object: db.Object{ID: m.ID, Kind: db.KindFolder, Title: cleanTitle(m.Title), Description: strings.TrimSpace(m.Description), Private: m.Private, Tags: r.tags(path.Join(dir, MetaFile), m.Tags)},
		OwnerLogin: strings.TrimSpace(m.Owner)}
	switch {
	case m.Kind == db.KindCollection:
		n.Kind = db.KindCollection
	case m.Kind != "" && !db.IsCoreKind(m.Kind):
		// An object of a kind of a module keeps it: the import brings it back where the binary knows the kind, and
		// stops with its name where it does not, never as a folder (ADR-38).
		n.Kind = m.Kind
	}
	if n.Title == "" {
		n.Title = cleanTitle(name)
	}
	if n.Title == "" {
		n.Title = "Untitled"
	}
	if access, ok := cleanAccess(m.Access); ok {
		n.Access = access
	} else {
		r.warn(path.Join(dir, MetaFile), fmt.Sprintf("access %q is not manage, members, edit, comment, read or none, it was left out", m.Access))
	}
	n.Breaks = m.Inherit != nil && !*m.Inherit
	n.Entries = r.rights(path.Join(dir, MetaFile), m.Rights)
	// Only a collection at the top is archived; the import makes it archived (T-34).
	n.Archived = m.Archived && n.Kind == db.KindCollection
	// A reviewed place comes back reviewed, set after its contents (T-122).
	n.Reviewed = m.Reviewed
	// Who writes it comes back where the importer may set it (T-187).
	n.Writing = m.Writing
	if n.Kind == db.KindList {
		if err := r.list(dir, n); err != nil {
			return nil, err
		}
	}
	kids, err := r.children(dir, m.Order)
	n.Kids = kids
	return n, err
}

// list reads the ListFile of a list (T-107). A file that cannot be read stops the import: a list without its rows
// would look complete.
func (r *reader) list(dir string, n *db.Node) error {
	text, err := fs.ReadFile(r.fsys, path.Join(dir, ListFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		n.List = &db.ListData{}
		err = json.Unmarshal(text, n.List)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path.Join(dir, ListFile), err)
	}
	return nil
}

func (r *reader) children(dir string, order []entry) ([]*db.Node, error) {
	entries, err := fs.ReadDir(r.fsys, dir)
	if err != nil {
		return nil, err
	}
	dirs := map[string]fs.DirEntry{}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			dirs[strings.ToLower(e.Name())] = e
		}
	}
	byName := map[string]*db.Node{}
	var names []string
	for _, e := range entries {
		name := e.Name()
		full := path.Join(dir, name)
		switch {
		case strings.HasPrefix(name, "."):
			continue
		case e.Type().IsRegular() && r.isPage(name):
			n, err := r.page(full, name)
			if err != nil {
				return nil, err
			}
			stem := strings.ToLower(strings.TrimSuffix(name, path.Ext(name)))
			if d, ok := dirs[stem]; ok && r.meta(path.Join(dir, d.Name())).Kind == "" {
				delete(dirs, stem)
				sub := path.Join(dir, d.Name())
				if n.Kids, err = r.children(sub, r.meta(sub).Order); err != nil {
					return nil, err
				}
			}
			byName[name] = n
			names = append(names, name)
		case e.IsDir(), e.Type().IsRegular():
		default:
			r.warn(full, "left out, only regular files and directories are read")
		}
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasPrefix(name, "."):
		case e.IsDir():
			if _, ok := dirs[strings.ToLower(name)]; !ok {
				continue // holds the children of a page
			}
			n, err := r.dir(path.Join(dir, name), name)
			if err != nil {
				return nil, err
			}
			byName[name] = n
			names = append(names, name)
		case e.Type().IsRegular() && !r.isPage(name) && r.html:
			r.warn(path.Join(dir, name), "left out, only Markdown and HTML files are imported")
		case e.Type().IsRegular() && !r.isPage(name):
			r.warn(path.Join(dir, name), "left out, only Markdown files are imported for now")
		}
	}
	var out []*db.Node
	taken := map[string]bool{}
	for _, e := range order {
		switch {
		case e.Line != "":
			out = append(out, &db.Node{Object: db.Object{ID: e.Line, Kind: db.KindLine, Title: db.KindLine}})
		case e.Space != "":
			out = append(out, &db.Node{Object: db.Object{ID: e.Space, Kind: db.KindSpace, Title: db.KindSpace}})
		case byName[e.Name] != nil && !taken[e.Name]:
			out = append(out, byName[e.Name])
			taken[e.Name] = true
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a), strings.ToLower(b)), cmp.Compare(a, b))
	})
	for _, name := range names {
		if !taken[name] {
			out = append(out, byName[name])
		}
	}
	return out, nil
}

func (r *reader) page(file, name string) (*db.Node, error) {
	f, err := r.fsys.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, MaxPageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) > MaxPageBytes {
		r.warn(file, fmt.Sprintf("larger than %d MiB, only the start was read", MaxPageBytes>>20))
		content = content[:MaxPageBytes]
	}
	var p page
	if r.html && isHTML(name) {
		p = parseHTMLPage(content, name, false)
	} else {
		p = parsePage(content, name)
	}
	for _, w := range p.Warnings {
		r.warn(file, w)
	}
	n := &db.Node{Object: db.Object{ID: p.Meta.ID, Kind: db.KindPage, Title: p.Title, Description: strings.TrimSpace(p.Meta.Description), Tags: r.tags(file, p.Meta.Tags)}, Blocks: p.Blocks, NextBlock: p.Next,
		OwnerLogin: strings.TrimSpace(p.Meta.Owner)}
	r.pages = append(r.pages, readPage{file: file, node: n, title: p.TitleHeading, marked: p.Marked})
	if p.Meta.Fields != nil {
		n.Fields = *p.Meta.Fields
	}
	if access, ok := cleanAccess(p.Meta.Access); ok {
		n.Access = access
	} else {
		r.warn(file, fmt.Sprintf("access %q is not manage, edit, comment, read or none, it was left out", p.Meta.Access))
	}
	n.Breaks = p.Meta.Inherit != nil && !*p.Meta.Inherit
	n.Entries = r.rights(file, p.Meta.Rights)
	n.Template = p.Meta.Template
	// Who writes it comes back where the importer may set it (T-187).
	n.Writing = p.Meta.Writing
	switch p.Meta.Kind {
	case "", db.KindPage:
	case db.KindNotes:
		n.Kind, n.Template = db.KindNotes, false
	default:
		if kind, ok := pagekind.Parse(p.Meta.Kind); ok {
			n.PageKind = kind
		} else {
			r.warn(file, fmt.Sprintf("kind %q is not a kind of page or quick notes, it was read as a page without one", p.Meta.Kind))
		}
	}
	if db.ValidView(p.Meta.Width, p.Meta.Contents) {
		n.Width, n.Contents = p.Meta.Width, p.Meta.Contents
	} else {
		r.warn(file, fmt.Sprintf("width %q or contents %q unknown, the defaults are kept", p.Meta.Width, p.Meta.Contents))
	}
	return n, nil
}

// isPage tells whether a file is read as a page.
func (r *reader) isPage(name string) bool { return isMarkdown(name) || (r.html && isHTML(name)) }

func isMarkdown(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// PageFront is the front matter of a page as an agent sends it back with a write (ADR-34): what it names, and whether
// there was any.
type PageFront struct {
	Found       bool
	Title       string
	Kind        string
	Description string
	Tags        []string
}

// newMarkerLine starts a new block in what an agent writes: a marker without an ID (ADR-34).
var newMarkerLine = regexp.MustCompile(`^ {0,3}<!-- block(?: align=(center|right))? -->[ \t]*$`)

// ParseBlocks reads the Markdown of a page or a section as an agent writes it back (ADR-34): front matter where there is
// any, then the blocks after their markers, a marker without an ID (<!-- block -->) starting a new one, or, without any
// marker, split before each heading of level 1 to 3 outside fenced code, as an import reads a file. Text after a marker
// belongs to its block up to the next marker. A block keeps the ID of its marker where it is valid and not used before in
// the text; every other block has none, so the database gives it a new one. Nothing is numbered here: an ID that only a
// writer made up never stands for a block that is there.
func ParseBlocks(content []byte) (PageFront, []db.Block) {
	content = normalize(content)
	var front PageFront
	var meta pageMeta
	yamlPart, body, found := markdown.SplitFrontMatter(content)
	if found && yaml.Unmarshal(yamlPart, &meta) == nil {
		front = PageFront{Found: true, Title: meta.Title, Kind: meta.Kind, Description: meta.Description, Tags: meta.Tags}
	} else {
		body = content
	}
	chunks := []chunk{{}}
	marked := false
	lines := strings.Split(string(body), "\n")
	f := &fences{}
	for _, line := range lines {
		if f.inside(line) {
			chunks[len(chunks)-1].lines = append(chunks[len(chunks)-1].lines, line)
			continue
		}
		if m := markerLine.FindStringSubmatch(line); m != nil {
			chunks = append(chunks, chunk{id: m[1], align: m[2]})
			marked = true
			continue
		}
		if m := newMarkerLine.FindStringSubmatch(line); m != nil {
			chunks = append(chunks, chunk{align: m[1]})
			marked = true
			continue
		}
		chunks[len(chunks)-1].lines = append(chunks[len(chunks)-1].lines, line)
	}
	if !marked {
		chunks = splitHeadings(lines)
	} else if len(chunks[0].lines) > 0 {
		// Text before the first marker is new, split at its headings.
		chunks = append(splitHeadings(chunks[0].lines), chunks[1:]...)
	}
	var blocks []db.Block
	used := map[string]bool{}
	for _, c := range chunks {
		text := trimBody(strings.Join(c.lines, "\n"))
		if strings.TrimSpace(text) == "" {
			continue
		}
		for j, piece := range fit(text, db.MaxBlock) {
			b := db.Block{Body: piece, Align: c.align}
			if j == 0 && validBlock.MatchString(c.id) && !used[c.id] {
				b.ID = c.id
				used[c.id] = true
			}
			blocks = append(blocks, b)
		}
	}
	return front, blocks
}
