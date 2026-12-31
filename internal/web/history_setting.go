// SPDX-License-Identifier: MIT

package web

import (
	"log/slog"
	"net/http"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The administrators of a tenant set whether a later reader gets the old versions (T-67): an account that begins to
// read through an entry for the whole tenant or through a link, with nobody asked at that moment. A choice kept on the
// entry or the link holds instead. Each change is logged with what it was before.

type historyView struct {
	Version string
	Title   string
	Tenant  string
	Error   string
	Notice  string
	Setting db.HistorySetting
}

func (h *handler) historyPage(w http.ResponseWriter, r *http.Request, status int, notice string) {
	s, err := h.options.DB.HistorySettingOf(r.Context())
	if err != nil {
		h.failedPage(w, err, "the history for later readers")
		return
	}
	h.page(w, r, status, "admin-history", historyView{Version: h.assetVersion, Title: "Old versions for later readers",
		Tenant: h.tenantName(r.Context()), Notice: notice, Setting: s})
}

// adminHistory shows the setting to the administrators of the tenant.
func (h *handler) adminHistory(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) {
		return
	}
	h.historyPage(w, r, http.StatusOK, "")
}

// saveHistory sets it; the database logs a change.
func (h *handler) saveHistory(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) || !h.formOK(w, r) {
		return
	}
	on := r.PostForm.Get("later_readers") == "on"
	if err := h.options.DB.SetHistorySetting(r.Context(), h.actor(r), on); err != nil {
		h.failedPage(w, err, "the history for later readers")
		return
	}
	h.log.Info("history for later readers set", slog.String("by", h.me(r).Login), slog.Bool("on", on))
	h.historyPage(w, r, http.StatusOK, "Saved. It holds for whoever begins to read from now on; nobody who reads already gains or loses anything.")
}
