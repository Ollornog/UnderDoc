// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// Reviewed places (T-35, docs/page-kinds.md#reviewed-folders): the switch of a collection, space or folder, and the
// proposals of agents that wait there for a person, who accepts ("Checked") or drops ("Take back") each one, seeing what
// it changes.

// reviewRoutes registers the routes of reviewed places.
func (h *handler) reviewRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/objects/{id}/reviewed", h.apiReviewed)
	mux.HandleFunc("PUT /api/objects/{id}/reviewed", h.apiSetReviewed)
	mux.HandleFunc("GET /api/objects/{id}/proposals", h.apiProposals)
	mux.HandleFunc("POST /api/proposals/{proposal}/accept", h.apiAcceptProposal)
	mux.HandleFunc("POST /api/proposals/{proposal}/drop", h.apiDropProposal)
	mux.HandleFunc("GET /api/proposals/{proposal}/content", h.apiProposalContent)
}

// apiReview is the mode of an object and what waits on it, for its page.
type apiReview struct {
	Here      bool          `json:"here"`
	Held      bool          `json:"held"`
	From      string        `json:"from,omitempty"`
	FromTitle string        `json:"fromTitle,omitempty"`
	MaySet    bool          `json:"maySet,omitempty"`
	Proposals []apiProposal `json:"proposals,omitempty"`
	// Writing is who writes here, where it is not together or can be set (T-187); only in the answer of
	// /api/objects/<id>/reviewed, which the head of a page reads.
	Writing *apiWriting `json:"writing,omitempty"`
}

// apiProposedFile is the file a proposal brings (T-124); its bytes are at /api/proposals/<id>/content.
type apiProposedFile struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Size       int64  `json:"size"`
	Attachment string `json:"attachment,omitempty"`
	URL        string `json:"url"`
}

type apiNewPage struct {
	Title  string   `json:"title"`
	Kind   string   `json:"kind"`
	Blocks []string `json:"blocks"`
}

// apiProposal is one proposal of agents with what stands there now.
type apiProposal struct {
	ID      int64            `json:"id"`
	Op      string           `json:"op"`
	Block   string           `json:"block,omitempty"`
	Body    string           `json:"body,omitempty"`
	Deleted bool             `json:"deleted,omitempty"`
	New     bool             `json:"new,omitempty"`
	Align   *string          `json:"align,omitempty"`
	After   *string          `json:"after,omitempty"`
	Now     string           `json:"now,omitempty"`
	Version int64            `json:"version"`
	Stale   bool             `json:"stale,omitempty"`
	Value   string           `json:"value,omitempty"`
	Current string           `json:"current,omitempty"`
	Page    *apiNewPage      `json:"page,omitempty"`
	By      string           `json:"by"`
	At      string           `json:"at"`
	Wider   bool             `json:"wider,omitempty"`
	Older   bool             `json:"older,omitempty"`
	File    *apiProposedFile `json:"file,omitempty"`
	Blocks  []string         `json:"blocks,omitempty"`
}

func proposalJSON(p db.Proposal) apiProposal {
	out := apiProposal{ID: p.ID, Op: p.Op, Block: p.Block, Body: p.Body, Deleted: p.Deleted, New: p.New, Align: p.Align, After: p.After,
		Now: p.Now, Version: p.Version, Stale: p.Stale, Value: p.Value, Current: p.Current, By: p.By, At: stamp(p.At), Wider: p.Wider, Older: p.Older}
	if p.File != nil {
		out.File = &apiProposedFile{Name: p.File.Name, Type: p.File.ContentType, Size: p.File.Size, Attachment: p.File.Attachment,
			URL: "/api/proposals/" + strconv.FormatInt(p.ID, 10) + "/content"}
	}
	for _, b := range p.Blocks {
		out.Blocks = append(out.Blocks, b.Body)
	}
	if p.Page != nil {
		out.Page = &apiNewPage{Title: p.Page.Title, Kind: p.Page.Kind, Blocks: []string{}}
		for _, b := range p.Page.Blocks {
			out.Page.Blocks = append(out.Page.Blocks, b.Body)
		}
	}
	return out
}

// reviewOf is the mode of an object and its proposals for its page; nil where nothing is reviewed and nothing waits.
func (h *handler) reviewOf(r *http.Request, o db.Object) *apiReview {
	ctx := r.Context()
	user, _ := account.From(ctx)
	s, err := h.options.DB.ReviewStateOf(ctx, o.ID, user.ID)
	if err != nil {
		h.log.Error("review state failed", slog.String("error", err.Error()))
		return nil
	}
	out := &apiReview{Here: s.Here, Held: s.Held, From: s.From, FromTitle: s.FromTitle, MaySet: s.MaySet}
	proposals, err := h.options.DB.Proposals(ctx, o.ID, user.ID)
	if err != nil {
		h.log.Error("proposals failed", slog.String("error", err.Error()))
	}
	for _, p := range proposals {
		out.Proposals = append(out.Proposals, proposalJSON(p))
	}
	if !out.Held && !out.MaySet && len(out.Proposals) == 0 {
		return nil
	}
	return out
}

// apiReviewed answers the mode of an object and what waits on it.
func (h *handler) apiReviewed(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user, _ := account.From(r.Context())
	o, err := h.options.DB.Object(r.Context(), r.PathValue("id"), user.ID)
	if h.failed(w, err, "reviewed") {
		return
	}
	review := h.reviewOf(r, o)
	if review == nil {
		review = &apiReview{}
	}
	review.Writing = h.writingOf(r, o)
	writeJSON(w, http.StatusOK, review)
}

// apiSetReviewed switches the mode of a collection, space or folder ({"reviewed": true}): who manages it, in the browser.
func (h *handler) apiSetReviewed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reviewed *bool `json:"reviewed"`
	}
	if _, ok := h.change(w, r, 1<<10, &in); !ok {
		return
	}
	if in.Reviewed == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `say {"reviewed": true} or false`})
		return
	}
	if h.failed(w, h.options.DB.SetReviewed(r.Context(), r.PathValue("id"), h.actor(r), *in.Reviewed), "reviewed") {
		return
	}
	h.note(r, db.LogReviewed, r.PathValue("id"), "reviewed "+strconv.FormatBool(*in.Reviewed))
	w.WriteHeader(http.StatusNoContent)
}

// apiProposals lists what waits on an object, for who may change it.
func (h *handler) apiProposals(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user, _ := account.From(r.Context())
	list, err := h.options.DB.Proposals(r.Context(), r.PathValue("id"), user.ID)
	if h.failed(w, err, "proposals") {
		return
	}
	out := []apiProposal{}
	for _, p := range list {
		out = append(out, proposalJSON(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func proposalID(r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("proposal"), 10, 64)
	return n, err == nil && n > 0
}

// apiAcceptProposal accepts a proposal the person saw ({"version": n}, the latest version of its block as shown); ways
// settle the uses of what it takes away, as a deletion does (ADR-22).
func (h *handler) apiAcceptProposal(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int64             `json:"version"`
		Ways    map[string]db.Way `json:"ways"`
	}
	user, ok := h.change(w, r, 8<<10, &in)
	if !ok {
		return
	}
	id, ok := proposalID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	done, err := h.options.DB.Accept(r.Context(), id, user.ID, in.Version, in.Ways)
	if h.failed(w, err, "accept") {
		return
	}
	object := done.Object
	if done.File != nil {
		// A file, a version or an attachment is read for the search as after an upload, once it is made.
		h.queueText(r.Context(), user, *done.File, done.Blob, done.ContentType)
	}
	h.noteProposal(r, db.LogProposalAccepted, object, id)
	h.noteChange(r, object, "proposal accepted")
	writeJSON(w, http.StatusOK, map[string]string{"object": object})
}

// apiProposalContent sends the file a proposal brings (T-124), to a person in the browser who may decide it: nobody
// else reads what waits.
func (h *handler) apiProposalContent(w http.ResponseWriter, r *http.Request) {
	if !h.filesReady(w) {
		return
	}
	user, _ := account.From(r.Context())
	id, ok := proposalID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	c, err := h.options.DB.ProposalContent(r.Context(), id, user.ID)
	if h.failed(w, err, "proposal content") {
		return
	}
	h.serveBlob(w, r, c.Blob, c.Name, c.ContentType)
}

// apiDropProposal drops a proposal: nothing of it reaches the page.
func (h *handler) apiDropProposal(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 1<<10, nil)
	if !ok {
		return
	}
	id, ok := proposalID(r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	object, err := h.options.DB.DropProposal(r.Context(), id, user.ID)
	if h.failed(w, err, "drop") {
		return
	}
	h.noteProposal(r, db.LogProposalDropped, object, id)
	w.WriteHeader(http.StatusNoContent)
}

// noteProposal logs accepting or dropping a proposal, unless it lies in private notes.
func (h *handler) noteProposal(r *http.Request, action, object string, id int64) {
	if private, err := h.options.DB.Private(r.Context(), object); err != nil || private {
		return
	}
	h.note(r, action, object, "proposal "+strconv.FormatInt(id, 10))
}

// proposedText is the answer of a tool whose change waits as a proposal in a reviewed place (T-35).
func proposedText(p *db.Proposed) string {
	if p.Attachment != "" {
		return fmt.Sprintf("Proposed, not saved: the attachment waits for a person who may change %s (proposal %s); once accepted it is %s. "+
			"Readers see the page as it was.\n", uri(db.Address{Object: p.Object}), joinIDs(p.IDs), attachmentURI(p.Object, p.Attachment))
	}
	return fmt.Sprintf("Proposed, not saved: the change of %s touches a reviewed place, so it waits for a person who may make it (proposal %s). "+
		"Readers see it as it was. Proposing the same change of a page again takes the place of what you proposed before; a new page is proposed anew each time.\n",
		uri(db.Address{Object: p.Object}), joinIDs(p.IDs))
}

func joinIDs(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ", ")
}
