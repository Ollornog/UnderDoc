// SPDX-License-Identifier: MIT

package web

import (
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/route"
)

// The tables of ideas and projects (T-66, B-19, docs/network-plans.md#tables-of-ideas-and-projects): a page of the kind
// overview or register whose field lists turns them on lists, below its text, the pages below its folder or the folder it
// names, one table per folder, with the columns that hold a value. Computed when the page shows, for its reader: a page the reader may not read is in no
// table, and a folder the reader may not read gives its table no name.

// fieldTableText holds the words of the tables, in one place for the translation (T-32).
var fieldTableText = struct {
	Unnamed, Page, Category, By, Description, Plus, Status, Rows string
}{
	Unnamed:     "Pages with fields",
	Page:        "Page",
	Category:    "Category",
	By:          "By",
	Description: "Description",
	Plus:        "Plus",
	Status:      "Status",
	Rows:        "%d pages in all.",
}

// autoFields is the key of a table of pages with fields.
const autoFields = "fields"

// fieldColumn is a column of a table of pages with fields: its name and how a page fills it.
type fieldColumn struct {
	name string
	cell func(db.FieldPage) string
}

var fieldColumns = []fieldColumn{
	{fieldTableText.Category, func(p db.FieldPage) string { return p.Fields.Category }},
	{fieldTableText.By, func(p db.FieldPage) string { return p.Fields.By }},
	{fieldTableText.Description, func(p db.FieldPage) string { return p.Description }},
	// How many back the page, each once, and who (B-19).
	{fieldTableText.Plus, func(p db.FieldPage) string {
		if len(p.Fields.Plus) == 0 {
			return ""
		}
		return strconv.Itoa(len(p.Fields.Plus)) + " (" + p.Fields.Plus.String() + ")"
	}},
	{fieldTableText.Status, func(p db.FieldPage) string { return p.Fields.Status }},
}

// fieldTables makes the sections of the tables of an overview for the reader of the request: one per folder, in the
// order the database gives them.
func (h *handler) fieldTables(r *http.Request, o db.Object, lang string) []apiAuto {
	ctx := r.Context()
	user, _ := account.From(ctx)
	pages, err := h.options.DB.FieldPages(ctx, o.ID, user.ID)
	if err != nil || len(pages) == 0 {
		return nil
	}
	var out []apiAuto
	for start := 0; start < len(pages); {
		end := start
		for end < len(pages) && pages[end].Folder == pages[start].Folder {
			end++
		}
		group := pages[start:end]
		name, unnamed := group[0].FolderTitle, false
		if name == "" {
			name, unnamed = fieldTableText.Unnamed, true
		}
		var cols []fieldColumn
		for _, c := range fieldColumns {
			for _, p := range group {
				if c.cell(p) != "" {
					cols = append(cols, c)
					break
				}
			}
		}
		out = append(out, apiAuto{Key: autoFields, Name: name, Unnamed: unnamed, Items: []apiAutoItem{}, HTML: fieldTableHTML(group, cols, lang),
			Markdown: fieldTableMarkdown(group, cols), Count: len(group)})
		start = end
	}
	return out
}

func fieldTableHTML(pages []db.FieldPage, cols []fieldColumn, lang string) string {
	var b strings.Builder
	b.WriteString(`<div class="table-container" data-fieldtable><table class="table"><thead><tr><th>` + html.EscapeString(translate(lang, fieldTableText.Page)) + `</th>`)
	for _, c := range cols {
		b.WriteString(`<th>` + html.EscapeString(translate(lang, c.name)) + `</th>`)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for _, p := range pages {
		b.WriteString(`<tr><td><a class="font-medium underline underline-offset-4" href="` + html.EscapeString(route.Object(p.ID)) + `">` + html.EscapeString(p.Title) + `</a></td>`)
		for _, c := range cols {
			b.WriteString(`<td>` + html.EscapeString(c.cell(p)) + `</td>`)
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
	return b.String()
}

func fieldTableMarkdown(pages []db.FieldPage, cols []fieldColumn) string {
	cell := func(s string) string { return strings.ReplaceAll(oneLine(s, 120), "|", `\|`) }
	head, rule := []string{fieldTableText.Page}, []string{"---"}
	for _, c := range cols {
		head, rule = append(head, c.name), append(rule, "---")
	}
	var b strings.Builder
	b.WriteString("| " + strings.Join(head, " | ") + " |\n| " + strings.Join(rule, " | ") + " |\n")
	for i, p := range pages {
		if i == mcpMaxRows {
			b.WriteString(strings.Replace(fieldTableText.Rows, "%d", strconv.Itoa(len(pages)), 1) + "\n")
			break
		}
		row := []string{cell(p.Title) + " " + uri(db.Address{Object: p.ID})}
		for _, c := range cols {
			row = append(row, cell(c.cell(p)))
		}
		b.WriteString("| " + strings.Join(row, " | ") + " |\n")
	}
	return b.String()
}
