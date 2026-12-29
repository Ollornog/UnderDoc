// SPDX-License-Identifier: MIT

package transfer

import (
	"fmt"
	"path"
	"reflect"
	"strconv"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// The fields of the pages of a team wiki (T-65, T-66, docs/export.md): its ideas and projects keep `kategorie`, `von`,
// `plus` and `status` in their front matter, its network plans `netzplan` and `netzplan_soll`, the YAML files of the
// store. The import makes them the fields of the page (db.Fields) and keeps the front matter as it was; the export
// writes back only the keys whose field changed, a file by its name, plus as a number.

// wikiFields maps the keys of the wiki to the fields: how to read one and what it holds.
var wikiFields = []struct {
	key string
	get func(*db.Fields) *string
}{
	{"kategorie", func(f *db.Fields) *string { return &f.Category }},
	{"von", func(f *db.Fields) *string { return &f.By }},
	{"status", func(f *db.Fields) *string { return &f.Status }},
	{"netzplan", func(f *db.Fields) *string { return &f.NetPlan }},
	{"netzplan_soll", func(f *db.Fields) *string { return &f.NetPlanTarget }},
}

// wikiPlus is the key of the count of plus of an idea.
const wikiPlus = "plus"

// isPlanKey tells the keys that name a file of the store.
func isPlanKey(key string) bool { return key == "netzplan" || key == "netzplan_soll" }

// fields reads the fields of a page from its front matter, once the stores are read, so a network plan finds its file.
// A value the fields cannot hold stays in the front matter only, with a warning.
func (r *wikiReader) fields(p *wikiPage) {
	var f db.Fields
	for _, w := range wikiFields {
		v, ok := p.values[w.key]
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		if isPlanKey(w.key) {
			v = r.planOf(p, v)
		}
		*w.get(&f) = v
		if _, err := db.CheckFields(f); err != nil {
			r.warn(p.path, fmt.Sprintf("%s %q does not fit a field (%v), it is kept in the front matter only", w.key, p.values[w.key], err))
			*w.get(&f) = ""
		}
	}
	if v, ok := p.values[wikiPlus]; ok && strings.TrimSpace(v) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if f.Plus = &n; err != nil || n < 0 || n > db.MaxPlus {
			r.warn(p.path, fmt.Sprintf("plus %q is no count from 0 to %d, it is kept in the front matter only", v, db.MaxPlus))
			f.Plus = nil
		}
	}
	if f.Empty() {
		return
	}
	p.node.Fields = f
	kept := f
	p.src.Fields = &kept
}

// planOf names the file of a network plan: the file of the store it finds, else file:<name>.
func (r *wikiReader) planOf(p *wikiPage, name string) string {
	name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "datei:"))
	if p.area.store != nil {
		if f := p.area.storeFile(name); f != nil {
			return "underdoc:" + f.node.ID
		}
	}
	r.warn(p.path, fmt.Sprintf("the network plan %q finds no file of that name in the store of the space, it shows as not found", name))
	return "file:" + name
}

// fieldsOut sets in the front matter the keys whose field changed since the import, each as the wiki reads it; a field
// taken away takes its line out. Unchanged fields leave their lines as they came.
func (r *renderer) fieldsOut(front string, now db.Fields, was *db.Fields, self *wikiTarget) string {
	var before db.Fields
	if was != nil {
		before = *was
	}
	if reflect.DeepEqual(now, before) {
		return front
	}
	for _, w := range wikiFields {
		v, old := *w.get(&now), *w.get(&before)
		if v == old {
			continue
		}
		if isPlanKey(w.key) && v != "" {
			v = r.dataName(v, self)
		}
		// As the line had it: in quotes where it was quoted, plain where YAML reads it back so.
		front = setFront(front, w.key, v)
	}
	if (now.Plus == nil) != (before.Plus == nil) || now.Plus != nil && *now.Plus != *before.Plus {
		v := ""
		if now.Plus != nil {
			v = strconv.Itoa(*now.Plus)
		}
		front = setFrontRaw(front, wikiPlus, v)
	}
	return front
}

// The overview of a folder of the wiki is its page übersicht.md, the start of a space its start.md: without a kind of
// their own (a type without an art that names one), the import makes them pages of the kind overview, which show the
// tables of ideas and projects below them (T-66).
const wikiStart = "start.md"

// kindOf is the kind a page of the wiki gets at the import: what its type and art say, else overview for an overview or
// a start page. overview tells that the kind came from the name of the file.
func kindOf(typ, art, rel string) (kind string, overview bool) {
	if k := pagekind.FromTeamWiki(typ, art); k != "" {
		return k, false
	}
	if name := strings.ToLower(path.Base(rel)); name == wikiOverview || strings.EqualFold(rel, wikiStart) || strings.EqualFold(rel, "Wiki/"+wikiStart) {
		return pagekind.Overview, true
	}
	return "", false
}

// importedKind is the kind the import gave a page, by the record of its source: what kindOf gave then.
func importedKind(src *pageSource) string {
	if src.Overview {
		return pagekind.Overview
	}
	return pagekind.FromTeamWiki(src.Type, src.Art)
}
