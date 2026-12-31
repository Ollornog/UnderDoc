// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The tools of the module Lists (T-153): read a list, and add or change its fields and rows, with the hint of AI as in
// the browser (T-129); move fields and put rows and fields into the trash of the list (T-185), which a person checks or
// takes back by restoring. Restoring and emptying the trash stay with a person, as in the API. A list in a reviewed place
// is refused, with no proposal (T-124): the proposals of reviewed places are for pages and files.

type readListIn struct {
	List   string `json:"list" jsonschema:"the list, underdoc:<id>"`
	Offset int    `json:"offset,omitempty" jsonschema:"the first row to show, for the next 20"`
}

type listFieldIn struct {
	Name    string   `json:"name" jsonschema:"the name of the field"`
	Type    string   `json:"type" jsonschema:"text, number, date, checkbox, select, multiselect, person or rating"`
	Choices flexList `json:"choices,omitempty" jsonschema:"the choices of a select or multiselect"`
}

type listFieldChangeIn struct {
	Field   string   `json:"field" jsonschema:"the ID of the field, as read_list names it"`
	Name    *string  `json:"name,omitempty" jsonschema:"the new name; left out, it stays"`
	Choices flexList `json:"choices,omitempty" jsonschema:"the new choices of a select or multiselect; left out, they stay"`
}

type listFieldMoveIn struct {
	Field string `json:"field" jsonschema:"the ID of the field, as read_list names it"`
	After string `json:"after,omitempty" jsonschema:"the ID of the field it goes after; left out, it goes first"`
}

type listRowIn struct {
	Values map[string]any `json:"values" jsonschema:"the values by the IDs of the fields"`
}

type listRowChangeIn struct {
	Row     string         `json:"row" jsonschema:"the ID of the row, as read_list names it"`
	Version int            `json:"version" jsonschema:"the version of the row you read"`
	Values  map[string]any `json:"values" jsonschema:"the values to change by the IDs of the fields; null takes one out; others stay"`
}

type changeListIn struct {
	List         string              `json:"list" jsonschema:"the list, underdoc:<id>"`
	AddFields    []listFieldIn       `json:"add_fields,omitempty" jsonschema:"fields to add, after the others"`
	ChangeFields []listFieldChangeIn `json:"change_fields,omitempty" jsonschema:"fields to rename or give other choices"`
	AddRows      []listRowIn         `json:"add_rows,omitempty" jsonschema:"rows to add, after the others"`
	ChangeRows   []listRowChangeIn   `json:"change_rows,omitempty" jsonschema:"rows to change, each against the version you read"`
	MoveFields   []listFieldMoveIn   `json:"move_fields,omitempty" jsonschema:"fields to put elsewhere in the order"`
	DeleteRows   []string            `json:"delete_rows,omitempty" jsonschema:"the IDs of rows to move to the trash of the list"`
	DeleteFields []string            `json:"delete_fields,omitempty" jsonschema:"the IDs of fields to move to the trash of the list, with their values"`
}

var changeListSchema = inputSchema[changeListIn]()

// mcpListRows is how many rows read_list shows at once.
const mcpListRows = 20

// mcpListChanges is how many changes one call of change_list makes.
const mcpListChanges = 50

// addListTools adds the tools of lists.
func (t *mcpTools) addListTools(server *mcp.Server, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{Name: "read_list", Annotations: readOnly,
		Description: "Read a list: its fields with their IDs and types, then up to 20 rows with their ID, version and values " +
			"by the IDs of the fields, and the hints of changes by agents nobody checked yet; offset for the next 20."}, t.readList)
	mcp.AddTool(server, &mcp.Tool{Name: "change_list", InputSchema: changeListSchema,
		Description: "Add, change, reorder or delete the fields and rows of a list you may edit, in this order: add_fields, " +
			"change_fields, move_fields, add_rows, change_rows, delete_rows, delete_fields; a row against the version you read. " +
			"What you change is marked as written by AI until a person checks it; what you delete goes to the trash of the " +
			"list, marked as deleted by AI, and a person restores it. Restoring and emptying the trash is for a person."}, t.changeList)
}

// listRef reads the address of a list.
func listRef(s string) (string, *mcp.CallToolResult) {
	ref, err := parseRef(s)
	if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" {
		return "", refusal("list: the address of a list, underdoc:<id>.")
	}
	return ref.Address.Object, nil
}

// readList answers the fields and a page of rows of a list, with the hints of AI. Reading it counts as reading the list.
func (t *mcpTools) readList(_ context.Context, _ *mcp.CallToolRequest, in readListIn) (*mcp.CallToolResult, any, error) {
	id, failed := listRef(in.List)
	if failed != nil {
		return failed, nil, nil
	}
	ctx, database, user := t.ctx(), t.h.options.DB, t.user()
	o, err := database.Object(ctx, id, user.ID)
	if err == nil && o.Kind != db.KindList {
		err = db.ErrNotFound
	}
	if err != nil {
		return t.failure(err, "read the list"), nil, nil
	}
	fields, err := database.ListFields(ctx, o.ID, user.ID)
	if err != nil {
		return t.failure(err, "read the list"), nil, nil
	}
	rows, total, err := database.ListRows(ctx, o.ID, user.ID, db.ListQuery{Offset: max(in.Offset, 0), Limit: mcpListRows})
	if err != nil {
		return t.failure(err, "read the list"), nil, nil
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	rowMarks, marked, err := database.ListRowMarks(ctx, o.ID, user.ID, ids)
	if err != nil {
		return t.failure(err, "read the list"), nil, nil
	}
	fieldMarks, err := database.ListFieldMarks(ctx, o.ID, user.ID)
	if err != nil {
		return t.failure(err, "read the list"), nil, nil
	}
	t.h.noteOpen(t.r, o)
	t.noteRead(o.ID)

	var b strings.Builder
	fmt.Fprintf(&b, "List %q %s: %d rows, %d of them with a change by agents nobody checked yet.\n", oneLine(o.Title, 80), uri(db.Address{Object: o.ID}), total, marked)
	var content strings.Builder
	content.WriteString("Fields:\n")
	for _, f := range fields {
		fmt.Fprintf(&content, "- %s %q %s", f.ID, f.Name, f.Type)
		if len(f.Choices) > 0 {
			choices, _ := json.Marshal(f.Choices)
			fmt.Fprintf(&content, " %s", choices)
		}
		if m, ok := fieldMarks[f.ID]; ok {
			content.WriteString(" " + fieldHint(m))
		}
		content.WriteString("\n")
	}
	fmt.Fprintf(&content, "Rows %d to %d:\n", min(max(in.Offset, 0)+1, total), max(in.Offset, 0)+len(rows))
	for _, r := range rows {
		values, _ := json.Marshal(r.Data)
		fmt.Fprintf(&content, "- %s version %d %s", r.ID, r.Version, values)
		if m, ok := rowMarks[r.ID]; ok {
			content.WriteString(" " + rowHint(m))
		}
		content.WriteString("\n")
	}
	b.WriteString(t.wrap("list", content.String()))
	if next := max(in.Offset, 0) + len(rows); next < total {
		fmt.Fprintf(&b, "More rows: read_list with offset %d.\n", next)
	}
	return text(clip(b.String())), nil, nil
}

// rowHint is the hint of AI of a row as read_list shows it.
func rowHint(m db.ListRowMark) string {
	what := "changed by AI"
	if m.Base == 0 {
		what = "added by AI"
	}
	if m.By != "" {
		what += " for " + oneLine(m.By, 60)
	}
	what += ", not checked yet"
	if m.Wider {
		what += ", " + widerMark
	}
	return "(" + what + ")"
}

// fieldHint is the hint of AI of a field as read_list shows it.
func fieldHint(m db.ListFieldMark) string {
	what := "changed by AI"
	if m.Made {
		what = "added by AI"
	}
	if m.By != "" {
		what += " for " + oneLine(m.By, 60)
	}
	what += ", not checked yet"
	if m.Wider {
		what += ", " + widerMark
	}
	return "(" + what + ")"
}

// rawValues turns the values an agent sends into those the database checks; null takes a value out.
func rawValues(values map[string]any) (map[string]json.RawMessage, error) {
	out := make(map[string]json.RawMessage, len(values))
	for k, v := range values {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out[k] = b
	}
	return out, nil
}

// changeList makes the changes of one call in order and stops at the first that cannot be: what came before it is
// saved, and the answer says how far it got.
func (t *mcpTools) changeList(_ context.Context, _ *mcp.CallToolRequest, in changeListIn) (*mcp.CallToolResult, any, error) {
	id, failed := listRef(in.List)
	if failed != nil {
		return failed, nil, nil
	}
	n := len(in.AddFields) + len(in.ChangeFields) + len(in.MoveFields) + len(in.AddRows) + len(in.ChangeRows) +
		len(in.DeleteRows) + len(in.DeleteFields)
	switch {
	case n == 0:
		return refusal("give add_fields, change_fields, move_fields, add_rows, change_rows, delete_rows or delete_fields."), nil, nil
	case n > mcpListChanges:
		return refusal(fmt.Sprintf("at most %d changes in one call.", mcpListChanges)), nil, nil
	}
	user := t.user()
	o, err := t.h.options.DB.Object(t.ctx(), id, user.ID)
	if err == nil && o.Kind != db.KindList {
		err = db.ErrNotFound
	}
	if err != nil {
		return t.failure(err, "change the list"), nil, nil
	}
	ctx, readers := t.beforeWrite(o.ID)
	database := t.h.options.DB
	var done []string
	stop := func(err error, what string) (*mcp.CallToolResult, any, error) {
		if len(done) > 0 {
			t.h.noteChange(t.r, o.ID, "list")
		}
		answer := t.failure(err, what)
		if len(done) > 0 {
			saved := "Saved before that: " + strings.Join(done, "; ") + ".\n"
			answer.Content = append([]mcp.Content{&mcp.TextContent{Text: saved}}, answer.Content...)
		}
		return answer, nil, nil
	}
	for _, f := range in.AddFields {
		made, err := database.AddListField(ctx, o.ID, user.ID, db.ListField{Name: f.Name, Type: f.Type, Choices: f.Choices})
		if err != nil {
			return stop(err, "add a field")
		}
		done = append(done, "field "+made.ID+" added")
	}
	for _, f := range in.ChangeFields {
		if _, err := database.ChangeListField(ctx, o.ID, f.Field, user.ID, f.Name, f.Choices); err != nil {
			return stop(err, "change a field")
		}
		done = append(done, "field "+f.Field+" changed")
	}
	for _, f := range in.MoveFields {
		if err := database.MoveListField(ctx, o.ID, f.Field, user.ID, f.After); err != nil {
			return stop(err, "move a field")
		}
		done = append(done, "field "+f.Field+" moved")
	}
	for _, r := range in.AddRows {
		values, err := rawValues(r.Values)
		if err != nil {
			return stop(fmt.Errorf("%w: %v", db.ErrList, err), "add a row")
		}
		row, err := database.AddListRow(ctx, o.ID, user.ID, values)
		if err != nil {
			return stop(err, "add a row")
		}
		done = append(done, fmt.Sprintf("row %s added, version %d", row.ID, row.Version))
	}
	for _, r := range in.ChangeRows {
		values, err := rawValues(r.Values)
		if err != nil {
			return stop(fmt.Errorf("%w: %v", db.ErrList, err), "change a row")
		}
		row, err := database.ChangeListRow(ctx, o.ID, r.Row, user.ID, r.Version, values)
		if err != nil {
			return stop(err, "change a row")
		}
		done = append(done, fmt.Sprintf("row %s changed, now version %d", row.ID, row.Version))
	}
	for _, r := range in.DeleteRows {
		if err := database.DeleteListRow(ctx, o.ID, r, user.ID); err != nil {
			return stop(err, "delete a row")
		}
		done = append(done, "row "+r+" moved to the trash")
	}
	for _, f := range in.DeleteFields {
		if err := database.DeleteListField(ctx, o.ID, f, user.ID); err != nil {
			return stop(err, "delete a field")
		}
		done = append(done, "field "+f+" moved to the trash")
	}
	t.h.noteChange(t.r, o.ID, "list")
	return text(withReaders("Saved: "+strings.Join(done, "; ")+". It is marked as written by AI until a person checks it.", readers)), nil, nil
}
