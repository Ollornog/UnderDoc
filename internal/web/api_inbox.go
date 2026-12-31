// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strconv"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// The inbox of a person (T-97, T-36, docs/page-kinds.md#the-inbox): notices, changes of agents to check and proposals of agents to
// decide, in one answer with counts. Only a person in the browser gets it; an agent, a key or an app password never.

// inboxRoutes registers the routes of the inbox.
// It belongs to the documents: with Documents off for the tenant, its paths answer 404 like theirs (ADR-25).
func (h *handler) inboxRoutes(route func(string, http.HandlerFunc)) {
	route("GET /api/inbox", h.apiInbox)
	route("POST /api/inbox/notices/{notice}/read", h.apiReadNotice)
}

type apiInboxChange struct {
	Page    string `json:"page"`
	Title   string `json:"title"`
	Block   string `json:"block"`
	By      string `json:"by"`
	At      string `json:"at"`
	Deleted bool   `json:"deleted,omitempty"`
	Wider   bool   `json:"wider,omitempty"`
}

type apiInboxProposal struct {
	ID     int64  `json:"id"`
	Object string `json:"object"`
	Title  string `json:"title"`
	Op     string `json:"op"`
	Block  string `json:"block,omitempty"`
	By     string `json:"by"`
	At     string `json:"at"`
	Older  bool   `json:"older,omitempty"`
	Stale  bool   `json:"stale,omitempty"`
	Wider  bool   `json:"wider,omitempty"`
}

type apiInboxCounts struct {
	Notices   int `json:"notices"`
	Unread    int `json:"unread"`
	ToCheck   int `json:"toCheck"`
	Proposals int `json:"proposals"`
}

type apiInbox struct {
	Notices   []apiNotice        `json:"notices"`
	ToCheck   []apiInboxChange   `json:"toCheck"`
	Proposals []apiInboxProposal `json:"proposals"`
	Counts    apiInboxCounts     `json:"counts"`
}

// apiInbox answers the inbox of the person.
func (h *handler) apiInbox(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user, _ := account.From(r.Context())
	in, err := h.options.DB.InboxOf(r.Context(), user.ID, h.kindsOff(r.Context())...)
	if h.failed(w, err, "inbox") {
		return
	}
	out := apiInbox{Notices: []apiNotice{}, ToCheck: []apiInboxChange{}, Proposals: []apiInboxProposal{},
		Counts: apiInboxCounts{Notices: in.Counts.Notices, Unread: in.Counts.Unread, ToCheck: in.Counts.ToCheck, Proposals: in.Counts.Proposals}}
	for _, n := range in.Notices {
		out.Notices = append(out.Notices, apiNotice{ID: n.ID, Kind: n.Kind, Page: n.Page, Ref: n.Ref, Text: n.String(), At: stamp(n.At), Read: n.Read})
	}
	for _, c := range in.ToCheck {
		out.ToCheck = append(out.ToCheck, apiInboxChange{Page: c.Page, Title: c.Title, Block: c.Block, By: c.By, At: stamp(c.At), Deleted: c.Deleted, Wider: c.Wider})
	}
	for _, p := range in.Proposals {
		out.Proposals = append(out.Proposals, apiInboxProposal{ID: p.ID, Object: p.Object, Title: p.Title, Op: p.Op, Block: p.Block, By: p.By,
			At: stamp(p.At), Older: p.Older, Stale: p.Stale, Wider: p.Wider})
	}
	writeJSON(w, http.StatusOK, out)
}

// apiReadNotice marks a notice of the person as read.
func (h *handler) apiReadNotice(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 1<<10, nil)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("notice"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if h.failed(w, h.options.DB.ReadNotice(r.Context(), id, user.ID), "read notice") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"read": true})
}
