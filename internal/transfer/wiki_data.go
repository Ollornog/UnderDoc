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

// The data pages of a team wiki (T-28 with T-30, docs/data-pages.md): the wiki names its tables in the front matter,
// `daten: <file>.csv` with `daten_titel`, `daten_filter` and `daten_spalten`, further tables `daten2` to `daten9`, and
// `daten_zusammen: A, B` (with `daten_zusammen_titel`) to join them into one. UnderDoc keeps a table as a block of its
// own, a fenced code block of the language data. The import adds one such block per table at the end of the page and
// keeps the front matter as it was; the export never writes those blocks into the text: unchanged, the front matter
// goes back as it came; changed or deleted, its keys of tables are written anew from the blocks.

// dataKey reads a key of a table of the wiki: the table (1 for daten, 2 to 9) and what follows its name.
var dataKey = regexp.MustCompile(`^daten([2-9])?(?:_(titel|filter|spalten))?$`)

// dataFields map the endings of the keys of the wiki to the keys of a data block.
var dataFields = []struct{ wiki, block string }{
	{"titel", datapage.KeyTitle}, {"filter", datapage.KeyFilter}, {"spalten", datapage.KeyColumns},
}

// dataSource is a block of a table the import made from the front matter: its ID and its Markdown then.
type dataSource struct {
	ID       string `json:"id"`
	Markdown string `json:"markdown"`
}

// isDataKey tells a key of the front matter that names a table or joins them.
func isDataKey(key string) bool {
	return dataKey.MatchString(key) || key == "daten_zusammen" || key == "daten_zusammen_titel"
}

// dataBlocks makes the blocks of the tables a page names in its front matter, in the order of the wiki, and adds them
// at the end of its blocks. A file found in the store of the space is named by its ID, else it stays file:<name>, which
// UnderDoc shows as not found.
func (r *wikiReader) dataBlocks(p *wikiPage, values map[string]string) {
	type table struct {
		n      int
		fields []datapage.Field
	}
	var tables []table
	for n := 1; n <= datapage.MaxSources; n++ {
		prefix := "daten"
		if n > 1 {
			prefix += strconv.Itoa(n)
		}
		name := values[prefix]
		if name == "" {
			continue
		}
		t := table{n: n, fields: []datapage.Field{{Key: datapage.KeySource, Value: r.dataSourceOf(p, name)}}}
		for _, f := range dataFields {
			if v, ok := values[prefix+"_"+f.wiki]; ok {
				t.fields = append(t.fields, datapage.Field{Key: f.block, Value: v})
			}
		}
		tables = append(tables, t)
	}
	if len(tables) == 0 {
		return
	}
	var specs []datapage.Spec
	if joined, ok := values["daten_zusammen"]; ok {
		var spec datapage.Spec
		if title, ok := values["daten_zusammen_titel"]; ok {
			spec.Fields = append(spec.Fields, datapage.Field{Key: datapage.KeyTitle, Value: title})
		}
		spec.Fields = append(spec.Fields, datapage.Field{Key: datapage.KeyColumns, Value: joined})
		spec.Sources = []datapage.Source{}
		for _, t := range tables {
			spec.Sources = append(spec.Sources, datapage.Source{Fields: t.fields})
		}
		specs = append(specs, spec)
	} else {
		for _, t := range tables {
			specs = append(specs, datapage.Spec{Source: datapage.Source{Fields: t.fields}})
		}
	}
	next := max(p.node.NextBlock, nextAfter(p.node.Blocks))
	for _, spec := range specs {
		b := db.Block{ID: "b" + strconv.Itoa(next), Body: spec.Markdown()}
		next++
		p.node.Blocks = append(p.node.Blocks, b)
		p.src.Data = append(p.src.Data, dataSource{ID: b.ID, Markdown: b.Body})
	}
	p.node.NextBlock = next
}

// dataSourceOf names the file of a table: the file of the store it finds, else file:<name>.
func (r *wikiReader) dataSourceOf(p *wikiPage, name string) string {
	name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "datei:"))
	if p.area.store != nil {
		if f := p.area.storeFile(name); f != nil {
			return "underdoc:" + f.node.ID
		}
	}
	r.warn(p.path, fmt.Sprintf("the table of %q finds no file of that name in the store of the space, it shows as not found", name))
	return "file:" + name
}

// dataOut splits the blocks of a page into those to write and, where a table the import made changed or went, the
// front matter written anew: every key of a table out, the tables of the blocks in.
func (r *renderer) dataOut(front string, blocks []db.Block, data []dataSource, self *wikiTarget) (string, []db.Block) {
	if len(data) == 0 {
		return front, blocks
	}
	made := map[string]string{}
	for _, d := range data {
		made[d.ID] = d.Markdown
	}
	var out []db.Block
	var tables []datapage.Spec
	changed := false
	seen := 0
	for _, b := range blocks {
		markdown, ok := made[b.ID]
		if !ok {
			out = append(out, b)
			continue
		}
		seen++
		if b.Body != markdown {
			changed = true
		}
		spec, err := datapage.Parse(b.Body)
		if err != nil || !wikiHolds(spec) {
			// No table any more, or one with what the front matter of the wiki cannot hold (such as the key of an outside
			// system, T-31): the block stays in the text, so nothing is lost.
			changed = true
			out = append(out, b)
			continue
		}
		tables = append(tables, spec)
	}
	if !changed && seen == len(data) {
		return front, out
	}
	for _, line := range strings.Split(strings.TrimSuffix(front, "\n"), "\n") {
		if m := frontKey.FindStringSubmatch(line); m != nil && isDataKey(m[1]) {
			front = setFront(front, m[1], "")
		}
	}
	n := 0
	// The wiki reads these keys line by line and writes them as they are, so they go as they are wherever that reads
	// them back the same.
	put := func(key, value string) { front = setFrontRaw(front, key, value) }
	prefix := func() string {
		n++
		if n == 1 {
			return "daten"
		}
		return "daten" + strconv.Itoa(n)
	}
	overflow := false
	source := func(src datapage.Source) {
		if n == datapage.MaxSources {
			overflow = true
			return
		}
		p := prefix()
		put(p, r.dataName(src.Get(datapage.KeySource), self))
		for _, f := range src.Fields {
			for _, d := range dataFields {
				if f.Key == d.block {
					put(p+"_"+d.wiki, f.Value)
				}
			}
		}
	}
	for _, spec := range tables {
		if spec.Sources != nil {
			for _, src := range spec.Sources {
				source(src)
			}
			put("daten_zusammen", spec.Get(datapage.KeyColumns))
			put("daten_zusammen_titel", spec.Get(datapage.KeyTitle))
			continue
		}
		source(spec.Source)
	}
	if overflow {
		r.warnings = append(r.warnings, self.Path+": more tables than the wiki keeps, the ones after the ninth are left out")
	}
	return front, out
}

// wikiHolds tells whether the front matter of the wiki holds a table: only source, title, filter and columns, per source
// and, for a join, title and columns of the join.
func wikiHolds(spec datapage.Spec) bool {
	known := func(fields []datapage.Field, keys ...string) bool {
		for _, f := range fields {
			if !slices.Contains(keys, f.Key) {
				return false
			}
		}
		return true
	}
	if spec.Sources == nil {
		return known(spec.Fields, datapage.KeySource, datapage.KeyTitle, datapage.KeyFilter, datapage.KeyColumns)
	}
	if !known(spec.Fields, datapage.KeyTitle, datapage.KeyColumns) || len(spec.Sources) > datapage.MaxSources {
		return false
	}
	for _, s := range spec.Sources {
		if !known(s.Fields, datapage.KeySource, datapage.KeyTitle, datapage.KeyFilter, datapage.KeyColumns) {
			return false
		}
	}
	return true
}

// dataName is the file of a table as the wiki names it: the name of a file of the store, else as written.
func (r *renderer) dataName(source string, self *wikiTarget) string {
	if name, ok := strings.CutPrefix(source, "file:"); ok {
		return name
	}
	id := strings.TrimPrefix(strings.TrimPrefix(source, "underdoc:"), "/o/")
	if t := r.index.byID[id]; t != nil && t.File && t.Ref == self.Ref {
		return path.Base(t.Path)
	}
	return source
}
