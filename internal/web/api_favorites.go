// SPDX-License-Identifier: MIT

package web

import (
	"net/http"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// The favorites of the account (T-219, docs/page-kinds.md#favorites). A person in the browser and a program with a key of
// theirs alike: a favorite is the account's own mark on what it may read, changes no content and gives no right.

type apiFavorite struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	Area  string `json:"area"`
}

// favorites are the favorites of the account of the request, never null.
func (h *handler) favorites(r *http.Request, viewer string) ([]apiFavorite, error) {
	marked, err := h.options.DB.Favorites(r.Context(), viewer, h.kindsOff(r.Context())...)
	if err != nil {
		return nil, err
	}
	out := []apiFavorite{}
	for _, f := range marked {
		out = append(out, apiFavorite{ID: f.ID, Title: f.Title, Kind: f.Kind, Area: f.Area})
	}
	return out, nil
}

func (h *handler) apiFavorites(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user, _ := account.From(r.Context())
	out, err := h.favorites(r, user.ID)
	if h.failed(w, err, "favorites") {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) apiAddFavorite(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.AddFavorite(r.Context(), user.ID, r.PathValue("id")), "favorite") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) apiRemoveFavorite(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.RemoveFavorite(r.Context(), user.ID, r.PathValue("id")), "favorite") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
