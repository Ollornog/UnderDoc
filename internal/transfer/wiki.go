// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// A Git Markdown wiki (T-28, docs/export.md#a-git-markdown-wiki): one Git repository of Markdown per space, pages with
// flat front matter, a title as the first heading, links between files and, between spaces, links with the name of the
// space in front. The import keeps how each page was written in a record of its source (db.Node.Source), and the export
// writes the wiki back from the database with it: what nobody changed comes back byte for byte.
//
// The German words below are the format of such a wiki, read and written as it is; UnderDoc itself names nothing so.

// WikiManifest is the file at the root of a wiki of several spaces: which directory holds which space, by which name
// the others link to it, and whether it is archived.
const WikiManifest = "underdoc-wiki.yaml"

const (
	// wikiOverview is the page of a folder; a link to the folder means it.
	wikiOverview = "übersicht.md"
	// wikiMoves lists moved files and folders at the root of a space, a line `old<TAB>new` each.
	wikiMoves = ".umzuege"
	// wikiAuto ends the heading of a section the wiki computes when a page is shown; such a section is never kept.
	wikiAuto = " (automatisch)"
	// keyMark stands for the ID of the target of a link in the record of the link.
	keyMark = "\x00"
	// maxKeptFile and maxKept bound the files of a space that are not pages, kept as they are in its record.
	maxKeptFile = 4 << 20
	maxKept     = 11 << 20
)

type wikiManifest struct {
	Format int             `yaml:"format"`
	Spaces []wikiSpaceMeta `yaml:"spaces"`
	// Refs are the keys of the front matter that name other pages (T-195, wiki_refs.go).
	Refs []WikiRefField `yaml:"refs,omitempty"`
	// Participants are the person pages that list the cases of their people (T-200, wiki_participants.go).
	Participants []WikiParticipants `yaml:"participants,omitempty"`
}

// wikiSpaceMeta is a space of the manifest: its directory below SpacesDir, the name the others link it by, and what the
// wiki shows of it. Archived is the day it was archived; tab and created are kept as they came, UnderDoc shows neither
// yet. A private space belongs to its owner alone, as the rights name them.
type wikiSpaceMeta struct {
	Dir         string `yaml:"dir"`
	Ref         string `yaml:"ref,omitempty"`
	Title       string `yaml:"title"`
	Description string `yaml:"description,omitempty"`
	Tab         string `yaml:"tab,omitempty"`
	Created     string `yaml:"created,omitempty"`
	Archived    string `yaml:"archived,omitempty"`
	Private     bool   `yaml:"private,omitempty"`
}

const (
	// SpacesDir holds the spaces of a wiki with a manifest, each in a directory of its own.
	SpacesDir = "spaces"
	// spaceRepo is the working tree of the repository of a space, spaceStore its file store.
	spaceRepo  = "repo"
	spaceStore = "store"
	// WikiRights is the file of the rights of a wiki beside its manifest: read on import, written by the export where
	// it is given the rights (T-58).
	WikiRights = "underdoc-rights.yaml"
)

// wikiSource is the record of where an object came from.
type wikiSource struct {
	// Area is set on a space: by which name others link to it, where it lay, and the files that are not pages.
	Area *areaSource `json:"area,omitempty"`
	// Name is the name of the file or directory, Path where it lay in its space, Title the title it got from there.
	Name  string      `json:"name,omitempty"`
	Path  string      `json:"path,omitempty"`
	Title string      `json:"title,omitempty"`
	Page  *pageSource `json:"page,omitempty"`
}

type areaSource struct {
	Ref      string `json:"ref,omitempty"`
	Dir      string `json:"dir,omitempty"`
	Single   bool   `json:"single,omitempty"`
	Tab      string `json:"tab,omitempty"`
	Created  string `json:"created,omitempty"`
	Archived string `json:"archived,omitempty"`
	// Refs are the reference fields of the manifest (T-195), kept with each space so the export writes them back.
	Refs []WikiRefField `json:"refs,omitempty"`
	// Participants are the person pages of the manifest (T-200), kept so as well.
	Participants []WikiParticipants `json:"participants,omitempty"`
	// Files are the files of the space that are not pages, by their path, as they were.
	Files map[string][]byte `json:"files,omitempty"`
	// Rights keeps what the file of rights of the wiki named that UnderDoc holds nowhere else, for the export of the
	// rights (T-58); nil where the wiki came without one.
	Rights *keptRights `json:"rights,omitempty"`
}

// keptRights are the code of each person of the file of rights by its lasting ID, with its invitation, and the id of
// each group by the name it got in UnderDoc.
type keptRights struct {
	People map[string]keptPerson `json:"people,omitempty"`
	Groups map[string]string     `json:"groups,omitempty"`
	// Authors are the mail addresses of the map of authors by the lasting ID of the person each names (T-109).
	Authors map[string]string `json:"authors,omitempty"`
}

type keptPerson struct {
	Code    string `json:"code"`
	Invited string `json:"invited,omitempty"`
}

// pageSource is how a page was written: everything the blocks of UnderDoc do not hold.
type pageSource struct {
	BOM    bool `json:"bom,omitempty"`
	CRLF   bool `json:"crlf,omitempty"`
	Latin1 bool `json:"latin1,omitempty"`
	// Front is the front matter as written, its fences included, with LF line ends.
	Front string `json:"front,omitempty"`
	// WikiID is the `id:` of the front matter: the name embeddings of the wiki use for the page.
	WikiID string `json:"id,omitempty"`
	// Type, Art, Description and FrontTitle are what the front matter said, so the export can tell a change.
	Type        string `json:"type,omitempty"`
	Art         string `json:"art,omitempty"`
	Description string `json:"description,omitempty"`
	FrontTitle  bool   `json:"front_title,omitempty"`
	// Pre is how many line ends come before the first line of the body.
	Pre int `json:"pre,omitempty"`
	// TitleLine is the heading that gave the title, TagsLine the line `Tags: #a #b`; each with the line ends after it.
	TitleLine string   `json:"title_line,omitempty"`
	TitleGap  int      `json:"title_gap,omitempty"`
	TagsLine  string   `json:"tags_line,omitempty"`
	TagsGap   int      `json:"tags_gap,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	// Blocks holds per block the line ends after it and the links the import turned into links to objects.
	Blocks map[string]blockSource `json:"blocks,omitempty"`
	// Data are the blocks of the tables the import made from the front matter (wiki_data.go).
	Data []dataSource `json:"data,omitempty"`
	// Lists are the blocks of the tables the import made for the list of a reference field (T-195, wiki_refs.go): the
	// wiki computes that list when it shows the page, so the export leaves them out while they are as they came.
	Lists []dataSource `json:"lists,omitempty"`
	// Fields are the fields the import read from the front matter, Overview that the kind came from the name of the
	// file (wiki_fields.go).
	Fields   *db.Fields `json:"fields,omitempty"`
	Overview bool       `json:"overview,omitempty"`
}

type blockSource struct {
	Gap int `json:"gap"`
	// Next is the block that followed at the import, empty for none: the gap holds only while it still follows.
	Next  string       `json:"next,omitempty"`
	Links []linkSource `json:"links,omitempty"`
}

// linkSource is a link the import turned into a link to an object: In as the wiki wrote it, Out as UnderDoc holds it
// with keyMark for the ID of its target, and the target by its space and its path there.
type linkSource struct {
	In   string `json:"in"`
	Out  string `json:"out"`
	Ref  string `json:"ref,omitempty"`
	Path string `json:"path"`
}

// wikiTarget is a page or folder as links name it: its ID (or the key of the import), its space and path, its `id:`;
// Moved tells that it lies elsewhere than it came from, so its relative links as written no longer hold.
type wikiTarget struct {
	ID, Ref, Path, WikiID string
	Moved                 bool
	// File tells a file of the store of the space, whose path is ablage/<path>; the wiki links it as datei:<name>.
	File bool
	// page is the page and title the heading of level 1 the export writes for it, for the anchors of links to its
	// headings (T-57); headings is worked out from them when a link needs it.
	page     *db.Node
	title    string
	headings *headingAnchors
}

// githubAnchor is the anchor (with its #) the wiki links a heading of the target by: the slug GitHub gives the heading
// whose anchor in UnderDoc this is. Any other anchor stays as it is.
func (t *wikiTarget) githubAnchor(anchor string) string {
	if t == nil || t.page == nil || !strings.HasPrefix(anchor, "#h-") {
		return anchor
	}
	if t.headings == nil {
		h := anchorsOf(t.title, t.page.Blocks)
		t.headings = &h
	}
	if slug, ok := t.headings.back[anchor[1:]]; ok {
		return "#" + slug
	}
	return anchor
}

// titleHeading is the text of the heading of level 1 that the export writes as the title of a page, "" for none: the
// line it came with while the title is the same, a new one for a new title, none where the front matter holds it.
func titleHeading(n *db.Node, src *pageSource, importedTitle string) string {
	if src == nil {
		src = &pageSource{}
	}
	switch {
	case src.FrontTitle:
	case n.Title == importedTitle && src.TitleLine != "":
		if m := titleLine.FindStringSubmatch(src.TitleLine); m != nil {
			return m[1]
		}
	case n.Title != importedTitle:
		return n.Title
	}
	return ""
}

// wikiIndex finds the targets of links: by ID, and by the space and path they had at the import.
type wikiIndex struct {
	byID     map[string]*wikiTarget
	byImport map[string]*wikiTarget
}

func newWikiIndex() *wikiIndex {
	return &wikiIndex{byID: map[string]*wikiTarget{}, byImport: map[string]*wikiTarget{}}
}

func placeKey(ref, p string) string { return ref + "\x00" + p }

// frontValues reads flat front matter as the wiki does, line by line (frontLine): a value wholly in double or single
// quotes loses them (unquoteFront), any other is taken as written, so `daten_spalten: "fixed", name` is a value, though
// not YAML. Where a key comes twice the last one holds. A line that is no such pair is no value, and stays in the text
// all the same.
func frontValues(front string) map[string]string {
	values := map[string]string{}
	lines := strings.Split(strings.TrimSuffix(front, "\n"), "\n")
	for _, line := range lines[1 : len(lines)-1] {
		if key, raw, ok := frontLine(line); ok {
			values[key] = unquoteFront(raw)
		}
	}
	return values
}

// wikiFrontLine is a line of front matter as the wiki reads it, trimmed first: a key of ASCII letters, digits, `_` and
// `-` that begins with a letter or `_`, a colon, and the value, with or without a blank after the colon.
var wikiFrontLine = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):\s*(.*)$`)

// wikiOtherKeys are the keys beyond ASCII the import reads all the same: who checked a page. A team wiki writes no such
// key; `geprüft` comes from the export of UnderDoc itself (ADR-33), so the round trip from UnderDoc to UnderDoc keeps the
// checks.
var wikiOtherKeys = []string{"geprüft"}

// frontLine reads a line of front matter: its key and its value as written, without the blanks around it.
func frontLine(line string) (key, raw string, ok bool) {
	line = strings.TrimSpace(line)
	m := wikiFrontLine.FindStringSubmatch(line)
	if m == nil {
		for _, k := range wikiOtherKeys {
			if rest, found := strings.CutPrefix(line, k+":"); found {
				return k, strings.TrimSpace(rest), true
			}
		}
		return "", "", false
	}
	return m[1], strings.TrimSpace(m[2]), true
}

// unquoteFront takes the quotes off a value wholly in them, as the wiki does: in double quotes only `\"` stands for a
// quote, every other backslash is a backslash; in single quotes two single quotes stand for one. Blanks inside the
// quotes stay.
func unquoteFront(v string) string {
	switch {
	case len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"':
		return strings.ReplaceAll(v[1:len(v)-1], `\"`, `"`)
	case len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'':
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	}
	return v
}

// quoteFront puts a value in double quotes so that unquoteFront reads it back: each quote as `\"`. A line end it cannot
// carry; a value of front matter has none.
func quoteFront(v string) string { return `"` + strings.ReplaceAll(v, `"`, `\"`) + `"` }

// setFront writes a key of flat front matter: in place of its line where it has one, else before the closing fence; an
// empty value takes the line out. A value that YAML would not read back as it is goes in double quotes, as does one
// whose line had them.
func setFront(front, key, value string) string {
	return setFrontWith(front, key, value, frontScalar)
}

// setFrontRaw is setFront for a key the wiki reads line by line: the value goes as it is wherever frontValues reads it
// back the same, and in quotes only where not.
func setFrontRaw(front, key, value string) string {
	return setFrontWith(front, key, value, func(value string, quoted bool) string {
		if !strings.ContainsAny(value, "\n\r") && strings.TrimSpace(value) == value && unquoteFront(value) == value {
			return value
		}
		return frontScalar(value, quoted)
	})
}

func setFrontWith(front, key, value string, scalar func(value string, quoted bool) string) string {
	if front == "" {
		if value == "" {
			return ""
		}
		front = "---\n---\n"
	}
	lines := strings.Split(strings.TrimSuffix(front, "\n"), "\n")
	// The line the wiki reads the key from is its last one (frontValues).
	at, quoted := -1, false
	for i := 1; i < len(lines)-1; i++ {
		if k, raw, ok := frontLine(lines[i]); ok && k == key {
			at, quoted = i, strings.HasPrefix(raw, `"`)
		}
	}
	switch {
	case value == "" && at >= 0:
		// Every line of the key goes, or an earlier one would hold.
		lines = slices.DeleteFunc(lines[:len(lines)-1], func(l string) bool {
			k, _, ok := frontLine(l)
			return ok && k == key
		})
		lines = append(lines, "---")
	case value == "":
	case at >= 0:
		lines[at] = key + ": " + scalar(value, quoted)
	default:
		last := len(lines) - 1
		lines = append(lines[:last], key+": "+scalar(value, quoted), lines[last])
	}
	if len(lines) == 2 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// frontScalar writes a value of front matter: plain where YAML reads it back as that string, else in double quotes as
// the wiki reads them (quoteFront); a line end only in the quotes of Go, which nothing reads back as it was.
func frontScalar(value string, quoted bool) string {
	if !quoted {
		var back any
		if err := yaml.Unmarshal([]byte("v: "+value), &back); err == nil {
			if m, ok := back.(map[string]any); ok && m["v"] == value && !strings.ContainsAny(value, "\n\"'") {
				return value
			}
		}
	}
	if strings.ContainsAny(value, "\n\r") {
		return strconv.Quote(value)
	}
	return quoteFront(value)
}

// renderer writes pages of a wiki back.
type renderer struct {
	index *wikiIndex
	// warnings collects what does not come back as it was, such as links to objects the export does not hold.
	warnings []string
}

var (
	objectTarget = regexp.MustCompile(`\]\(/o/([^\s)#/"?<>]+)(#[^)\s]*)?\)`)
	fileContent  = regexp.MustCompile(`\]\(/api/files/([^\s)#/"?<>]+)/content(#[^)\s]*)?\)`)
	embedTarget  = regexp.MustCompile(`(:embed\{ref=")([^"#]+)((?:#[^"]*)?)"`)
	partAnchor   = regexp.MustCompile(`^#b[0-9]+\.(t[0-9]+)$`)
	// ownHeading is a link to a heading of the page itself by the anchor of UnderDoc.
	ownHeading = regexp.MustCompile(`\]\(#h-[^()\s<>]*\)`)
)

// page writes a page as the wiki holds it: the front matter as it came with what changed set in it, the title and tags
// lines, the blocks with the line ends between them, links and embeddings as the wiki writes them.
func (r *renderer) page(n *db.Node, src *pageSource, self *wikiTarget, importedTitle string) []byte {
	if src == nil {
		src = &pageSource{}
	}
	var b strings.Builder
	front, blocks := r.dataOut(src.Front, listsOut(n.Blocks, src.Lists), src.Data, self)
	front = r.fieldsOut(front, n.Fields, src.Fields, self)
	if n.Description != src.Description {
		front = setFront(front, "description", n.Description)
	}
	if n.PageKind != importedKind(src) {
		typ, art := pagekind.ToTeamWiki(n.PageKind, src.Type, src.Art)
		front = setFront(setFront(front, "type", typ), "art", art)
	}
	if src.FrontTitle && n.Title != importedTitle {
		front = setFront(front, "title", n.Title)
	}
	b.WriteString(front)
	b.WriteString(strings.Repeat("\n", src.Pre))
	// A line that was there keeps the line ends after it, even none at the end of a file; a new one gets a blank line.
	gap := func(line string, n int) string {
		if line == "" {
			n = 2
		}
		return strings.Repeat("\n", n)
	}
	switch {
	case src.FrontTitle:
	case n.Title == importedTitle && src.TitleLine != "":
		b.WriteString(src.TitleLine + gap(src.TitleLine, src.TitleGap))
	case n.Title != importedTitle:
		b.WriteString("# " + n.Title + gap(src.TitleLine, src.TitleGap))
	}
	switch {
	case equalTags(n.Tags, src.Tags) && src.TagsLine != "":
		b.WriteString(src.TagsLine + gap(src.TagsLine, src.TagsGap))
	case len(n.Tags) > 0 && !equalTags(n.Tags, src.Tags):
		b.WriteString("Tags: #" + strings.Join(n.Tags, " #") + gap(src.TagsLine, src.TagsGap))
	}
	for i, block := range blocks {
		bs, known := src.Blocks[block.ID]
		b.WriteString(r.unlink(block.Body, bs.Links, self))
		next := ""
		if i+1 < len(blocks) {
			next = blocks[i+1].ID
		}
		switch {
		case known && bs.Next == next:
			b.WriteString(strings.Repeat("\n", bs.Gap))
		case next == "":
			b.WriteString("\n")
		default:
			b.WriteString("\n\n")
		}
	}
	return encodeWiki(b.String(), src)
}

func equalTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// encodeWiki gives a page its line ends, encoding and byte order mark back.
func encodeWiki(text string, src *pageSource) []byte {
	if src.CRLF {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	out := []byte(text)
	if src.Latin1 {
		if latin, ok := toLatin1(text); ok {
			out = latin
		}
	}
	if src.BOM {
		out = append([]byte("\xef\xbb\xbf"), out...)
	}
	return out
}

func toLatin1(s string) ([]byte, bool) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			return nil, false
		}
		out = append(out, byte(r))
	}
	return out, true
}

func fromLatin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// unlink turns the links and embeddings of a block back into the form of the wiki: a link the import made is written as
// it was where both its page and its target still lie at the same place; any other link to an object of the export
// becomes a relative link, or one with the name of the space in front; an embedding names the page by its `id:`.
func (r *renderer) unlink(body string, links []linkSource, self *wikiTarget) string {
	var out strings.Builder
	rest := body
	for _, l := range links {
		t := r.index.byImport[placeKey(l.Ref, l.Path)]
		if self.Moved || t == nil || t.Ref != l.Ref || t.Path != l.Path {
			continue
		}
		want := strings.ReplaceAll(l.Out, keyMark, t.ID)
		at := strings.Index(rest, want)
		if at < 0 {
			continue
		}
		out.WriteString(r.relinkLines(rest[:at], self))
		out.WriteString(l.In)
		rest = rest[at+len(want):]
	}
	out.WriteString(r.relinkLines(rest, self))
	return out.String()
}

// relinkLines writes the links to objects in a stretch of a block in the form of the wiki, outside fenced code. The
// stretch may start inside code; the fences are followed over the whole block by the caller cutting only at links, which
// lie outside code, so a stretch starts outside code.
func (r *renderer) relinkLines(text string, self *wikiTarget) string {
	lines := strings.Split(text, "\n")
	f := &fences{}
	for i, line := range lines {
		if f.inside(line) {
			continue
		}
		for _, re := range []*regexp.Regexp{objectTarget, fileContent} {
			line = re.ReplaceAllStringFunc(line, func(m string) string {
				parts := re.FindStringSubmatch(m)
				t := r.index.byID[parts[1]]
				switch {
				case t == nil:
					r.warnings = append(r.warnings, self.Path+": a link to "+parts[1]+" stays as it is, its target is not in the export")
					return m
				case t.File && t.Ref != self.Ref:
					// The wiki links only the files of the same space.
					return m
				case t.File:
					return "](datei:" + path.Base(t.Path) + parts[2] + ")"
				}
				return "](" + wikiLinkTo(self, t) + t.githubAnchor(parts[2]) + ")"
			})
		}
		line = ownHeading.ReplaceAllStringFunc(line, func(m string) string {
			return "](" + self.githubAnchor(m[2:len(m)-1]) + ")"
		})
		line = embedTarget.ReplaceAllStringFunc(line, func(m string) string {
			parts := embedTarget.FindStringSubmatch(m)
			t := r.index.byID[parts[2]]
			if t == nil || t.WikiID == "" {
				return m
			}
			anchor := parts[3]
			if p := partAnchor.FindStringSubmatch(anchor); p != nil {
				anchor = "#" + p[1]
			}
			return parts[1] + t.WikiID + anchor + `"`
		})
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

// wikiLinkTo is the address of a target as the wiki writes it from a page: relative within a space, with the name of the
// space in front across spaces, in angle brackets where it holds a space or a parenthesis.
func wikiLinkTo(from, to *wikiTarget) string {
	var target string
	if from.Ref == to.Ref {
		target = relativePath(from.Path, to.Path)
	} else {
		target = to.Ref + ":" + to.Path
	}
	if strings.ContainsAny(target, " ()") {
		return "<" + target + ">"
	}
	return target
}

// relativePath is the path of a file relative to the directory of another, both relative to the same root.
func relativePath(from, to string) string {
	fromDir := strings.Split(from, "/")
	fromDir = fromDir[:len(fromDir)-1]
	toParts := strings.Split(to, "/")
	common := 0
	for common < len(fromDir) && common < len(toParts)-1 && fromDir[common] == toParts[common] {
		common++
	}
	var parts []string
	for range fromDir[common:] {
		parts = append(parts, "..")
	}
	return strings.Join(append(parts, toParts[common:]...), "/")
}

// wikiName makes a name of a file or directory for something new in a wiki: lower case, letters and digits, the rest a
// hyphen, as the wiki names its files.
func wikiName(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			dash = true
		}
	}
	name := b.String()
	if r := []rune(name); len(r) > maxStem {
		name = strings.TrimRight(string(r[:maxStem]), "-")
	}
	if name == "" {
		name = "page"
	}
	return name
}

// decodeWiki reads a file of a wiki: its byte order mark, an encoding that is not UTF-8 (read as Latin-1, as the wiki
// does), and its line ends, which come back on export where they were all CRLF.
func decodeWiki(content []byte, src *pageSource) (string, []string) {
	var warnings []string
	if bytes.HasPrefix(content, []byte("\xef\xbb\xbf")) {
		src.BOM = true
		content = content[3:]
	}
	text := string(content)
	if !utf8.Valid(content) {
		src.Latin1 = true
		text = fromLatin1(content)
	}
	if crlf, lf := strings.Count(text, "\r\n"), strings.Count(text, "\n"); crlf > 0 {
		if crlf == lf {
			src.CRLF = true
		} else {
			warnings = append(warnings, "mixed line ends, the export writes LF where it had CRLF")
		}
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	return text, warnings
}
