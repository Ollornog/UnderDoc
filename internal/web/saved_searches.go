// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// The doors of the module Saved searches (T-207, ADR-16, ADR-50, docs/search.md). A saved search is made as any object
// of a module (POST /api/objects with the kind "search"), or from the results page with its query at once, and renamed,
// moved, shared and deleted as any object; here are its query and its hits. The rights are those of the object, checked
// in the database (internal/db/saved_searches.go). The hits come from the search of the one who opens it, never from
// the one who saved it.

// savedSearchDoor is a route of the module Saved searches.
type savedSearchDoor struct {
	pattern string
	handler http.HandlerFunc
}

// savedSearchDoors are all routes of saved searches. The test of their rights goes through this list, so a door without
// a case fails it.
func (h *handler) savedSearchDoors() []savedSearchDoor {
	return []savedSearchDoor{
		{"POST /api/saved-searches", h.apiSaveSearch},
		{"GET /api/saved-searches/{id}", h.apiSavedSearch},
		{"PUT /api/saved-searches/{id}", h.apiSetSavedQuery},
		{"GET /api/saved-searches/{id}/hits", h.apiSavedSearchHits},
	}
}

// savedSearchRoutes registers the doors of saved searches with the routes of their module.
func (h *handler) savedSearchRoutes(route func(string, http.HandlerFunc)) {
	for _, d := range h.savedSearchDoors() {
		route(d.pattern, d.handler)
	}
}

type apiSavedSearch struct {
	ID    string        `json:"id"`
	Title string        `json:"title"`
	Query db.SavedQuery `json:"query"`
}

func savedSearchOut(s db.SavedSearch) apiSavedSearch {
	return apiSavedSearch{ID: s.ID, Title: s.Title, Query: s.Query}
}

// savedSearchFailed answers the refusals of saved searches, then everything else as failed does.
func (h *handler) savedSearchFailed(w http.ResponseWriter, err error) bool {
	if errors.Is(err, db.ErrSavedQuery) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return true
	}
	return h.failed(w, err, "saved search")
}

// apiSaveSearch saves a search under a name in a place the person may create in (POST /api/saved-searches,
// {"parent":…,"title":…,"query":{…}}): the object and its query in one step.
func (h *handler) apiSaveSearch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Parent string        `json:"parent"`
		Title  string        `json:"title"`
		Query  db.SavedQuery `json:"query"`
	}
	user, ok := h.change(w, r, 16<<10, &in)
	if !ok {
		return
	}
	if user.ID == "" {
		notFoundJSON(w, r)
		return
	}
	made, err := h.options.DB.CreateSavedSearch(r.Context(), user, in.Parent, in.Title, in.Query)
	if h.savedSearchFailed(w, err) {
		return
	}
	h.noteMade(r, made.ID)
	writeJSON(w, http.StatusCreated, savedSearchOut(made))
}

// apiSavedSearch shows the query of a saved search the person may read (GET /api/saved-searches/{id}).
func (h *handler) apiSavedSearch(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "saved searches need the database"})
		return
	}
	user, _ := account.From(r.Context())
	s, err := h.options.DB.SavedSearchOf(r.Context(), r.PathValue("id"), user.ID)
	if h.savedSearchFailed(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, savedSearchOut(s))
}

// apiSetSavedQuery replaces the query of a saved search the person may change (PUT /api/saved-searches/{id},
// {"query":{…}}).
func (h *handler) apiSetSavedQuery(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Query db.SavedQuery `json:"query"`
	}
	user, ok := h.change(w, r, 16<<10, &in)
	if !ok {
		return
	}
	s, err := h.options.DB.SetSavedQuery(r.Context(), r.PathValue("id"), user.ID, in.Query)
	if h.savedSearchFailed(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, savedSearchOut(s))
}

// savedSearchValues are the parameters of /api/search for a saved query: the same words, strategy and filters the
// results page sends.
func savedSearchValues(q db.SavedQuery) url.Values {
	v := url.Values{"q": {q.Text}, "limit": {"50"}}
	for name, value := range map[string]string{"type": q.Type, "collection": q.Collection, "author": q.Author, "from": q.From, "to": q.To} {
		if value != "" {
			v.Set(name, value)
		}
	}
	for _, t := range q.Tags {
		v.Add("tag", t)
	}
	if q.Check {
		v.Set("check", "ai")
	}
	if q.Archive {
		v.Set("archive", "1")
	}
	if q.Strategy == db.StrategyExact {
		v.Set("exact", "1")
	}
	return v
}

// apiSavedSearchHits runs a saved search the person may read (GET /api/saved-searches/{id}/hits): through the one search
// of the workspace (/api/search), with the request of the one who opens it, so the hits are what they may find, never
// what the one who saved it found. The answer is that of /api/search.
func (h *handler) apiSavedSearchHits(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "saved searches need the database"})
		return
	}
	user, _ := account.From(r.Context())
	s, err := h.options.DB.SavedSearchOf(r.Context(), r.PathValue("id"), user.ID)
	if h.savedSearchFailed(w, err) {
		return
	}
	asked := r.Clone(r.Context())
	asked.URL = &url.URL{Path: "/api/search", RawQuery: savedSearchValues(s.Query).Encode()}
	asked.RequestURI = asked.URL.RequestURI()
	if strings.TrimSpace(s.Query.Text) == "" && len(s.Query.Tags) == 0 && s.Query.Type == "" && s.Query.Collection == "" &&
		s.Query.Author == "" && s.Query.From == "" && s.Query.To == "" && !s.Query.Check {
		// An empty query finds nothing, as the results page asks nothing without words or a filter.
		writeJSON(w, http.StatusOK, apiSearchResult{Hits: []apiHit{}, Facets: map[string][]apiFacet{}})
		return
	}
	h.apiSearch(w, asked)
}
