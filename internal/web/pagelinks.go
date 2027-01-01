// SPDX-License-Identifier: MIT

package web

import (
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/document"
	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// pageLinks names what a page of the database links to, for its details (T-204): the objects and pages of the folder
// source by their titles, those of the database only as far as the viewer reads them, and the addresses elsewhere as
// they are written in its text, each once. An address of UnderDoc itself is never one elsewhere, so a link to a page
// the viewer may not read names nothing.
func (h *handler) pageLinks(r *http.Request, page string, blocks []db.Block) (internal, external []string) {
	ctx := r.Context()
	user, _ := account.From(ctx)
	internal, external = []string{}, []string{}
	add := func(list *[]string, item string) {
		if !slices.Contains(*list, item) {
			*list = append(*list, item)
		}
	}
	targets, err := h.options.DB.LinksFrom(ctx, page, user.ID)
	if err != nil {
		h.log.Error("links failed", slog.String("error", err.Error()))
	}
	for _, t := range targets {
		if h.kindOn(ctx, t.Kind) {
			add(&internal, t.Title)
		}
	}
	lib := h.library(ctx)
	// folder adds a page of the folder source, whatever the form of its ID; the objects of the database, which the
	// folder source does not hold, are named above.
	folder := func(docID string) {
		if d, ok := lib.Document(document.ID(docID)); ok {
			add(&internal, d.Title)
		}
	}
	for _, b := range blocks {
		// A data table is computed, and its links are not written in the page.
		if datapage.IsBlock(b.Body) {
			continue
		}
		// Wiki links and paths to files of the folder source.
		if rendered, err := lib.RenderMarkdown(b.Body); err == nil {
			for _, docID := range rendered.Links {
				folder(docID)
			}
		}
		for _, destination := range markdown.Destinations(b.Body) {
			u, err := url.Parse(destination)
			if err != nil {
				continue
			}
			web := u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "" && u.Host != ""
			if web && !strings.EqualFold(u.Host, r.Host) {
				add(&external, destination)
				continue
			}
			if rest, ok := strings.CutPrefix(u.Path, "/o/"); ok && (web || u.Scheme == "" && u.Host == "") {
				folder(rest)
			}
		}
	}
	return internal, external
}
