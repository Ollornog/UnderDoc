// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// The pages of a place as the source of a data block (T-196, ADR-47): `source: underdoc:<id>` of a space, folder or
// page, or `source: pages` for every space the reader reads, gives one row per page the reader may read, its fields as
// columns. The rows are decided by the database for the reader of the request, before any count; the filter, the order
// and the columns are those of every data block. The MCP tool query_pages runs the same block.

// pageQueryText holds the words of the page query, in one place for the translation (T-32).
var pageQueryText = struct {
	Name, Shared, More string
}{
	Name:   "The pages",
	Shared: "A list of pages does not show in a shared link.",
	More:   "More than %d pages you may read lie there; the table looks at the first %d by title. Name a folder as the source.",
}

// pageColumns are the columns a query of pages shows where the block names none.
const pageColumns = "title, owner, progress, next_step, status"

// pageRows reads the pages of a place (an object ID, or db.AllSpaces) for the reader of the request. A link being
// frozen shows none: it would show the maker's pages to whoever has the link.
func (h *handler) pageRows(r *http.Request, place, lang string) (datapage.Rows, error) {
	if _, frozen := r.Context().Value(releaseKey{}).([]string); frozen {
		return datapage.Rows{}, sentence(translate(lang, pageQueryText.Shared))
	}
	user, _ := account.From(r.Context())
	pages, more, err := h.options.DB.QueryPages(r.Context(), place, user.ID)
	if err != nil {
		return datapage.Rows{}, sentence(translate(lang, errSource.Error()))
	}
	// A column for each reference field the pages hold (T-195), such as customer: the page it names where the reader
	// reads it, else the name the page wrote.
	head := append(slices.Clone(db.PageColumns), db.RefKeys(pages)...)
	// Open: a reference field no page the reader reads holds yet is an empty column, not a note, which would tell
	// nothing either way.
	out := datapage.Rows{Name: translate(lang, pageQueryText.Name), Head: head, Link: "title", Open: true}
	for _, p := range pages {
		row := make([]string, len(head))
		for i, c := range head {
			row[i] = p.Cell(c)
		}
		out.Rows = append(out.Rows, row)
		out.Refs = append(out.Refs, p.ID)
	}
	if more {
		out.Notes = append(out.Notes, translate(lang, pageQueryText.More, db.MaxPageQuery, db.MaxPageQuery))
	}
	return out, nil
}

// queryPagesIn is what query_pages takes: the parts of a data block.
type queryPagesIn struct {
	Source  string `json:"source" jsonschema:"the space, folder or page whose pages to list, underdoc:<id>; pages for every space you may read"`
	Filter  string `json:"filter,omitempty" jsonschema:"which pages, as in a data block: owner & status!=done | status=open; = != ~ compare, a column alone is not empty, !column empty, & binds closer than |"`
	Columns string `json:"columns,omitempty" jsonschema:"the columns apart by commas: title, owner, progress, next_step, status, category, by, plus, plus_names, description, kind, folder, space, changed, and each reference field the pages hold, such as customer; title, owner, progress, next_step, status without it"`
	Sort    string `json:"sort,omitempty" jsonschema:"the order apart by commas: owner, -changed, status=open (those first)"`
	Offset  int    `json:"offset,omitempty" jsonschema:"the first row to show, for the next 20"`
}

var queryPagesSchema = inputSchema[queryPagesIn]()

// addPageQueryTool adds query_pages.
func (t *mcpTools) addPageQueryTool(server *mcp.Server, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{Name: "query_pages", Annotations: readOnly, InputSchema: queryPagesSchema,
		Description: "List the pages of a space or folder, or of every space you may read, by their fields: who owns a piece " +
			"of work, how far it is, the next step. Filter, columns and order as in a data block; at most 20 rows with " +
			"each page's address, the total, offset for the next 20. Only pages you may read."}, t.queryPages)
}

// queryPages answers the rows of a query of pages, as a data block with that source shows them.
func (t *mcpTools) queryPages(_ context.Context, _ *mcp.CallToolRequest, in queryPagesIn) (*mcp.CallToolResult, any, error) {
	source := strings.TrimSpace(in.Source)
	if source != db.AllSpaces {
		ref, err := parseRef(source)
		if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" || ref.Address.Object == "" {
			return refusal("source: a space, folder or page, underdoc:<id>, or pages for every space you may read."), nil, nil
		}
		source = uriScheme + ref.Address.Object
	}
	if strings.ContainsAny(in.Filter+in.Columns+in.Sort, "\r\n") {
		return refusal("filter, columns and sort are one line each."), nil, nil
	}
	columns := in.Columns
	if strings.TrimSpace(columns) == "" {
		columns = pageColumns
	}
	fields := []datapage.Field{{Key: datapage.KeySource, Value: source}, {Key: datapage.KeyColumns, Value: columns}}
	if in.Filter != "" {
		fields = append(fields, datapage.Field{Key: datapage.KeyFilter, Value: in.Filter})
	}
	if in.Sort != "" {
		fields = append(fields, datapage.Field{Key: datapage.KeySort, Value: in.Sort})
	}
	offset := max(in.Offset, 0)
	table := datapage.Build(datapage.Spec{Source: datapage.Source{Fields: fields}}, t.h.pageOnlyReader(t.r), offset+mcpMaxRows)
	var b strings.Builder
	for _, note := range table.Notes {
		b.WriteString("Note: " + note + "\n")
	}
	if len(table.Head) > 0 {
		b.WriteString(markdownTable(table, offset))
	}
	shown := max(min(len(table.Rows), offset+mcpMaxRows)-offset, 0)
	switch {
	case table.Total == 0:
		b.WriteString("No page.\n")
	case shown == 0:
		fmt.Fprintf(&b, "%d pages; offset %d is past them.\n", table.Total, offset)
	default:
		fmt.Fprintf(&b, "Pages %d to %d of %d.", offset+1, offset+shown, table.Total)
		if offset+shown < table.Total {
			b.WriteString(" offset " + strconv.Itoa(offset+shown) + " for the next.")
		}
		b.WriteString("\n")
	}
	// What the agent was shown counts as read for its next write (T-38).
	if offset < len(table.Refs) {
		t.noteRead(refsOnly(table.Refs[offset:min(len(table.Refs), offset+shown)])...)
	}
	return text(t.wrap("page fields", b.String())), nil, nil
}

// pageOnlyReader reads only the pages of places, never a file: query_pages lists pages.
func (h *handler) pageOnlyReader(r *http.Request) datapage.Reader {
	read := h.dataReader(r, "en")
	return func(source string) (datapage.Rows, error) {
		if source != db.AllSpaces {
			if ref, err := parseRef(source); err == nil && ref.Address.Object != "" {
				user, _ := account.From(r.Context())
				if o, err := h.options.DB.Object(r.Context(), ref.Address.Object, user.ID); err != nil || o.Kind == db.KindFile {
					return datapage.Rows{}, errSource
				}
			}
		}
		return read(source)
	}
}

// refsOnly leaves out the empty addresses.
func refsOnly(list []string) []string {
	var out []string
	for _, s := range list {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
