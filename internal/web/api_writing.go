// SPDX-License-Identifier: MIT

package web

import (
	"log/slog"
	"maps"
	"net/http"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// Who writes here (T-187, ADR-45, docs/rights.md#who-writes-here): the mode of a collection, space, folder or page, and
// No agents beside it, one choice in the rights dialog.

// apiWriting is the mode of an object for the viewer: set here (here, "none" for No agents here), the mode that holds,
// where it holds from, whether No agents holds from above, and whether the viewer may set it.
type apiWriting struct {
	Here      string `json:"here"`
	Mode      string `json:"mode"`
	From      string `json:"from,omitempty"`
	FromTitle string `json:"fromTitle,omitempty"`
	MaySet    bool   `json:"maySet,omitempty"`
}

// writingOf is the mode of an object for the viewer, nil where it fails or where it is together and nothing can be set.
func (h *handler) writingOf(r *http.Request, o db.Object) *apiWriting {
	ctx := r.Context()
	user, _ := account.From(ctx)
	s, err := h.options.DB.WritingStateOf(ctx, o.ID, user.ID)
	if err != nil {
		h.log.Error("writing mode failed", slog.String("error", err.Error()))
		return nil
	}
	if s.Mode == db.WritingTogether && s.Here == "" && !s.MaySet {
		return nil
	}
	return &apiWriting{Here: s.Here, Mode: s.Mode, From: s.From, FromTitle: s.FromTitle, MaySet: s.MaySet}
}

// apiSetWriting sets who writes an object ({"mode": "people" | "together" | "agents" | "" | "none"}): who manages it, in
// the browser. "none" is No agents here, the deny on read for the group Agents (ADR-36), and takes the mode set here
// back; every other choice takes back that deny here, keeps the other denies on Agents, and sets the mode.
func (h *handler) apiSetWriting(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode *string `json:"mode"`
	}
	if _, ok := h.change(w, r, 1<<10, &in); !ok {
		return
	}
	if in.Mode == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `say {"mode": "people"}, "together", "agents", "none" or ""`})
		return
	}
	ctx, id, actor := r.Context(), r.PathValue("id"), h.actor(r)
	mode := *in.Mode
	// No agents under a place of agents only would leave nobody to write: there it sets people only as well, which
	// SetWriting refuses to whom does not manage that place (F1 of ADR-45); elsewhere it takes the mode from above.
	set, after := mode, db.WritingInherit
	if mode == db.WritingNone {
		above, err := h.options.DB.WritingAbove(ctx, id, actor.ID)
		if h.failed(w, err, "writing") {
			return
		}
		set = ""
		if above == db.WritingAgents {
			set, after = db.WritingPeople, db.WritingPeople
		}
	}
	if set != "" || mode == db.WritingInherit {
		// Checked before the deny goes, so a mode that is refused leaves the agents as they were.
		if err := h.options.DB.SetWriting(ctx, id, actor, set); h.failed(w, err, "writing") {
			return
		}
	}
	rights, err := h.options.DB.RightsOf(ctx, id, actor)
	if h.failed(w, err, "writing") {
		return
	}
	agents := map[string]string{}
	for _, g := range rights.Own {
		if g.Kind == db.ToAgents {
			agents = maps.Clone(g.Actions)
		}
	}
	noAgents := agents[db.ActRead] == db.Deny
	switch {
	case mode == db.WritingNone && !noAgents:
		agents[db.ActRead] = db.Deny
	case mode != db.WritingNone && noAgents:
		delete(agents, db.ActRead)
	default:
		agents = nil
	}
	if agents != nil {
		if h.failed(w, h.options.DB.SetEntries(ctx, id, actor, db.ToAgents, "", agents, true), "writing") {
			return
		}
		h.note(r, db.LogGrant, id, "agents "+map[bool]string{true: "no agents", false: "let in"}[mode == db.WritingNone])
	}
	if mode == db.WritingNone && after == db.WritingInherit {
		if err := h.options.DB.SetWriting(ctx, id, actor, db.WritingInherit); h.failed(w, err, "writing") {
			return
		}
	}
	h.note(r, db.LogWriting, id, "writing "+map[bool]string{true: "inherit", false: mode}[mode == ""])
	w.WriteHeader(http.StatusNoContent)
}
