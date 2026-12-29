// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/bookmarks"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// The doors of the module Bookmarks (M-25, T-118, T-119, docs/bookmarks.md). A bookmark is made as any object of a
// module (POST /api/objects with the kind "bookmark") and renamed, tagged, moved, shared and deleted as any object; here
// are its address, the import of a file of a browser and the export for one. The rights are checked in the database
// (internal/db/bookmarks.go).

// bookmarkDoor is a route of the module Bookmarks.
type bookmarkDoor struct {
	pattern string
	handler http.HandlerFunc
}

// bookmarkDoors are all routes of bookmarks. The test of their rights goes through this list, so a door without a case
// fails it.
func (h *handler) bookmarkDoors() []bookmarkDoor {
	return []bookmarkDoor{
		{"GET /api/bookmarks/{id}", h.apiBookmark},
		{"PUT /api/bookmarks/{id}", h.apiEditBookmark},
		{"POST /api/objects/{id}/import-bookmarks", h.apiImportBookmarks},
		{"GET /api/objects/{id}/bookmarks", h.apiExportBookmarks},
	}
}

// bookmarkRoutes registers the doors of bookmarks with the routes of their module.
func (h *handler) bookmarkRoutes(route func(string, http.HandlerFunc)) {
	for _, d := range h.bookmarkDoors() {
		route(d.pattern, d.handler)
	}
}

type apiBookmark struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	URL   string   `json:"url"`
	Note  string   `json:"note"`
	Tags  []string `json:"tags"`
	Added string   `json:"added,omitempty"`
}

func bookmarkOut(b db.Bookmark) apiBookmark {
	out := apiBookmark{ID: b.ID, Title: b.Title, URL: b.URL, Note: b.Note, Tags: b.Tags}
	if out.Tags == nil {
		out.Tags = []string{}
	}
	if !b.Added.IsZero() {
		out.Added = stamp(b.Added)
	}
	return out
}

// bookmarkFailed answers the refusals of bookmarks, then everything else as failed does.
func (h *handler) bookmarkFailed(w http.ResponseWriter, err error) bool {
	if errors.Is(err, db.ErrBookmarkURL) || errors.Is(err, db.ErrBookmarkNote) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return true
	}
	return h.failed(w, err, "bookmark")
}

// apiBookmark shows a bookmark the person may read (GET /api/bookmarks/{id}).
func (h *handler) apiBookmark(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bookmarks need the database"})
		return
	}
	user, _ := account.From(r.Context())
	b, err := h.options.DB.BookmarkOf(r.Context(), r.PathValue("id"), user.ID)
	if h.bookmarkFailed(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, bookmarkOut(b))
}

// apiEditBookmark sets the address and the description of a bookmark the person may change (PUT /api/bookmarks/{id},
// {"url":…,"note":…}).
func (h *handler) apiEditBookmark(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL  string `json:"url"`
		Note string `json:"note"`
	}
	user, ok := h.change(w, r, 16<<10, &in)
	if !ok {
		return
	}
	b, err := h.options.DB.EditBookmark(r.Context(), r.PathValue("id"), user.ID, in.URL, in.Note)
	if h.bookmarkFailed(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, bookmarkOut(b))
}

// apiImportBookmarks makes a folder under an object from a file of a browser (POST /api/objects/{id}/import-bookmarks,
// the form fields file and title). It is refused as every import into a place is: to agents, before the file is read
// where the person may not create, and to whoever has no account (a visitor of a share link).
func (h *handler) apiImportBookmarks(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if user.ID == "" {
		h.failed(w, db.ErrNotFound, "import")
		return
	}
	if user.Agent() {
		h.failed(w, db.ErrAgent, "import")
		return
	}
	into := r.PathValue("id")
	if _, err := h.options.DB.MayImportInto(r.Context(), into, user.ID); h.failed(w, err, "import") {
		return
	}
	refuse := func(status int, format string, args ...any) {
		writeJSON(w, status, map[string]string{"error": fmt.Sprintf(format, args...)})
	}
	r.Body = http.MaxBytesReader(w, r.Body, bookmarks.MaxFileBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		refuse(http.StatusBadRequest, "send the file of the browser as the form field file, at most %d MiB", bookmarks.MaxFileBytes>>20)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f, _, err := r.FormFile("file")
	if err != nil {
		refuse(http.StatusBadRequest, "send the file of the browser as the form field file")
		return
	}
	defer func() { _ = f.Close() }()
	nodes, skipped, err := bookmarks.Read(f)
	var limit *bookmarks.LimitError
	switch {
	case errors.As(err, &limit), errors.Is(err, bookmarks.ErrNotBookmarks):
		refuse(http.StatusUnprocessableEntity, "%s: nothing was imported", err.Error())
		return
	case err != nil:
		refuse(http.StatusBadRequest, "the file could not be read: nothing was imported")
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = "Bookmarks " + time.Now().Format("2006-01-02")
	}
	done, err := h.options.DB.ImportBookmarks(r.Context(), user.ID, into, title, nodes)
	if h.bookmarkFailed(w, err) {
		return
	}
	h.noteMade(r, done.Top.ID)
	left := make([]string, 0, len(skipped))
	for _, s := range skipped {
		left = append(left, s.Title+": "+s.Reason)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"node": apiNode{ID: done.Top.ID, Title: done.Top.Title, Kind: done.Top.Kind, Kids: []apiNode{}},
		"folders": done.Folders, "bookmarks": done.Bookmarks, "known": done.Known, "refused": done.Refused, "skipped": left})
}

// apiExportBookmarks writes the bookmarks below an object the person reads as a file browsers import (GET
// /api/objects/{id}/bookmarks): its folders as folders, everything else that is no bookmark left out.
func (h *handler) apiExportBookmarks(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "bookmarks need the database"})
		return
	}
	user, _ := account.From(r.Context())
	tree, err := h.options.DB.Subtree(r.Context(), r.PathValue("id"), user.ID)
	if h.failed(w, err, "export") {
		return
	}
	var ids []string
	var collect func(n *db.Node)
	collect = func(n *db.Node) {
		if n.Kind == db.KindBookmark {
			ids = append(ids, n.ID)
		}
		for _, k := range n.Kids {
			collect(k)
		}
	}
	collect(tree)
	found, err := h.options.DB.BookmarksIn(r.Context(), user.ID, ids)
	if h.failed(w, err, "export") {
		return
	}
	var convert func(kids []*db.Node) []bookmarks.Node
	convert = func(kids []*db.Node) []bookmarks.Node {
		var out []bookmarks.Node
		for _, k := range kids {
			// found holds only bookmarks with an address: one without is left out, as a folder without one is.
			if b, ok := found[k.ID]; ok {
				out = append(out, bookmarks.Node{Title: k.Title, URL: b.URL, Description: b.Note, Tags: k.Tags, Added: b.Added})
				continue
			}
			if inside := convert(k.Kids); len(inside) > 0 {
				out = append(out, bookmarks.Node{Title: k.Title, Children: inside})
			}
		}
		return out
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="bookmarks.html"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// A file to save, never a page of this origin: opened in the browser, it runs nothing and reaches nothing.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	_ = bookmarks.Write(w, tree.Title, convert(tree.Kids))
}
