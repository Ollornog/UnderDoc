// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/route"
	"github.com/Ollornog/UnderDoc/internal/sheet"
	"github.com/Ollornog/gridport"
)

// Data pages and automatic sections (T-30, ADR-27). A block that is a data table (internal/datapage) names CSV files or
// other spreadsheets of the files; the table is computed from them when the page shows, for its reader, and never
// stored. Automatic sections are computed the same way: who links here, the records among them, where the page is
// embedded and what it embeds, and on an overview the pages of its folder it does not lead to and the pages per tag.
// They hold only what the reader may read.

// dataRows is how many rows a data table shows in a page, as many as a team wiki shows (T-189); MCP shows mcpMaxRows.
const dataRows = 1000

// sentence is what a data table tells its reader about a source, a whole sentence, as datapage.Reader asks.
type sentence string

func (s sentence) Error() string { return string(s) }

// errSource is the one answer for a source that cannot be read: it never tells whether a file exists that the reader
// may not read.
var errSource error = sentence("A source of this table is not to be found, or you may not read it.")

// dataReader reads the sources of data tables for the reader of the request: a file of the database the reader reads,
// by its address, its first visible sheet with its first row as the head. file:<name> is a file an import has not
// found yet (T-28). A space, folder or page the reader reads, or pages for every space, gives its pages (pageRows).
// What it cannot read it says in lang: the reader's language in a page, English to an agent and in an export.
func (h *handler) dataReader(r *http.Request, lang string) datapage.Reader {
	missing := sentence(translate(lang, errSource.Error()))
	return func(source string) (datapage.Rows, error) {
		if name, ok := strings.CutPrefix(source, "file:"); ok {
			return datapage.Rows{}, sentence(translate(lang, "The file %q was not found when this page was imported; choose the file in the table's source.", name))
		}
		if strings.TrimSpace(source) == db.AllSpaces && h.options.DB != nil {
			return h.pageRows(r, db.AllSpaces, lang)
		}
		ref, err := parseRef(source)
		if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" || h.options.DB == nil {
			return datapage.Rows{}, missing
		}
		ctx := r.Context()
		user, _ := account.From(ctx)
		// A space, folder or page is a source of its pages (T-196); what is no file is that, or nothing.
		if o, err := h.options.DB.Object(ctx, ref.Address.Object, user.ID); err == nil && o.Kind != db.KindFile {
			return h.pageRows(r, o.ID, lang)
		}
		if h.options.Sheets == nil {
			return datapage.Rows{}, missing
		}
		f, err := h.options.DB.File(ctx, ref.Address.Object, user.ID)
		if err != nil {
			return datapage.Rows{}, missing
		}
		if !gridport.Readable(f.ContentType) {
			return datapage.Rows{}, sentence(translate(lang, "%s is no CSV file or spreadsheet.", f.Title))
		}
		wb, err := h.options.Sheets.Workbook(ctx, h.tenant(r), f.Blob, f.ContentType, f.Title)
		var reason *sheet.Reason
		switch {
		case errors.As(err, &reason):
			return datapage.Rows{}, sentence(f.Title + ": " + reasonIn(lang, reason.Text))
		case err != nil:
			return datapage.Rows{}, sentence(translate(lang, "%s cannot be read now.", f.Title))
		}
		visible := wb.Visible()
		if len(visible) == 0 {
			return datapage.Rows{Name: f.Title}, nil
		}
		s, _ := wb.Sheet(visible[0])
		grid := wb.Grid(s, s.Used(), gridport.LangOf(h.language(r)), 0, gridport.MaxRows)
		out := datapage.Rows{Name: f.Title}
		for i, row := range grid.Rows {
			cells := make([]string, len(grid.Cols))
			for _, c := range row.Cells {
				for k, col := range grid.Cols {
					if col == c.Col {
						cells[k] = c.Text
					}
				}
			}
			if i == 0 {
				out.Head = cells
				continue
			}
			out.Rows = append(out.Rows, cells)
		}
		return out, nil
	}
}

// dataSources are the files a data block reads, by their IDs.
func dataSources(body string) []string {
	spec, err := datapage.Parse(body)
	if err != nil {
		return nil
	}
	var ids []string
	for _, src := range append([]datapage.Source{spec.Source}, spec.Sources...) {
		if ref, err := parseRef(src.Get(datapage.KeySource)); err == nil && ref.Folder == "" && ref.Address.Object != "" {
			ids = append(ids, ref.Address.Object)
		}
	}
	return ids
}

// dataTable renders a data block for the reader: its title, the table, how many rows pass, and what is missing.
func (h *handler) dataTable(r *http.Request, body string) string {
	lang := h.language(r)
	spec, err := datapage.Parse(body)
	if err != nil {
		return `<div class="alert" data-datatable><section>` + html.EscapeString(translate(lang, err.Error())) + `</section></div>`
	}
	say := func(format string, args ...any) string { return translate(lang, format, args...) }
	t := datapage.BuildIn(spec, h.dataReader(r, lang), h.sourceFields(r, lang), dataRows, say)
	var b strings.Builder
	b.WriteString(`<figure data-datatable>`)
	if t.Title != "" {
		b.WriteString(`<figcaption class="font-semibold">` + html.EscapeString(t.Title) + `</figcaption>`)
	}
	for _, note := range t.Notes {
		b.WriteString(`<p class="text-sm text-muted-foreground" data-datanote>` + html.EscapeString(note) + `</p>`)
	}
	if len(t.Head) > 0 {
		b.WriteString(`<div class="table-container"><table class="table"><thead><tr>`)
		for _, h := range t.Head {
			b.WriteString(`<th>` + html.EscapeString(h) + `</th>`)
		}
		b.WriteString(`</tr></thead><tbody>`)
		for i, row := range t.Rows {
			b.WriteString(`<tr>`)
			for k, c := range row {
				// The column that names a page links to it (T-196); its address is an ID, escaped all the same.
				if k == t.Link && i < len(t.Refs) && t.Refs[i] != "" {
					b.WriteString(`<td><a class="font-medium underline underline-offset-4" href="/o/` + html.EscapeString(url.PathEscape(t.Refs[i])) + `">` + html.EscapeString(c) + `</a></td>`)
					continue
				}
				b.WriteString(`<td>` + html.EscapeString(c) + `</td>`)
			}
			b.WriteString(`</tr>`)
		}
		b.WriteString(`</tbody></table></div>`)
	}
	fmt.Fprintf(&b, `<p class="text-sm text-muted-foreground" data-datacount>%s</p></figure>`, html.EscapeString(rowsText(lang, t)))
	return b.String()
}

// rowsText says how many rows a table shows of how many.
func rowsText(lang string, t datapage.Table) string {
	switch {
	case t.Total == 1:
		return translate(lang, "1 row.")
	case len(t.Rows) < t.Total:
		return translate(lang, "%d of %d rows; narrow them with the filter.", len(t.Rows), t.Total)
	}
	return translate(lang, "%d rows.", t.Total)
}

// dataMarkdownRefs writes a data table for an agent as a Markdown table of at most mcpMaxRows rows, with the total, and
// gives the addresses of the rows it shows, the pages of a query of pages.
func (h *handler) dataMarkdownRefs(r *http.Request, body string) (string, []string) {
	spec, err := datapage.Parse(body)
	if err != nil {
		return err.Error() + "\n", nil
	}
	t := datapage.BuildWith(spec, h.dataReader(r, "en"), h.sourceFields(r, "en"), mcpMaxRows)
	var b strings.Builder
	if t.Title != "" {
		b.WriteString(t.Title + "\n\n")
	}
	b.WriteString(markdownTable(t, 0))
	b.WriteString(rowsText("en", t) + "\n")
	return b.String(), refsOnly(t.Refs)
}

// markdownTable writes the notes and the rows of a table from offset on as a Markdown table; the column that names a
// page has its address behind (T-196).
func markdownTable(t datapage.Table, offset int) string {
	var b strings.Builder
	for _, note := range t.Notes {
		b.WriteString("Note: " + note + "\n")
	}
	cell := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(oneLine(s, 200), "|", `\|`), "\n", " ")
	}
	if len(t.Head) > 0 {
		var head, rule []string
		for _, c := range t.Head {
			head, rule = append(head, cell(c)), append(rule, "---")
		}
		b.WriteString("| " + strings.Join(head, " | ") + " |\n| " + strings.Join(rule, " | ") + " |\n")
		for i := offset; i < len(t.Rows); i++ {
			var cells []string
			for k, c := range t.Rows[i] {
				text := cell(c)
				if k == t.Link && i < len(t.Refs) && t.Refs[i] != "" {
					text += " (" + uriScheme + t.Refs[i] + ")"
				}
				cells = append(cells, text)
			}
			b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		}
	}
	return b.String()
}

// apiAuto is an automatic section of a page: its name and what it lists, for the reader, computed when it shows.
type apiAuto struct {
	Key   string        `json:"key"`
	Name  string        `json:"name"`
	Items []apiAutoItem `json:"items"`
	// Unnamed marks a table of fields whose folder the reader may not know: its name is UnderDoc's, not a folder's.
	Unnamed bool `json:"unnamed,omitempty"`
	// Field is the reference field of a section of the pages that name this one (T-195), such as customer.
	Field string `json:"field,omitempty"`
	// Intro is a sentence under the heading that says what the section lists, such as the short name it looks for.
	Intro string `json:"intro,omitempty"`
	// HTML is a section the server lays out itself, such as a network plan (T-65), every text in it escaped; it shows in
	// place of the items. Markdown is the same for an agent, Count how many rows it has, Files the files it read.
	HTML     string   `json:"html,omitempty"`
	Markdown string   `json:"-"`
	Count    int      `json:"-"`
	Files    []string `json:"-"`
}

type apiAutoItem struct {
	Title string `json:"n"`
	URL   string `json:"url"`
	Note  string `json:"note,omitempty"`
}

// The automatic sections, in the order they show.
const (
	autoRecords   = "records"
	autoLinks     = "links"
	autoUsedIn    = "usedIn"
	autoEmbeds    = "embeds"
	autoNotLinked = "notLinked"
	autoTags      = "tags"
	// autoNamed are the pages that name a page by a reference field (T-195), one section per field.
	autoNamed = "named"
	// autoParticipants are the cases a person takes part in, on the page of the person (T-200).
	autoParticipants = "participants"
)

// autoSections computes the automatic sections of a page for the reader of the request; empty sections are left out.
// What the server lays out itself is in lang; the names stay English, the script of the workspace says them.
func (h *handler) autoSections(r *http.Request, o db.Object, lang string) []apiAuto {
	ctx := r.Context()
	user, _ := account.From(ctx)
	database := h.options.DB
	var out []apiAuto
	add := func(key, name string, items []apiAutoItem) {
		if len(items) > 0 {
			out = append(out, apiAuto{Key: key, Name: name, Items: items})
		}
	}
	if o.Kind == db.KindPage {
		if fields, err := database.PageFields(ctx, o.ID, user.ID); err == nil {
			if plan, ok := h.netPlanOf(r, fields, lang); ok {
				out = append(out, apiAuto{Key: autoNetPlan, Name: netPlanText.Name, Items: []apiAutoItem{}, HTML: netPlanHTML(plan),
					Markdown: netPlanMarkdown(plan), Count: plan.rows(), Files: plan.files})
			}
		}
	}
	pages := func(list []db.PageRef, note func(db.PageRef) string) []apiAutoItem {
		var items []apiAutoItem
		for _, p := range list {
			item := apiAutoItem{Title: p.Title, URL: route.Object(p.ID)}
			if note != nil {
				item.Note = note(p)
			}
			items = append(items, item)
		}
		return items
	}
	if links, err := database.LinksHere(ctx, o.ID, user.ID); err == nil {
		var records, others []db.PageRef
		for _, p := range links {
			if p.Kind == pagekind.Record {
				records = append(records, p)
			} else {
				others = append(others, p)
			}
		}
		add(autoRecords, "Records that link here", pages(records, nil))
		add(autoLinks, "Links here", pages(others, nil))
	}
	if used, err := database.UsedIn(ctx, o.ID, user.ID); err == nil {
		var items []apiAutoItem
		seen := map[string]bool{}
		for _, u := range used {
			if seen[u.Page] {
				continue
			}
			seen[u.Page] = true
			items = append(items, apiAutoItem{Title: u.Title, URL: route.Object(u.Page) + "#" + u.Block})
		}
		add(autoUsedIn, "Embedded in", items)
	}
	if embeds, err := database.Embeds(ctx, o.ID, user.ID); err == nil {
		var items []apiAutoItem
		for _, e := range embeds {
			items = append(items, apiAutoItem{Title: e.Title, URL: route.Object(e.Address.Object) + anchorOf(e.Address), Note: e.Name})
		}
		add(autoEmbeds, "Embedded content", items)
	}
	if loose, err := database.NotLinkedFrom(ctx, o.ID, user.ID); err == nil {
		add(autoNotLinked, "More pages in this folder", pages(loose, nil))
	}
	if tagged, err := database.TaggedBelow(ctx, o.ID, user.ID); err == nil && len(tagged) > 0 {
		byTag := map[string][]db.PageRef{}
		var tags []string
		for _, p := range tagged {
			for _, tag := range p.Tags {
				if _, ok := byTag[tag]; !ok {
					tags = append(tags, tag)
				}
				byTag[tag] = append(byTag[tag], p)
			}
		}
		var items []apiAutoItem
		slices.Sort(tags)
		for _, tag := range tags {
			items = append(items, pages(byTag[tag], func(db.PageRef) string { return "#" + tag })...)
		}
		add(autoTags, "Pages per tag", items)
	}
	if o.Kind == db.KindPage {
		out = append(out, h.namedBy(r, o, lang)...)
		out = append(out, h.takesPart(r, o, lang)...)
		out = append(out, h.fieldTables(r, o, lang)...)
	}
	return out
}

// namedText holds the words of the pages that name a page by a reference field (T-195).
var namedText = struct{ Name string }{Name: "Pages that name this as %s"}

// namedBy makes a section for each reference field by which pages name this one, such as the cases of a customer: the
// last in the tree first, each with its status and description, only the pages the reader reads (db.NamedBy).
func (h *handler) namedBy(r *http.Request, o db.Object, lang string) []apiAuto {
	user, _ := account.From(r.Context())
	named, err := h.options.DB.NamedBy(r.Context(), o.ID, user.ID)
	if err != nil {
		return nil
	}
	var out []apiAuto
	for _, p := range named {
		if len(out) == 0 || out[len(out)-1].Field != p.Key {
			out = append(out, apiAuto{Key: autoNamed, Field: p.Key, Name: translate(lang, namedText.Name, p.Key)})
		}
		s := &out[len(out)-1]
		s.Items = append(s.Items, caseItem(p))
	}
	return out
}

// caseItem is a page of a case in a section: its title, and its status and description as its note.
func caseItem(p db.NamedPage) apiAutoItem {
	var parts []string
	for _, s := range []string{p.Fields.Status, p.Description} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return apiAutoItem{Title: p.Title, URL: route.Object(p.ID), Note: strings.Join(parts, " · ")}
}

// takesPartText holds the words of the cases a person takes part in (T-200).
var takesPartText = struct{ Name, Intro string }{
	Name:  "Cases with participation",
	Intro: "Case pages that name the short name %s or link this page.",
}

// takesPart is the section of the cases a person takes part in, on the page of the person: the last in the tree first,
// each as in the section of a reference field, only the pages the reader reads (db.TakesPart); none without a case.
func (h *handler) takesPart(r *http.Request, o db.Object, lang string) []apiAuto {
	user, _ := account.From(r.Context())
	code, cases, err := h.options.DB.TakesPart(r.Context(), o.ID, user.ID)
	if err != nil || len(cases) == 0 {
		return nil
	}
	s := apiAuto{Key: autoParticipants, Name: translate(lang, takesPartText.Name), Intro: translate(lang, takesPartText.Intro, code)}
	for _, p := range cases {
		s.Items = append(s.Items, caseItem(p))
	}
	return []apiAuto{s}
}
