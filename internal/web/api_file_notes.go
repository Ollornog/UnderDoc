// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// Notes and a summary of a file (T-59, docs/files.md#notes-and-a-summary): whoever reads the file reads them, whoever
// may edit it changes them, in the browser, over the API and through MCP alike. Every change meets the rule of passwords
// typed as text on the server, for the browser too: they have no editor that asks.

// apiFileNotes are the notes of a file as the API answers them.
type apiFileNotes struct {
	Notes     string `json:"notes"`
	Summary   string `json:"summary"`
	SummaryAI bool   `json:"summary_ai"`
	// Stale tells that the summary was written for an earlier version of the file.
	Stale bool `json:"summary_stale"`
	// Kept names the fields an import left out because they looked like a password: never shown, replaced by a new value.
	NotesKept   bool `json:"notes_kept,omitempty"`
	SummaryKept bool `json:"summary_kept,omitempty"`
	// Wider marks a field an agent wrote after reading what fewer may read (T-88); State names the state a check of the
	// marks is about, given only where there is a mark.
	NotesWider   bool   `json:"notes_wider,omitempty"`
	SummaryWider bool   `json:"summary_wider,omitempty"`
	State        string `json:"state,omitempty"`
	By           string `json:"by,omitempty"`
	At           string `json:"at,omitempty"`
	CanEdit      bool   `json:"canEdit"`
	// CanReview tells that the viewer checks an agent's notes, also where only agents write (T-187).
	CanReview bool `json:"canReview,omitempty"`
}

func notesOut(v db.FileNotesView) apiFileNotes {
	out := apiFileNotes{Notes: v.Notes, Summary: v.Summary, SummaryAI: v.SummaryAI, Stale: v.Stale, NotesKept: v.NotesKept,
		SummaryKept: v.SummaryKept, By: v.ChangedByName, CanEdit: v.CanEdit, CanReview: v.CanReview}
	if !v.Changed.IsZero() {
		out.At = stamp(v.Changed)
	}
	out.NotesWider, out.SummaryWider = v.NotesWider, v.SummaryWider
	if out.NotesWider || out.SummaryWider {
		out.State = v.Changed.UTC().Format(time.RFC3339Nano)
	}
	return out
}

// notesIn is a change of the notes of a file: a field left out stays as it is. Plain names values that look like
// passwords but are none; plain_confirmed is the answer of a person in the browser that none of the values asked about
// is one (an agent names them).
type notesIn struct {
	Notes          *string  `json:"notes"`
	Summary        *string  `json:"summary"`
	Plain          []string `json:"plain"`
	PlainConfirmed bool     `json:"plain_confirmed"`
}

// notesChange is the change a request asks for: the AI mark is the writer's, never the request's.
func notesChange(user account.User, in notesIn) db.NotesChange {
	return db.NotesChange{Notes: in.Notes, Summary: in.Summary, Agent: user.Agent(), Plain: in.Plain, PlainAll: in.PlainConfirmed && !user.Agent()}
}

// notesBody is the largest body of a change of notes: both fields at their longest, in the longest UTF-8.
const notesBody = 2*4*db.MaxFileNote + 64<<10

// apiGetFileNotes returns the notes and the summary of a file the viewer reads.
func (h *handler) apiGetFileNotes(w http.ResponseWriter, r *http.Request) {
	if !h.filesReady(w) {
		return
	}
	user, _ := account.From(r.Context())
	v, err := h.options.DB.FileNotes(r.Context(), r.PathValue("id"), user.ID)
	if h.failed(w, err, "file notes") {
		return
	}
	writeJSON(w, http.StatusOK, notesOut(v))
}

// apiPutFileNotes changes the notes or the summary of a file the viewer may edit. A new value that looks like a password
// typed as text is refused with 422 and where it stands, never what it is.
func (h *handler) apiPutFileNotes(w http.ResponseWriter, r *http.Request) {
	if !h.filesReady(w) {
		return
	}
	var in notesIn
	user, ok := h.change(w, r, notesBody, &in)
	if !ok {
		return
	}
	v, err := h.options.DB.SetFileNotes(r.Context(), r.PathValue("id"), user.ID, notesChange(user, in))
	if plainNotesFailed(w, err, user) || h.failed(w, err, "file notes") {
		return
	}
	writeJSON(w, http.StatusOK, notesOut(v))
}

// apiCheckFileNotes takes the marks of agents' writes off the notes of a file (T-88): a person who may edit the file, in
// the browser, about the state they saw.
func (h *handler) apiCheckFileNotes(w http.ResponseWriter, r *http.Request) {
	if !h.filesReady(w) {
		return
	}
	var in struct {
		State string `json:"state"`
	}
	user, ok := h.change(w, r, 1<<10, &in)
	if !ok {
		return
	}
	seen, err := time.Parse(time.RFC3339Nano, in.State)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not a state of the notes"})
		return
	}
	err = h.options.DB.CheckFileNotes(r.Context(), r.PathValue("id"), user.ID, seen)
	if errors.Is(err, db.ErrNotesChanged) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if h.failed(w, err, "check notes") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// plainNotesFailed answers a change of notes refused for a value that looks like a password, and a note too long.
func plainNotesFailed(w http.ResponseWriter, err error, user account.User) bool {
	var hits *db.PlainNotesError
	switch {
	case errors.As(err, &hits):
		how := `Passwords do not belong in the notes of a file: keep them as a password of a page. If it is none, send it again with "plain": the values that are no passwords.`
		if !user.Agent() {
			how = "Passwords do not belong in the notes of a file. If it is none, save it again as typed."
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": capital(notesWords(hits.Hits, how)), "plain": hits.Hits})
	case errors.Is(err, db.ErrFileNote):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		return false
	}
	return true
}

// notesWords says where the values stand that look like passwords, and how to go on.
func notesWords(hits []db.NoteHit, how string) string {
	var at []string
	for _, h := range hits {
		at = append(at, fmt.Sprintf("%s, line %d", h.Field, h.Line))
	}
	return "this looks like a password typed as text (" + strings.Join(at, "; ") + "): nothing was saved. " + how
}
