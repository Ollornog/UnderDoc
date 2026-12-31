// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/Ollornog/gridport"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The self-disclosure export (T-44, docs/log-and-co-determination.md): a person takes away what the log holds about
// them, as JSON or CSV, with the others in it blacked out, also in the person's own entries (db.Disclosure). The export
// is logged.

type apiDisclosed struct {
	At          string `json:"at"`
	Class       string `json:"class"`
	Action      string `json:"action"`
	By          string `json:"by"`
	Agent       bool   `json:"agent,omitempty"`
	Object      string `json:"object,omitempty"`
	ObjectTitle string `json:"objectTitle,omitempty"`
	Detail      string `json:"detail,omitempty"`
	// Masked tells that something of the detail is masked: the controller gives it on request.
	Masked bool `json:"masked,omitempty"`
}

// disclosureNote says in the export what it is and what it is not.
const disclosureNote = "Identifiers of others, reasons typed as free text and the details of objects you may not read now are masked, also in your own entries; " +
	"the controller gives them on request, after weighing the rights of the others. This export is not the full answer to a request for access (Art. 15 GDPR)."

type apiDisclosure struct {
	Account  string `json:"account"`
	Exported string `json:"exported"`
	Note     string `json:"note"`
	// Kept is how many days each class of the log keeps an entry in this workspace.
	Kept    map[string]int `json:"kept"`
	Entries []apiDisclosed `json:"entries"`
}

// apiLogMine answers GET /api/log/mine?format=json|csv: what the log holds about whoever asks, in a session only; an
// agent takes nothing away for its person. The entry of the export is written before the answer, and without it there
// is none.
func (h *handler) apiLogMine(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user := h.me(r)
	if user.Agent() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "a self-disclosure is taken in the browser, not by an agent"})
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "csv" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "format is json or csv"})
		return
	}
	entries, err := h.options.DB.Disclosure(r.Context(), user.ID)
	if h.failed(w, err, "log") {
		return
	}
	settings, err := h.options.DB.LogSettingsOf(r.Context())
	if h.failed(w, err, "log") {
		return
	}
	out := apiDisclosure{Account: user.ID, Exported: stamp(time.Now()), Note: disclosureNote, Entries: []apiDisclosed{},
		Kept: map[string]int{db.LogClassVersions: settings.VersionsDays, db.LogClassAudit: settings.AuditDays, db.LogClassAccess: settings.AccessDays}}
	for _, e := range entries {
		by := "you"
		if e.Actor != user.ID {
			by = "someone else"
		}
		out.Entries = append(out.Entries, apiDisclosed{At: stamp(e.At), Class: e.Class, Action: e.Action, By: by, Agent: e.Agent, Object: e.Object,
			ObjectTitle: e.ObjectTitle, Detail: e.Detail, Masked: e.Masked})
	}
	var body bytes.Buffer
	if format == "csv" {
		c := csv.NewWriter(&body)
		_ = c.Write([]string{"at", "class", "action", "by", "agent", "object", "object title", "detail", "masked"})
		for _, e := range out.Entries {
			_ = c.Write([]string{e.At, e.Class, e.Action, e.By, strconv.FormatBool(e.Agent), gridport.Defuse(e.Object), gridport.Defuse(e.ObjectTitle),
				gridport.Defuse(e.Detail), strconv.FormatBool(e.Masked)})
		}
		_ = c.Write([]string{"", "", "", "", "", "", "", gridport.Defuse(disclosureNote), ""})
		c.Flush()
		if c.Error() != nil {
			h.failed(w, c.Error(), "log")
			return
		}
	} else if err := json.NewEncoder(&body).Encode(out); err != nil {
		h.failed(w, err, "log")
		return
	}
	// The entry names the format, never how many entries went out: they hold the person's own reads, and others read
	// this entry (review of T-201).
	if h.failed(w, h.options.DB.Log(r.Context(), user.ID, db.LogExport, "", format), "log") {
		return
	}
	header := w.Header()
	header.Set("Content-Type", map[string]string{"json": "application/json", "csv": "text/csv; charset=utf-8"}[format])
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "my-log." + format}))
	header.Set("Cache-Control", "private, no-store")
	_, _ = w.Write(body.Bytes())
}
