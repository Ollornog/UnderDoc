// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/feeds"
)

// The doors of the module News (M-26, T-120, ADR-40, docs/news.md): the feeds a person subscribes to, each their own,
// and their entries. The server fetches them on a schedule (feeds.Job), never because of a request.

// newsDoor is a route of the module News.
type newsDoor struct {
	pattern string
	handler http.HandlerFunc
}

// newsDoors are all routes of feeds. The test of their rights goes through this list, so a door without a case fails it.
func (h *handler) newsDoors() []newsDoor {
	return []newsDoor{
		{"GET /api/feeds", h.apiFeeds},
		{"POST /api/feeds", h.apiSubscribe},
		{"DELETE /api/feeds/{feed}", h.apiUnsubscribe},
		{"GET /api/feeds/{feed}/entries", h.apiFeedEntries},
		{"POST /api/feeds/{feed}/read", h.apiFeedRead},
	}
}

// newsRoutes registers the doors of feeds with the routes of their module.
func (h *handler) newsRoutes(route func(string, http.HandlerFunc)) {
	for _, d := range h.newsDoors() {
		route(d.pattern, d.handler)
	}
}

// feedReader is the account of a request on feeds: one signed in, never a visitor without one.
func (h *handler) feedReader(w http.ResponseWriter, r *http.Request) (account.User, bool) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "feeds need the database"})
		return account.User{}, false
	}
	user, _ := account.From(r.Context())
	if user.ID == "" {
		notFoundJSON(w, r)
		return account.User{}, false
	}
	return user, true
}

// feedFailed answers the refusals of feeds, then everything else as failed does.
func (h *handler) feedFailed(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, feeds.ErrFeedURL), errors.Is(err, feeds.ErrNotAllowed):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return true
	case errors.Is(err, db.ErrFeedLimit):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return true
	}
	return h.failed(w, err, "feed")
}

// apiFeeds lists the subscriptions of the person, each with how many of its entries they have not read (GET /api/feeds).
func (h *handler) apiFeeds(w http.ResponseWriter, r *http.Request) {
	user, ok := h.feedReader(w, r)
	if !ok {
		return
	}
	subs, err := h.options.DB.Subscriptions(r.Context(), user.ID)
	if h.feedFailed(w, err) {
		return
	}
	if subs == nil {
		subs = []db.FeedSubscription{}
	}
	writeJSON(w, http.StatusOK, subs)
}

// apiSubscribe subscribes the person to a feed the server may fetch (POST /api/feeds, {"url":…,"title":…}). An agent does
// not: a subscription makes the server reach outside.
func (h *handler) apiSubscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	user, ok := h.change(w, r, 8<<10, &in)
	if !ok {
		return
	}
	if user.ID == "" {
		notFoundJSON(w, r)
		return
	}
	if user.Agent() {
		h.failed(w, db.ErrAgent, "feed")
		return
	}
	title := strings.TrimSpace(in.Title)
	if len([]rune(title)) > 200 {
		h.failed(w, db.ErrTitle, "feed")
		return
	}
	address := strings.TrimSpace(in.URL)
	if err := feeds.Allowed(h.options.FeedTargets, address); h.feedFailed(w, err) {
		return
	}
	sub, err := h.options.DB.Subscribe(r.Context(), user.ID, address, title)
	if h.feedFailed(w, err) {
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

// apiUnsubscribe ends a subscription of the person (DELETE /api/feeds/{feed}).
func (h *handler) apiUnsubscribe(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if user.ID == "" {
		notFoundJSON(w, r)
		return
	}
	if h.feedFailed(w, h.options.DB.Unsubscribe(r.Context(), user.ID, r.PathValue("feed"))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiFeedEntries lists the entries of a subscription of the person, the newest first (GET /api/feeds/{feed}/entries,
// limit up to db.MaxFeedEntriesKept).
func (h *handler) apiFeedEntries(w http.ResponseWriter, r *http.Request) {
	user, ok := h.feedReader(w, r)
	if !ok {
		return
	}
	limit := 100
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = min(n, db.MaxFeedEntriesKept)
	}
	entries, err := h.options.DB.FeedEntries(r.Context(), user.ID, r.PathValue("feed"), limit)
	if h.feedFailed(w, err) {
		return
	}
	if entries == nil {
		entries = []db.FeedEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// apiFeedRead marks entries of a subscription read or unread (POST /api/feeds/{feed}/read,
// {"entries":[…],"all":false,"read":true}).
func (h *handler) apiFeedRead(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Entries []string `json:"entries"`
		All     bool     `json:"all"`
		Read    *bool    `json:"read"`
	}
	user, ok := h.change(w, r, 64<<10, &in)
	if !ok {
		return
	}
	if user.ID == "" {
		notFoundJSON(w, r)
		return
	}
	if len(in.Entries) > db.MaxFeedEntriesKept {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too many entries at once"})
		return
	}
	read := in.Read == nil || *in.Read
	if h.feedFailed(w, h.options.DB.MarkFeedRead(r.Context(), user.ID, r.PathValue("feed"), in.Entries, in.All, read)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
