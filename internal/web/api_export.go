// SPDX-License-Identifier: MIT

package web

import (
	"archive/zip"
	"bytes"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/transfer"
)

// apiExport answers a collection, folder or page as a zip of normal files, written as `underdoc export` writes them,
// with only what the viewer sees (docs/export.md); ?format=markdown writes plain Markdown with pictures, embedded parts
// and frozen data instead (export_markdown.go). The zip is made in memory first, so a failure is still an error.
func (h *handler) apiExport(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	format := r.URL.Query().Get("format")
	if format != "" && format != "markdown" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "format is markdown, or none for the files of UnderDoc"})
		return
	}
	user, _ := account.From(r.Context())
	tree, err := h.options.DB.Subtree(r.Context(), r.PathValue("id"), user.ID)
	if err == nil && db.IsDivider(tree.Kind) {
		err = db.ErrNotFound
	}
	if err == nil && !db.IsCoreKind(tree.Kind) {
		// An object of a module is no file of its own (ADR-38).
		err = db.ErrPlace
	}
	if h.failed(w, err, "export") {
		return
	}
	// The zip holds normal files: the objects of the kinds of modules have none, so they are left out and named in a
	// note the import passes over (ADR-38). Only the backup of the instance carries them (underdoc export).
	left := leaveOutModules(tree, "")
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	now := time.Now()
	if len(left) > 0 {
		f, err := archive.CreateHeader(&zip.FileHeader{Name: LeftOutNote, Method: zip.Deflate, Modified: now})
		if err == nil {
			_, err = f.Write([]byte("Left out, as objects of modules have no files of their own:\n" + strings.Join(left, "\n") + "\n"))
		}
		if h.failed(w, err, "export") {
			return
		}
	}
	put := func(name string, data []byte) error {
		f, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}
	if format == "markdown" {
		err = h.readableExport(r, tree, put)
	} else {
		_, err = transfer.Write(transfer.Tree{Shared: []*db.Node{tree}}, put)
	}
	if errors.Is(err, errExportTooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": err.Error()})
		return
	}
	if err == nil {
		err = archive.Close()
	}
	if h.failed(w, err, "export") {
		return
	}
	name := strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, tree.Title) + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	_, _ = w.Write(buf.Bytes())
}

// LeftOutNote names, in the zip of the web, what it leaves out; the import passes over it, as it does every name with a
// dot in front.
const LeftOutNote = ".left-out.txt"

// leaveOutModules takes the objects of the kinds of modules out of a tree and returns their names with their place.
func leaveOutModules(n *db.Node, at string) []string {
	var left []string
	kept := n.Kids[:0]
	for _, k := range n.Kids {
		place := k.Title
		if at != "" {
			place = at + " › " + k.Title
		}
		if !db.IsCoreKind(k.Kind) {
			left = append(left, place+" ("+k.Kind+")")
			continue
		}
		left = append(left, leaveOutModules(k, place)...)
		kept = append(kept, k)
	}
	n.Kids = kept
	return left
}
