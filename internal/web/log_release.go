// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// Releases of the audit view (T-133, docs/rights.md#the-log): an auditor asks, a second person releases or refuses, and
// for 24 hours the auditor who asked reads by name what the release covers. The database decides who may; these
// handlers carry it.

type apiLogRelease struct {
	ID            int64  `json:"id"`
	AskedBy       string `json:"askedBy"`
	AskedByName   string `json:"askedByName"`
	Reason        string `json:"reason"`
	Since         string `json:"since"`
	Until         string `json:"until"`
	AskedAt       string `json:"askedAt"`
	Object        string `json:"object,omitempty"`
	ObjectTitle   string `json:"objectTitle,omitempty"`
	Pseudonym     string `json:"pseudonym,omitempty"`
	DecidedBy     string `json:"decidedBy,omitempty"`
	DecidedByName string `json:"decidedByName,omitempty"`
	DecidedAt     string `json:"decidedAt,omitempty"`
	ExpiresAt     string `json:"expiresAt,omitempty"`
	WithdrawnBy   string `json:"withdrawnBy,omitempty"`
	WithdrawnAt   string `json:"withdrawnAt,omitempty"`
	State         string `json:"state"`
}

// stampOrEmpty is stamp, or "" for a time not set.
func stampOrEmpty(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return stamp(t)
}

// apiLogReleases lists the releases of the tenant for whoever may decide on one: an administrator, not a delegated one,
// or an auditor.
func (h *handler) apiLogReleases(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	list, err := h.options.DB.LogReleases(r.Context(), h.actor(r))
	if h.failed(w, err, "log") {
		return
	}
	out := []apiLogRelease{}
	for _, x := range list {
		out = append(out, apiLogRelease{ID: x.ID, AskedBy: x.AskedBy, AskedByName: x.AskedByName, Reason: x.Reason, Since: stamp(x.Since),
			Until: stamp(x.Until), AskedAt: stamp(x.AskedAt), Object: x.Object, ObjectTitle: x.ObjectTitle, Pseudonym: x.Pseudonym,
			DecidedBy: x.DecidedBy, DecidedByName: x.DecidedByName, DecidedAt: stampOrEmpty(x.DecidedAt), ExpiresAt: stampOrEmpty(x.ExpiresAt),
			WithdrawnBy: x.WithdrawnBy, WithdrawnAt: stampOrEmpty(x.WithdrawnAt), State: x.State})
	}
	writeJSON(w, http.StatusOK, out)
}

// apiAskLogRelease asks for a release: only an auditor does, with a reason, a time span (RFC 3339) and optionally an
// object and a pseudonym.
func (h *handler) apiAskLogRelease(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason    string `json:"reason"`
		Since     string `json:"since"`
		Until     string `json:"until"`
		Object    string `json:"object"`
		Pseudonym string `json:"pseudonym"`
	}
	if _, ok := h.change(w, r, 1<<11, &in); !ok {
		return
	}
	since, errSince := time.Parse(time.RFC3339, in.Since)
	until, errUntil := time.Parse(time.RFC3339, in.Until)
	if errSince != nil || errUntil != nil {
		h.failed(w, db.ErrLogReleaseAsk, "log")
		return
	}
	id, err := h.options.DB.AskLogRelease(r.Context(), h.actor(r), db.LogReleaseAsk{Reason: in.Reason, Since: since, Until: until,
		Object: in.Object, Pseudonym: in.Pseudonym})
	if h.failed(w, err, "log") {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

// apiDecideLogRelease releases or refuses a release (POST …/release, …/refuse), and withdraws one (…/withdraw).
func (h *handler) apiDecideLogRelease(what string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.change(w, r, 0, nil); !ok {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			h.failed(w, db.ErrNotFound, "log")
			return
		}
		switch what {
		case "withdraw":
			err = h.options.DB.WithdrawLogRelease(r.Context(), h.actor(r), id)
		default:
			err = h.options.DB.DecideLogRelease(r.Context(), h.actor(r), id, what == "release")
		}
		if h.failed(w, err, "log") {
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
