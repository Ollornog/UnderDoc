// SPDX-License-Identifier: MIT

package web

import (
	"net/http"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// What the account viewed recently (T-220). For the person in their browser session alone; a key of an agent is refused.
// The object comes in the body, never in the address: the log of the requests keeps addresses.

type apiRecents struct {
	Off     bool          `json:"off"`
	Entries []apiFavorite `json:"entries"`
}

func (h *handler) apiRecents(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user, _ := account.From(r.Context())
	list, off, err := h.options.DB.Recents(r.Context(), user.ID, h.kindsOff(r.Context())...)
	if h.failed(w, err, "recents") {
		return
	}
	out := apiRecents{Off: off, Entries: []apiFavorite{}}
	for _, f := range list {
		out.Entries = append(out.Entries, apiFavorite{ID: f.ID, Title: f.Title, Kind: f.Kind, Area: f.Area})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) apiViewed(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	user, ok := h.change(w, r, 1<<10, &body)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.Viewed(r.Context(), user.ID, body.ID), "recents") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) apiSwitchRecents(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Off bool `json:"off"`
	}
	user, ok := h.change(w, r, 1<<10, &body)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.SwitchRecents(r.Context(), user.ID, body.Off), "recents") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) apiClearRecents(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.ClearRecents(r.Context(), user.ID), "recents") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
