// SPDX-License-Identifier: MIT

package transfer

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// The reference fields of a wiki (T-195, ADR-48, docs/export.md#reference-fields): a case names its customer in its
// front matter, as the key of the customer's page in a folder of customers, and the page of the customer lists its
// cases. Which key names what is the wiki's own, so the manifest says it (refs); UnderDoc keeps each as a reference
// field of the page (db.FieldRef). The front matter stays as it came, and the export writes it back so.

// WikiRefField is a key of the front matter whose values name other pages: Key as the wiki writes it, Field the
// reference field it becomes (such as customer). Folder is where the pages it names lie, relative to the root of the
// space: a value is the path of a page below it, without .md, or of a folder with its overview. Prefix, where set,
// is a second field for each folder a value lies in (region for a/b, the page of a), where that folder has a page.
// Pages are the pages that count (path.Match of their path in the space, any of them; all where none); the others
// keep the key in their front matter only. List is a page that lists every page with the field, as a data block the
// import adds (and the export leaves out while it is as it came).
type WikiRefField struct {
	Key    string   `yaml:"key"`
	Field  string   `yaml:"field"`
	Folder string   `yaml:"folder,omitempty"`
	Prefix string   `yaml:"prefix,omitempty"`
	Pages  []string `yaml:"pages,omitempty"`
	List   string   `yaml:"list,omitempty"`
}

// wikiKey is a key of the front matter as the import reads it (T-189).
var wikiKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// checkRefFields checks the reference fields of a manifest: a key of the front matter once and not one of the fields,
// a field and a prefix as UnderDoc names reference fields, patterns that read.
func checkRefFields(fields []WikiRefField) error {
	seen := map[string]bool{}
	for _, f := range fields {
		bad := func(why string) error { return fmt.Errorf("%s: refs: %q %s", WikiManifest, f.Key, why) }
		if !wikiKey.MatchString(f.Key) || seen[f.Key] {
			return bad("is not a key of the front matter, or stands twice")
		}
		seen[f.Key] = true
		taken := f.Key == wikiPlus || isDataKey(f.Key)
		for _, w := range wikiFields {
			taken = taken || w.key == f.Key
		}
		if taken {
			return bad("is already a field of the page")
		}
		if !db.ValidRefKey(f.Field) {
			return bad("needs a field of lower case letters, digits and _, such as customer, that is no column of a page")
		}
		if f.Prefix != "" && (!db.ValidRefKey(f.Prefix) || f.Prefix == f.Field) {
			return bad("has a prefix that is no other field such as region")
		}
		for _, p := range f.Pages {
			if _, err := path.Match(p, ""); err != nil {
				return bad("has a pattern of pages that does not read: " + p)
			}
		}
		if f.List != "" && !strings.HasSuffix(strings.ToLower(f.List), ".md") {
			return bad("has a list that is no page (.md)")
		}
	}
	return nil
}

// counts tells whether a page by its path in its space carries the field.
func (f WikiRefField) counts(rel string) bool {
	if len(f.Pages) == 0 {
		return true
	}
	for _, p := range f.Pages {
		if ok, _ := path.Match(p, rel); ok {
			return true
		}
	}
	return false
}

// refValues are the values of a key that names pages: apart by commas, the whole in square brackets or not.
func refValues(v string) []string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
		v = v[1 : len(v)-1]
	}
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// normal is a value as the wiki reads it: without quotes and slashes at its ends, without the folder (as a whole or
// by its last name) in front, without .md and without the overview of a folder at its end.
func (f WikiRefField) normal(v string) string {
	v = strings.Trim(strings.TrimSpace(v), `"'`)
	v = strings.Trim(strings.TrimSpace(v), "/")
	if f.Folder != "" {
		folder := strings.Trim(f.Folder, "/")
		for _, front := range []string{folder + "/", path.Base(folder) + "/"} {
			if len(v) > len(front) && strings.EqualFold(v[:len(front)], front) {
				v = v[len(front):]
				break
			}
		}
	}
	if len(v) > 3 && strings.EqualFold(v[len(v)-3:], ".md") {
		v = v[:len(v)-3]
	}
	overview := "/" + strings.TrimSuffix(wikiOverview, ".md")
	if len(v) > len(overview) && strings.EqualFold(v[len(v)-len(overview):], overview) {
		v = v[:len(v)-len(overview)]
	}
	return strings.Trim(v, "/")
}

// target is the page a value names in a space: the page of that path below the folder, or the overview of the folder
// of that path; the moves of the space are followed.
func (f WikiRefField) target(a *wikiArea, v string) *wikiPage {
	at := "/" + path.Join(strings.Trim(f.Folder, "/"), v)
	if p := a.find("", at+".md"); p != nil {
		return p
	}
	return a.find("", at)
}

// pageRefs reads the reference fields of a page, once every page has its key: each value a reference to the page it
// names, by that key until the import gives it its ID, or its name alone, named in the warnings, where it finds none;
// with a prefix, one more for each folder above it that has a page.
func (r *wikiReader) pageRefs(p *wikiPage) {
	var refs []db.FieldRef
	for _, f := range r.refs {
		v, ok := p.values[f.Key]
		if !ok || !f.counts(p.path) {
			continue
		}
		for _, raw := range refValues(v) {
			name := f.normal(raw)
			if name == "" {
				continue
			}
			ref := db.FieldRef{Key: f.Field, Name: name}
			if to := f.target(p.area, name); to != nil && to != p {
				ref.To = to.node.Key
			} else {
				r.warn(p.path, fmt.Sprintf("%s %q finds no page, the field %s names it without one", f.Key, name, f.Field))
			}
			refs = append(refs, ref)
			if f.Prefix == "" {
				continue
			}
			for at := path.Dir(name); at != "." && at != "/"; at = path.Dir(at) {
				if to := f.target(p.area, at); to != nil && to != p {
					refs = append(refs, db.FieldRef{Key: f.Prefix, To: to.node.Key, Name: at})
				}
			}
		}
	}
	if len(refs) == 0 {
		return
	}
	// Checked as the database keeps them, the keys of the import standing in for the IDs.
	check := slices.Clone(refs)
	for i := range check {
		check[i].To = ""
	}
	if _, err := db.CheckFields(db.Fields{Refs: check}); err != nil {
		r.warn(p.path, fmt.Sprintf("the references of the page do not fit its fields (%v), they are kept in the front matter only", err))
		return
	}
	p.node.Fields.Refs = refs
}

// refLists adds the table of every page with a reference field to the page its List names, in each space that has it:
// a data block of the pages that hold the field, the last in the tree first.
func (r *wikiReader) refLists() {
	for _, f := range r.refs {
		if f.List == "" {
			continue
		}
		for _, a := range r.areas {
			p := a.pages[strings.ToLower(strings.Trim(f.List, "/"))]
			if p == nil {
				continue
			}
			spec := datapage.Spec{Source: datapage.Source{Fields: []datapage.Field{
				{Key: datapage.KeySource, Value: db.AllSpaces},
				{Key: datapage.KeyFilter, Value: f.Field},
				{Key: datapage.KeyColumns, Value: "title, " + f.Field + ", status, description"},
				{Key: datapage.KeySort, Value: "-place"},
			}}}
			next := max(p.node.NextBlock, nextAfter(p.node.Blocks))
			b := db.Block{ID: "b" + strconv.Itoa(next), Body: spec.Markdown()}
			p.node.Blocks = append(p.node.Blocks, b)
			p.node.NextBlock = next + 1
			p.src.Lists = append(p.src.Lists, dataSource{ID: b.ID, Markdown: b.Body})
		}
	}
}

// listsOut leaves out the tables of reference fields the import added, while they are as they came; one a person
// changed stays in the text, so nothing is lost.
func listsOut(blocks []db.Block, lists []dataSource) []db.Block {
	if len(lists) == 0 {
		return blocks
	}
	return slices.DeleteFunc(slices.Clone(blocks), func(b db.Block) bool {
		return slices.ContainsFunc(lists, func(d dataSource) bool { return d.ID == b.ID && d.Markdown == b.Body })
	})
}
