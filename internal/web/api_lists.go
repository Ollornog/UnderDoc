// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// The API of native lists (T-107, ADR-27, docs/lists.md): the doors of the module Lists. A list is made as any object of
// a module (POST /api/objects with the kind "list") and renamed, moved and deleted as any object; here are its fields,
// its rows and their history. The rights are checked in the database (internal/db/lists.go).

// listDoor is a route of the module Lists.
type listDoor struct {
	pattern string
	handler http.HandlerFunc
}

// listDoors are all routes of lists. The test of their rights goes through this list, so a door without a case fails it.
func (h *handler) listDoors() []listDoor {
	return []listDoor{
		{"GET /api/lists/{id}", h.apiList},
		{"POST /api/lists/{id}/fields", h.apiAddListField},
		{"PATCH /api/lists/{id}/fields/{field}", h.apiChangeListField},
		{"DELETE /api/lists/{id}/fields/{field}", h.apiDeleteListField},
		{"POST /api/lists/{id}/fields/{field}/move", h.apiMoveListField},
		{"POST /api/lists/{id}/rows", h.apiAddListRow},
		{"PATCH /api/lists/{id}/rows/{row}", h.apiChangeListRow},
		{"DELETE /api/lists/{id}/rows/{row}", h.apiDeleteListRow},
		{"GET /api/lists/{id}/rows/{row}/history", h.apiListRowHistory},
		{"POST /api/lists/{id}/rows/{row}/check", h.apiListReview(db.LogChecked, (*db.DB).CheckListRow, "row")},
		{"POST /api/lists/{id}/rows/{row}/takeback", h.apiListReview(db.LogTakenBack, (*db.DB).TakeBackListRow, "row")},
		{"POST /api/lists/{id}/fields/{field}/check", h.apiListReview(db.LogChecked, (*db.DB).CheckListField, "field")},
		{"POST /api/lists/{id}/fields/{field}/takeback", h.apiListReview(db.LogTakenBack, (*db.DB).TakeBackListField, "field")},
		{"GET /api/lists/{id}/trash", h.apiListTrash},
		{"POST /api/lists/{id}/trash/rows/{row}/restore", h.apiRestoreListRow},
		{"POST /api/lists/{id}/trash/fields/{field}/restore", h.apiRestoreListField},
		{"POST /api/lists/{id}/trash/rows/{row}/check", h.apiCheckListTrash((*db.DB).CheckListTrashRow, "row")},
		{"POST /api/lists/{id}/trash/fields/{field}/check", h.apiCheckListTrash((*db.DB).CheckListTrashField, "field")},
		{"POST /api/lists/{id}/trash/empty", h.apiEmptyListTrash},
	}
}

// listRoutes registers the doors of lists with the routes of their module.
func (h *handler) listRoutes(route func(string, http.HandlerFunc)) {
	for _, d := range h.listDoors() {
		route(d.pattern, d.handler)
	}
}

type apiListRow struct {
	ID        string         `json:"id"`
	Version   int            `json:"version"`
	Values    map[string]any `json:"values"`
	CreatedBy string         `json:"createdBy"`
	Created   time.Time      `json:"created"`
	ChangedBy string         `json:"changedBy"`
	Changed   time.Time      `json:"changed"`
	// AI is the open change of agents of the row (T-129), when there is one.
	AI *apiListMark `json:"ai,omitempty"`
}

// apiListMark is the hint of AI on a row or a field (T-129): the version a check or a taking back names, whom the agent
// worked for, when, whether an agent made it, and what stood before as far as the reader may see it.
type apiListMark struct {
	Version int            `json:"version"`
	By      string         `json:"by"`
	At      string         `json:"at"`
	Added   bool           `json:"added"`
	Wider   bool           `json:"wider,omitempty"`
	Before  map[string]any `json:"before,omitempty"`
	Name    string         `json:"name,omitempty"`
	Choices []string       `json:"choices,omitempty"`
}

// apiListField is a field of a list with its hint of AI.
type apiListField struct {
	db.ListField
	AI *apiListMark `json:"ai,omitempty"`
}

func listRow(r db.ListRow) apiListRow {
	return apiListRow{ID: r.ID, Version: r.Version, Values: r.Data, CreatedBy: r.CreatedBy, Created: r.Created, ChangedBy: r.ChangedBy, Changed: r.Changed}
}

type apiListVersion struct {
	Version int            `json:"version"`
	Values  map[string]any `json:"values"`
	Author  string         `json:"author"`
	At      time.Time      `json:"at"`
	Agent   bool           `json:"agent"`
}

// listReader prepares a door that only reads: it needs the database, and the reading is logged as opening the list.
func (h *handler) listReader(w http.ResponseWriter, r *http.Request) (account.User, db.Object, bool) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "lists need the database"})
		return account.User{}, db.Object{}, false
	}
	user, _ := account.From(r.Context())
	o, err := h.options.DB.Object(r.Context(), r.PathValue("id"), user.ID)
	if h.failed(w, err, "list") {
		return account.User{}, db.Object{}, false
	}
	return user, o, true
}

// listQuery reads the query of a request for rows: offset, limit, sort (a field), desc, and filter=<field>:<value>, once
// for each filter.
func listQuery(r *http.Request) (db.ListQuery, error) {
	in := r.URL.Query()
	q := db.ListQuery{Limit: db.MaxListPage, Sort: in.Get("sort"), Desc: in.Get("desc") == "1"}
	q.Offset, _ = strconv.Atoi(in.Get("offset"))
	if limit, err := strconv.Atoi(in.Get("limit")); err == nil {
		q.Limit = limit
	}
	for _, f := range in["filter"] {
		field, value, ok := strings.Cut(f, ":")
		if !ok {
			return q, fmt.Errorf("%w: a filter is <field>:<value>", db.ErrList)
		}
		q.Filters = append(q.Filters, db.ListFilter{Field: field, Value: value})
	}
	return q, nil
}

// apiList returns the fields of a list and a page of its rows (listQuery, at most 500), how many rows its filters let
// through, whether the reader may change the list, and the hints of AI (T-129): on each row and field an agent changed
// and nobody checked, how many rows of the list have one, and whether the reader may check them (a person in the
// browser who may change the list).
func (h *handler) apiList(w http.ResponseWriter, r *http.Request) {
	user, o, ok := h.listReader(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	fields, err := h.options.DB.ListFields(ctx, o.ID, user.ID)
	if h.failed(w, err, "list") {
		return
	}
	query, err := listQuery(r)
	if h.failed(w, err, "list") {
		return
	}
	rows, total, err := h.options.DB.ListRows(ctx, o.ID, user.ID, query)
	if h.failed(w, err, "list") {
		return
	}
	// May asks as the request does: an agent writes where its person may and the space lets agents in.
	write, err := h.options.DB.May(ctx, o.ID, user.ID, db.ActWrite)
	if h.failed(w, err, "list") {
		return
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	rowMarks, marked, err := h.options.DB.ListRowMarks(ctx, o.ID, user.ID, ids)
	if h.failed(w, err, "list") {
		return
	}
	fieldMarks, err := h.options.DB.ListFieldMarks(ctx, o.ID, user.ID)
	if h.failed(w, err, "list") {
		return
	}
	out := make([]apiListRow, len(rows))
	for i, row := range rows {
		out[i] = listRow(row)
		if m, ok := rowMarks[row.ID]; ok {
			out[i].AI = &apiListMark{Version: m.Head, By: m.By, At: stamp(m.At), Added: m.Base == 0, Wider: m.Wider, Before: m.Before}
		}
	}
	withMarks := make([]apiListField, len(fields))
	for i, f := range fields {
		withMarks[i] = apiListField{ListField: f}
		if m, ok := fieldMarks[f.ID]; ok {
			withMarks[i].AI = &apiListMark{Version: m.Head, By: m.By, At: stamp(m.At), Added: m.Made, Wider: m.Wider, Name: m.Name, Choices: m.Choices}
		}
	}
	trashed, trashedByAI, err := h.options.DB.CountListTrash(ctx, o.ID, user.ID)
	if h.failed(w, err, "list") {
		return
	}
	h.noteOpen(r, o)
	writeJSON(w, http.StatusOK, map[string]any{"id": o.ID, "title": o.Title, "fields": withMarks, "rows": out, "total": total,
		// Checking is for whoever may change the list, also where only agents write (T-187).
		"canWrite": write, "canCheck": !user.Agent() && (write || h.options.DB.MayReview(ctx, o, user.ID)), "marked": marked, "trash": trashed,
		"trashByAI": trashedByAI})
}

// apiListReview checks or takes back the open change of agents of a row or a field ({"version": n}, the one the person
// saw), and logs it as a check or a taking back of a page is logged.
func (h *handler) apiListReview(action string, do func(*db.DB, context.Context, string, string, string, int) error, item string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Version int `json:"version"`
		}
		user, ok := h.change(w, r, 1<<10, &in)
		if !ok {
			return
		}
		if h.failed(w, do(h.options.DB, r.Context(), r.PathValue("id"), r.PathValue(item), user.ID, in.Version), action) {
			return
		}
		if private, err := h.options.DB.Private(r.Context(), r.PathValue("id")); err == nil && !private {
			h.note(r, action, r.PathValue("id"), item+" "+r.PathValue(item)+" version "+strconv.Itoa(in.Version))
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type apiTrashedRow struct {
	apiListRow
	DeletedBy string    `json:"deletedBy"`
	DeletedAt time.Time `json:"deletedAt"`
	Marked    bool      `json:"marked,omitempty"`
	ByAI      bool      `json:"byAI,omitempty"`
}

type apiTrashedField struct {
	db.ListField
	DeletedBy string    `json:"deletedBy"`
	DeletedAt time.Time `json:"deletedAt"`
	Marked    bool      `json:"marked,omitempty"`
	ByAI      bool      `json:"byAI,omitempty"`
}

// apiListTrash returns the trash of a list (T-184): the rows from offset on, at most 500, how many there are, the fields,
// how many days they stay, whether the reader may empty it, and the moment of this reading, which emptying names.
func (h *handler) apiListTrash(w http.ResponseWriter, r *http.Request) {
	user, o, ok := h.listReader(w, r)
	if !ok {
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	trash, err := h.options.DB.ReadListTrash(r.Context(), o.ID, user.ID, offset)
	if h.failed(w, err, "trash of a list") {
		return
	}
	empty, err := h.options.DB.May(r.Context(), o.ID, user.ID, db.ActDelete)
	if h.failed(w, err, "trash of a list") {
		return
	}
	rows := make([]apiTrashedRow, len(trash.Rows))
	for i, row := range trash.Rows {
		rows[i] = apiTrashedRow{apiListRow: listRow(row.ListRow), DeletedBy: row.DeletedBy, DeletedAt: row.DeletedAt, Marked: row.Marked, ByAI: row.ByAI}
	}
	fields := make([]apiTrashedField, len(trash.Fields))
	for i, f := range trash.Fields {
		fields[i] = apiTrashedField{ListField: f.ListField, DeletedBy: f.DeletedBy, DeletedAt: f.DeletedAt, Marked: f.Marked, ByAI: f.ByAI}
	}
	h.noteOpen(r, o)
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "rowCount": trash.RowCount, "byAI": trash.ByAI, "fields": fields,
		"days": h.options.DB.ListTrashDays(), "canEmpty": empty && !user.Agent(), "now": trash.Now})
}

func (h *handler) apiRestoreListRow(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.RestoreListRow(r.Context(), r.PathValue("id"), r.PathValue("row"), user.ID), "restore a row") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) apiRestoreListField(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.RestoreListField(r.Context(), r.PathValue("id"), r.PathValue("field"), user.ID), "restore a field") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiCheckListTrash marks the deletion of a row or a field by an agent as checked (T-185): the hint goes, it stays in the
// trash. It is logged as a check.
func (h *handler) apiCheckListTrash(do func(*db.DB, context.Context, string, string, string) error, item string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := h.change(w, r, 0, nil)
		if !ok {
			return
		}
		if h.failed(w, do(h.options.DB, r.Context(), r.PathValue("id"), r.PathValue(item), user.ID), "check a deletion") {
			return
		}
		if private, err := h.options.DB.Private(r.Context(), r.PathValue("id")); err == nil && !private {
			h.note(r, db.LogChecked, r.PathValue("id"), "deleted "+item+" "+r.PathValue(item))
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiEmptyListTrash takes away for good what lay in the trash of a list at the moment of the reading the person saw
// ({"before": <now of GET …/trash>}).
func (h *handler) apiEmptyListTrash(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Before time.Time `json:"before"`
	}
	user, ok := h.change(w, r, 1<<10, &in)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.EmptyListTrash(r.Context(), r.PathValue("id"), user.ID, in.Before), "empty the trash of a list") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiListRowHistory returns the versions of a row, the newest first.
func (h *handler) apiListRowHistory(w http.ResponseWriter, r *http.Request) {
	user, o, ok := h.listReader(w, r)
	if !ok {
		return
	}
	versions, err := h.options.DB.ListRowHistory(r.Context(), o.ID, r.PathValue("row"), user.ID)
	if h.failed(w, err, "history of a row") {
		return
	}
	out := make([]apiListVersion, len(versions))
	for i, v := range versions {
		out[i] = apiListVersion{Version: v.Version, Values: v.Data, Author: v.Author, At: v.At, Agent: v.Agent}
	}
	h.noteOpen(r, o)
	writeJSON(w, http.StatusOK, map[string]any{"versions": out})
}

func (h *handler) apiAddListField(w http.ResponseWriter, r *http.Request) {
	var in db.ListField
	user, ok := h.change(w, r, 64<<10, &in)
	if !ok {
		return
	}
	made, err := h.options.DB.AddListField(r.Context(), r.PathValue("id"), user.ID, in)
	if h.failed(w, err, "add a field") {
		return
	}
	writeJSON(w, http.StatusCreated, made)
}

// apiChangeListField gives a field a new name or new choices; what is left out stays.
func (h *handler) apiChangeListField(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name    *string  `json:"name"`
		Choices []string `json:"choices"`
	}
	user, ok := h.change(w, r, 64<<10, &in)
	if !ok {
		return
	}
	changed, err := h.options.DB.ChangeListField(r.Context(), r.PathValue("id"), r.PathValue("field"), user.ID, in.Name, in.Choices)
	if h.failed(w, err, "change a field") {
		return
	}
	writeJSON(w, http.StatusOK, changed)
}

func (h *handler) apiDeleteListField(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.DeleteListField(r.Context(), r.PathValue("id"), r.PathValue("field"), user.ID), "delete a field") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiMoveListField puts a field after another ({"after": "<field>"}), or first ({"after": ""}).
func (h *handler) apiMoveListField(w http.ResponseWriter, r *http.Request) {
	var in struct {
		After string `json:"after"`
	}
	user, ok := h.change(w, r, 1<<10, &in)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.MoveListField(r.Context(), r.PathValue("id"), r.PathValue("field"), user.ID, in.After), "move a field") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) apiAddListRow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Values map[string]json.RawMessage `json:"values"`
	}
	user, ok := h.change(w, r, 1<<20, &in)
	if !ok {
		return
	}
	made, err := h.options.DB.AddListRow(r.Context(), r.PathValue("id"), user.ID, in.Values)
	if h.failed(w, err, "add a row") {
		return
	}
	writeJSON(w, http.StatusCreated, listRow(made))
}

// apiChangeListRow changes the values named; version is the one the change was made against, and null takes a value
// out.
func (h *handler) apiChangeListRow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int                        `json:"version"`
		Values  map[string]json.RawMessage `json:"values"`
	}
	user, ok := h.change(w, r, 1<<20, &in)
	if !ok {
		return
	}
	changed, err := h.options.DB.ChangeListRow(r.Context(), r.PathValue("id"), r.PathValue("row"), user.ID, in.Version, in.Values)
	if h.failed(w, err, "change a row") {
		return
	}
	writeJSON(w, http.StatusOK, listRow(changed))
}

func (h *handler) apiDeleteListRow(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.DeleteListRow(r.Context(), r.PathValue("id"), r.PathValue("row"), user.ID), "delete a row") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
