// SPDX-License-Identifier: MIT

package web

import (
	"net/http"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// @login in comments and pages (T-217, docs/page-kinds.md#mentions): the people a writer may pick after @, and whom a
// text mentions, so the writer sees who is told and who may not read and is not. Both ask for the right to comment or
// to write and answer only a person in the browser; any other caller is told, in the answer to its write, how many of
// the names it wrote were notified. The notices themselves are made where the text is saved (internal/db).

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
	// More tells that the text names more than are told.
	More bool `json:"more,omitempty"`
}

// apiNotified counts what a write of a program told: Told of Of names it wrote newly. It names nobody.
type apiNotified struct {
	Told int `json:"told"`
	Of   int `json:"of"`
}

// notified is what the answer to a write says of its mentions to a caller that is no browser session, which is told
// names instead (apiMentioned); nil when it wrote no name newly.
func notified(r *http.Request, viewer string, n *db.Notified) *apiNotified {
	if n.Of == 0 || db.InBrowser(r.Context(), viewer) {
		return nil
	}
	return &apiNotified{Told: n.Told, Of: n.Of}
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
	// As much as the write of a block takes: the editor asks about the whole block a name stands in.
	user, ok := h.change(w, r, 1<<20, &in)
	if !ok {
		return
	}
	found, err := h.options.DB.Mentioned(r.Context(), r.PathValue("id"), user.ID, in.Text)
	if h.failed(w, err, "mentions") {
		return
	}
	writeJSON(w, http.StatusOK, apiMentioned{Mentioned: mentionables(found.Readers), CannotRead: mentionables(found.Others), More: found.More})
}
