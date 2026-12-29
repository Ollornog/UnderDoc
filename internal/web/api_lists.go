// SPDX-License-Identifier: MIT

package web

import (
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
		{"POST /api/lists/{id}/rows", h.apiAddListRow},
		{"PATCH /api/lists/{id}/rows/{row}", h.apiChangeListRow},
		{"DELETE /api/lists/{id}/rows/{row}", h.apiDeleteListRow},
		{"GET /api/lists/{id}/rows/{row}/history", h.apiListRowHistory},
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
}

func listRow(r db.ListRow) apiListRow {
	return apiListRow{ID: r.ID, Version: r.Version, Values: r.Data, CreatedBy: r.CreatedBy, Created: r.Created, ChangedBy: r.ChangedBy, Changed: r.Changed}
}

type apiListVersion struct {
	Version int            `json:"version"`
	Values  map[string]any `json:"values"`
	Author  string         `json:"author"`
	At      time.Time      `json:"at"`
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
// through and whether the reader may change the list.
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
	// May asks as the request does: an agent changes no list.
	write, err := h.options.DB.May(ctx, o.ID, user.ID, db.ActWrite)
	if h.failed(w, err, "list") {
		return
	}
	out := make([]apiListRow, len(rows))
	for i, row := range rows {
		out[i] = listRow(row)
	}
	h.noteOpen(r, o)
	writeJSON(w, http.StatusOK, map[string]any{"id": o.ID, "title": o.Title, "fields": fields, "rows": out, "total": total,
		"canWrite": write && !user.Agent()})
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
		out[i] = apiListVersion{Version: v.Version, Values: v.Data, Author: v.Author, At: v.At}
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
