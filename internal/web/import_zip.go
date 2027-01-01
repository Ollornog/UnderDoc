// SPDX-License-Identifier: MIT

package web

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/transfer"
)

// zipUpload is the largest zip the web takes (T-111); what it unpacks to has its own limits (transfer.ZipLimits).
const zipUpload = 100 << 20

// apiImportZip makes a folder of pages under an object from a zip of folders of Markdown files (POST
// /api/objects/{id}/import-zip, docs/export.md). The form fields: file, title, and plain=1 to take values that look like
// passwords typed as text as text.
func (h *handler) apiImportZip(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if user.Agent() {
		h.failed(w, db.ErrAgent, "import")
		return
	}
	// A place the person cannot see or create in is refused before a byte of the file is read.
	into := r.PathValue("id")
	if _, err := h.options.DB.MayImportInto(r.Context(), into, user.ID); h.failed(w, err, "import") {
		return
	}
	refuse := func(status int, format string, args ...any) {
		writeJSON(w, status, map[string]string{"error": fmt.Sprintf(format, args...)})
	}
	r.Body = http.MaxBytesReader(w, r.Body, zipUpload+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		refuse(http.StatusBadRequest, "send the zip as the form field file, at most %d MiB", zipUpload>>20)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f, head, err := r.FormFile("file")
	if err != nil {
		refuse(http.StatusBadRequest, "send the zip as the form field file")
		return
	}
	defer func() { _ = f.Close() }()
	if head.Size > zipUpload {
		refuse(http.StatusBadRequest, "the zip is larger than %d MiB", zipUpload>>20)
		return
	}
	z, err := transfer.ReadZip(f, head.Size, transfer.DefaultZipLimits)
	if errors.Is(err, transfer.ErrZip) {
		refuse(http.StatusUnprocessableEntity, "%s", err.Error())
		return
	}
	if h.failed(w, err, "import") {
		return
	}
	if typed := z.Typed(); len(typed) > 0 && r.FormValue("plain") != "1" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "this looks like a password typed as text (" + strings.Join(typed, "; ") +
			"): nothing was imported. Keep such values as passwords of a page, or import them as text only if none of them is a password (plain=1).",
			"plain": typed})
		return
	}
	tenantID := h.tenant(r)
	if z.HasPictures() {
		// Pictures of pages are attachments, which only an instance that takes files has.
		if h.options.Store == nil || !h.moduleOn(r.Context(), module.Files) {
			refuse(http.StatusUnprocessableEntity, "the zip holds pictures, and this instance takes no files: nothing was imported")
			return
		}
		if err := z.Store(func(picture io.Reader) (string, int64, error) {
			return h.options.Store.Put(tenantID, picture, transfer.DefaultZipLimits.Bytes)
		}); h.failed(w, err, "import") {
			return
		}
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = z.Title
	}
	if title == "" {
		title = strings.TrimSuffix(path.Base(head.Filename), path.Ext(head.Filename))
	}
	done, err := h.options.DB.ImportAll(r.Context(), "", db.ImportSet{
		Tops: []db.Top{{Title: title, Node: z.Root}}, Into: into, Viewer: user.ID,
		Have: func(sha string) bool { return h.options.Store != nil && h.options.Store.Has(tenantID, sha) },
	})
	if h.filesFailed(w, err, "import") {
		return
	}
	h.noteMade(r, done.Top.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"node":     h.databaseNode(r, done.Top),
		"objects":  done.Objects,
		"pictures": done.Pictures,
		"warnings": append(append(append([]string{}, z.Warnings...), done.Skipped...), done.Warnings...),
	})
}

// apiImportHTML makes a page under an object of one HTML file (POST /api/objects/{id}/import-html, T-208,
// docs/export.md), read as a page of a zip is: its structure kept, what runs, styles or loads left out. The form fields:
// file, title, and plain=1 to take values that look like passwords typed as text as text. The page has the rights of its
// place.
func (h *handler) apiImportHTML(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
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
	r.Body = http.MaxBytesReader(w, r.Body, transfer.MaxPageBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		refuse(http.StatusBadRequest, "send the HTML file as the form field file, at most %d MiB", transfer.MaxPageBytes>>20)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f, head, err := r.FormFile("file")
	if err != nil {
		refuse(http.StatusBadRequest, "send the HTML file as the form field file")
		return
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, transfer.MaxPageBytes+1))
	if err != nil || len(content) > transfer.MaxPageBytes {
		refuse(http.StatusBadRequest, "the HTML file is larger than %d MiB", transfer.MaxPageBytes>>20)
		return
	}
	if !transfer.IsHTML(head.Filename) {
		refuse(http.StatusBadRequest, "this is no HTML file: its name ends in .html or .htm")
		return
	}
	page := transfer.ReadHTMLPage(content, path.Base(head.Filename))
	if page.Typed() && r.FormValue("plain") != "1" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "this looks like a password typed as text (" + path.Base(head.Filename) +
			"): nothing was imported. Keep such values as passwords of a page, or import them as text only if none of them is a password (plain=1).",
			"plain": []string{path.Base(head.Filename)}})
		return
	}
	title := cmp.Or(strings.TrimSpace(r.FormValue("title")), page.Title)
	made, _, err := h.options.DB.CreatePageWithSecrets(r.Context(), user, title, into, "", page.Blocks, nil)
	if h.failed(w, err, "import") {
		return
	}
	h.noteMade(r, made.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"node":     h.databaseNode(r, made),
		"objects":  1,
		"pictures": 0,
		"warnings": append([]string{}, page.Warnings...),
	})
}
