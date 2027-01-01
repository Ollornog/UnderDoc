// SPDX-License-Identifier: MIT

package web

import (
	"net/http"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// @login in comments and pages (T-217, docs/page-kinds.md#mentions): the people a writer may pick after @, and whom a
// text mentions, so the writer sees who is told and who may not read and is not. Both ask for the right to comment or
// to write; the notices themselves are made where the text is saved (internal/db).

type apiMentionable struct {
	Login string `json:"login"`
	Name  string `json:"name"`
	// Insert is how the text mentions the person.
	Insert string `json:"insert"`
}

type apiMentioned struct {
	// Mentioned are told; CannotRead may not read the object and are not, nor is anything of them kept.
	Mentioned  []apiMentionable `json:"mentioned"`
	CannotRead []apiMentionable `json:"cannotRead"`
}

func mentionables(people []db.Mention) []apiMentionable {
	out := []apiMentionable{}
	for _, p := range people {
		out = append(out, apiMentionable{Login: p.Login, Name: p.Name, Insert: p.Write})
	}
	return out
}

// apiMentionable answers the people the person may pick after @, by what they typed (?q=).
func (h *handler) apiMentionable(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user, _ := account.From(r.Context())
	people, err := h.options.DB.Mentionable(r.Context(), r.PathValue("id"), user.ID, r.URL.Query().Get("q"))
	if h.failed(w, err, "people to mention") {
		return
	}
	writeJSON(w, http.StatusOK, mentionables(people))
}

// apiMentioned answers whom a text mentions on an object.
func (h *handler) apiMentioned(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	user, ok := h.change(w, r, 256<<10, &in)
	if !ok {
		return
	}
	readers, others, err := h.options.DB.Mentioned(r.Context(), r.PathValue("id"), user.ID, in.Text)
	if h.failed(w, err, "mentions") {
		return
	}
	writeJSON(w, http.StatusOK, apiMentioned{Mentioned: mentionables(readers), CannotRead: mentionables(others)})
}
