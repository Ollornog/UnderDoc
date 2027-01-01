// SPDX-License-Identifier: MIT

// Package transfer turns trees of the database into normal files and back (ADR-13, ADR-19): collections and folders become
// directories, pages become Markdown files with front matter, and a short HTML comment before each block keeps its ID
// without showing in any Markdown viewer. The layout is described in docs/export.md.
package transfer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/Ollornog/UnderDoc/internal/markdown"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// MetaFile describes a directory: the collection or folder it is, and the order of what lies in it, lines and spaces
// included. It starts with a dot, so the folder source and most file browsers leave it out.
const MetaFile = ".underdoc.yaml"

// PrivateDir is the directory at the root of a full export that holds the private notes, one directory per login.
const PrivateDir = "private"

// SourcesFile lies at the root of each collection of a full export and holds where its objects came from (T-56): the
// records of import_sources by the ID of their object, as the database keeps them, so a wiki comes back as it was
// after a backup. It starts with a dot, so the folder source and most file browsers leave it out.
const SourcesFile = ".underdoc-sources.json"

// Format is the version of the layout, written at the root of an export.
const Format = 1

// Put writes one file at a slash-separated path. Directories come with their files.
type Put func(name string, data []byte) error

// Tree is what an export writes: shared collections, and private ones with the login of their account. Sources says
// that the records of where objects came from go along (SourcesFile): for a full export on the server, never for the
// zip of the web, as they hold what the viewer may not see (the people of a wiki, its kept files).
type Tree struct {
	Shared  []*db.Node
	Private []db.Owned
	Sources bool
	// Backup, only from the command line, adds the owners of the objects and the groups (T-75).
	Backup *Backup
}

type dirMeta struct {
	Format      int    `yaml:"format,omitempty"`
	ID          string `yaml:"id,omitempty"`
	Kind        string `yaml:"kind,omitempty"`
	Title       string `yaml:"title,omitempty"`
	Description string `yaml:"description,omitempty"`
	Access      string `yaml:"access,omitempty"`
	// Inherit is false where the object breaks the inheritance of roles (ADR-29), and absent otherwise.
	Inherit *bool `yaml:"inherit,omitempty"`
	Private bool  `yaml:"private,omitempty"`
	// Owner is the login of its owner, in the backup of the command line only (T-75): at the top, and below where it is
	// not the owner of what holds it.
	Owner string `yaml:"owner,omitempty"`
	// Archived marks an archived space (T-34): an import makes it archived again.
	Archived bool `yaml:"archived,omitempty"`
	// Reviewed marks a reviewed place (T-35): an import makes it reviewed again, once its contents are in (T-122).
	Reviewed bool `yaml:"reviewed,omitempty"`
	// Writing is who writes it, where a mode is set on it (T-187): people, together or agents; the top of an export
	// carries the one it holds from above.
	Writing string        `yaml:"writing,omitempty"`
	Tags    markdown.Tags `yaml:"tags,omitempty,flow"`
	// Rights are the entries beyond the role of the tenant (T-15).
	Rights []rightsEntry `yaml:"rights,omitempty"`
	Order  []entry       `yaml:"order,omitempty"`
}

// rightsEntry is an entry of rights in an export (T-15): one holder, a person by login, a group by name, everyone (the
// tenant, where its entries are no preset) or Agents, with the actions it allows and denies. A group holds for the groups
// inside it unless subgroups is false.
type rightsEntry struct {
	Person    string `yaml:"person,omitempty"`
	Group     string `yaml:"group,omitempty"`
	Everyone  bool   `yaml:"everyone,omitempty"`
	Agents    bool   `yaml:"agents,omitempty"`
	Subgroups *bool  `yaml:"subgroups,omitempty"`
	// Synced names a group taken over from the sign-in, never a local group of the same name (T-75).
	Synced bool     `yaml:"synced,omitempty"`
	Allow  []string `yaml:"allow,omitempty,flow"`
	Deny   []string `yaml:"deny,omitempty,flow"`
}

// rightsOut is how an export writes the entries of rights of an object.
func rightsOut(entries []db.RightsEntry) []rightsEntry {
	var out []rightsEntry
	for _, e := range entries {
		r := rightsEntry{Allow: e.Allow, Deny: e.Deny}
		switch e.Kind {
		case db.ToPerson:
			r.Person = e.Name
		case db.ToGroup:
			r.Group, r.Synced = e.Name, e.Synced
			if !e.Subgroups {
				no := false
				r.Subgroups = &no
			}
		case db.ToTenant:
			r.Everyone = true
		case db.ToAgents:
			r.Agents = true
		default:
			continue
		}
		out = append(out, r)
	}
	return out
}

// entry is one place in the order of a directory: a file or directory by its name, or a line or a space by its ID.
type entry struct {
	Name  string `yaml:"name,omitempty"`
	Line  string `yaml:"line,omitempty"`
	Space string `yaml:"space,omitempty"`
}

type pageMeta struct {
	ID string `yaml:"id,omitempty"`
	// Kind is notes for a board of quick notes, and the kind of a page where it has one (T-20, docs/page-kinds.md).
	Kind        string `yaml:"kind,omitempty"`
	Title       string `yaml:"title,omitempty"`
	Description string `yaml:"description,omitempty"`
	Access      string `yaml:"access,omitempty"`
	// Inherit is false where the page breaks the inheritance of roles (ADR-29), and absent otherwise.
	Inherit *bool         `yaml:"inherit,omitempty"`
	Tags    markdown.Tags `yaml:"tags,omitempty,flow"`
	// Width and Contents say how the page is shown (ADR-16), where they are set.
	Width    string `yaml:"width,omitempty"`
	Contents string `yaml:"contents,omitempty"`
	// Template tells that the page is offered as a template for new pages (M-8).
	Template bool `yaml:"template,omitempty"`
	// Writing is who writes the page, where a mode is set on it (T-187).
	Writing string `yaml:"writing,omitempty"`
	// Owner is the login of its owner where it is not the owner of what holds it, in the backup of the command line only
	// (T-75).
	Owner string `yaml:"owner,omitempty"`
	// Rights are the entries beyond the role of the tenant (T-15).
	Rights []rightsEntry `yaml:"rights,omitempty"`
	// Fields are the fields of the page (T-65, T-66), where it has some.
	Fields *db.Fields `yaml:"fields,omitempty"`
	// NextBlock is written only when it is higher than the block after the highest, so that an ID deleted at the end is
	// not given out again after an import.
	NextBlock int `yaml:"next_block,omitempty"`
}

// marker is the line before each block. An HTML comment on a line of its own is dropped by every Markdown viewer and by
// UnderDoc itself. A block aligned center or right says so in its marker (ADR-16), so an import aligns it again.
func marker(b db.Block) string {
	if b.Align != "" {
		return "<!-- block " + b.ID + " align=" + b.Align + " -->"
	}
	return "<!-- block " + b.ID + " -->"
}

type writer struct {
	put      Put
	warnings []string
	// backup and owners are the owners of a backup (T-75): the logins, and the owner of each object written.
	backup *Backup
	owners map[string]string
}

// ownerOf is the login a backup names as the owner of an object: at the top always, below only where it is not the
// owner of what holds it; nothing outside a backup.
func (w *writer) ownerOf(n *db.Node) string {
	if w.backup == nil {
		return ""
	}
	w.owners[n.ID] = n.Owner
	if parent, ok := w.owners[n.Parent]; ok && n.Parent != "" && parent == n.Owner {
		return ""
	}
	return w.backup.Logins[n.Owner]
}

// Write writes a tree through put and returns warnings about what will not come back exactly as it is. The root gets a
// MetaFile with the format and the order of the shared collections; private notes go to private/<login>/.
func Write(t Tree, put Put) ([]string, error) {
	w := &writer{put: put, backup: t.Backup, owners: map[string]string{}}
	names := newNamer(PrivateDir, FilesDir)
	root := dirMeta{Format: Format}
	for _, n := range t.Shared {
		e, err := w.node("", names, n)
		if err != nil {
			return nil, err
		}
		root.Order = append(root.Order, e)
		if t.Sources {
			if err := w.sources(e.Name, n); err != nil {
				return nil, err
			}
		}
		if t.Backup != nil {
			if err := w.writeHistory(e.Name, n); err != nil {
				return nil, err
			}
			if err := w.writeBookmarks(e.Name, n); err != nil {
				return nil, err
			}
			if err := w.writeSavedSearches(e.Name, n); err != nil {
				return nil, err
			}
		}
	}
	if err := w.meta("", root); err != nil {
		return nil, err
	}
	if t.Backup != nil {
		if err := w.writeGroups(t.Backup); err != nil {
			return nil, err
		}
		if err := w.writeAccounts(); err != nil {
			return nil, err
		}
		if err := w.writeReaders(); err != nil {
			return nil, err
		}
		if err := w.writeFeeds(); err != nil {
			return nil, err
		}
	}
	if len(t.Private) == 0 {
		return w.warnings, nil
	}
	byLogin := map[string][]*db.Node{}
	var logins []string
	for _, o := range t.Private {
		if _, seen := byLogin[o.Login]; !seen {
			logins = append(logins, o.Login)
		}
		byLogin[o.Login] = append(byLogin[o.Login], o.Node)
	}
	slices.Sort(logins)
	accounts := newNamer()
	for _, login := range logins {
		dir := path.Join(PrivateDir, accounts.take(login))
		order, err := w.children(dir, byLogin[login])
		if err != nil {
			return nil, err
		}
		for i, n := range byLogin[login] {
			if t.Sources {
				if err := w.sources(path.Join(dir, order[i].Name), n); err != nil {
					return nil, err
				}
			}
			if t.Backup != nil {
				if err := w.writeHistory(path.Join(dir, order[i].Name), n); err != nil {
					return nil, err
				}
				if err := w.writeBookmarks(path.Join(dir, order[i].Name), n); err != nil {
					return nil, err
				}
				if err := w.writeSavedSearches(path.Join(dir, order[i].Name), n); err != nil {
					return nil, err
				}
			}
		}
		if err := w.meta(dir, dirMeta{Order: order}); err != nil {
			return nil, err
		}
	}
	return w.warnings, nil
}

// sources writes the SourcesFile of a collection: the record of every object in it that has one, by its ID; nothing where
// none has.
func (w *writer) sources(dir string, top *db.Node) error {
	records := map[string]json.RawMessage{}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		if len(n.Source) > 0 && json.Valid(n.Source) {
			records[n.ID] = n.Source
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(top)
	if len(records) == 0 {
		return nil
	}
	data, err := json.Marshal(records)
	if err != nil {
		return err
	}
	return w.put(path.Join(dir, SourcesFile), data)
}

func (w *writer) meta(dir string, m dirMeta) error {
	data, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	return w.put(path.Join(dir, MetaFile), data)
}

// children writes the objects of one directory and returns their order.
func (w *writer) children(dir string, kids []*db.Node) ([]entry, error) {
	names := newNamer()
	order := make([]entry, 0, len(kids))
	for _, k := range kids {
		e, err := w.node(dir, names, k)
		if err != nil {
			return nil, err
		}
		order = append(order, e)
	}
	return order, nil
}

// node writes one object into dir and returns its entry in the order there.
func (w *writer) node(dir string, names *namer, n *db.Node) (entry, error) {
	// Only UnderDoc's own backup carries the proposals of agents (T-122): any other export names those it leaves out.
	if n.Waiting > 0 && w.backup == nil {
		w.warnings = append(w.warnings, fmt.Sprintf("%s: %d proposals of agents wait on it, they stay out of this export", n.Title, n.Waiting))
	}
	switch n.Kind {
	case db.KindLine:
		return entry{Line: n.ID}, nil
	case db.KindSpace:
		return entry{Space: n.ID}, nil
	case db.KindPage, db.KindNotes:
		stem := names.take(n.Title)
		file := path.Join(dir, stem+".md")
		text, err := pageText(n, w.ownerOf(n))
		if err != nil {
			return entry{}, err
		}
		w.check(file, n, text)
		if err := w.put(file, text); err != nil {
			return entry{}, err
		}
		if len(n.Kids) > 0 {
			kids := path.Join(dir, stem)
			order, err := w.children(kids, n.Kids)
			if err != nil {
				return entry{}, err
			}
			if err := w.meta(kids, dirMeta{Order: order}); err != nil {
				return entry{}, err
			}
		}
		return entry{Name: stem + ".md"}, nil
	default:
		stem := names.take(n.Title)
		sub := path.Join(dir, stem)
		owner := w.ownerOf(n)
		order, err := w.children(sub, n.Kids)
		if err != nil {
			return entry{}, err
		}
		m := dirMeta{ID: n.ID, Kind: n.Kind, Title: n.Title, Description: n.Description, Access: n.Access, Inherit: inheritOf(n.Object), Private: n.Private,
			Owner: owner, Archived: n.Archived && n.Parent == "", Reviewed: n.Reviewed, Writing: n.Writing, Tags: n.Tags, Rights: rightsOut(n.Entries), Order: order}
		if n.List != nil {
			if err := w.list(sub, n.List); err != nil {
				return entry{}, err
			}
		}
		return entry{Name: stem}, w.meta(sub, m)
	}
}

// ListFile lies in the directory of a list and holds its fields and rows (T-107).
const ListFile = ".underdoc-list.json"

// list writes the ListFile of a list: the history of its rows and the open changes of agents of its rows and fields
// only into the backup of the command line (T-109, T-151), as for pages.
func (w *writer) list(dir string, data *db.ListData) error {
	out := db.ListData{Fields: data.Fields, Rows: slices.Clone(data.Rows), OpenFields: data.OpenFields}
	if w.backup == nil {
		out.OpenFields = nil
		for i := range out.Rows {
			out.Rows[i].History = nil
			out.Rows[i].Open = nil
		}
	}
	text, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return w.put(path.Join(dir, ListFile), text)
}

// inheritOf is what an export says of the inheritance of roles: false where an object breaks it, nothing otherwise.
func inheritOf(o db.Object) *bool {
	if !o.Breaks {
		return nil
	}
	inherit := false
	return &inherit
}

// kindOfPage is the kind a page file names: notes for a board of quick notes, else the kind of the page (T-20), if any.
func kindOfPage(o db.Object) string {
	if o.Kind == db.KindNotes {
		return o.Kind
	}
	return o.PageKind
}

// trimBody takes the blank lines off both ends of a block: they mean nothing in Markdown, and the file needs one blank
// line between blocks.
func trimBody(body string) string { return strings.Trim(body, "\r\n") }

// PageMarkdown is the Markdown file of one page as an export writes it: front matter, then each block after its marker.
// Pages below it are not part of it.
func PageMarkdown(n *db.Node) ([]byte, error) { return pageText(n, "") }

// pageText is the Markdown file of a page: front matter, then each block after its marker, one blank line apart; owner
// is the login a backup names as its owner, or "".
func pageText(n *db.Node, owner string) ([]byte, error) {
	m := pageMeta{ID: n.ID, Kind: kindOfPage(n.Object), Title: n.Title, Description: n.Description, Access: n.Access, Inherit: inheritOf(n.Object), Tags: n.Tags, Width: n.Width, Contents: n.Contents, Template: n.Template,
		Writing: n.Writing, Owner: owner, Rights: rightsOut(n.Entries)}
	if !n.Fields.Empty() {
		m.Fields = &n.Fields
	}
	if next := nextAfter(n.Blocks); n.NextBlock > next {
		m.NextBlock = n.NextBlock
	}
	front, err := yaml.Marshal(m)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("---\n")
	b.Write(front)
	b.WriteString("---\n")
	for _, block := range n.Blocks {
		b.WriteString("\n" + marker(block) + "\n")
		if body := trimBody(block.Body); body != "" {
			b.WriteString(body + "\n")
		}
	}
	return b.Bytes(), nil
}

// check reads a written page back and warns if its blocks would not come back as they are: a block that holds a line
// like a marker outside fenced code, or a fence it never closes, swallows or splits what follows.
func (w *writer) check(file string, n *db.Node, text []byte) {
	back := parsePage(text, path.Base(file))
	same := len(back.Blocks) == len(n.Blocks)
	for i := 0; same && i < len(n.Blocks); i++ {
		same = back.Blocks[i].ID == n.Blocks[i].ID && back.Blocks[i].Body == trimBody(n.Blocks[i].Body)
	}
	if !same {
		w.warnings = append(w.warnings, fmt.Sprintf("%s: the blocks will not come back exactly, a block holds a marker line or an open code fence", file))
	}
}
