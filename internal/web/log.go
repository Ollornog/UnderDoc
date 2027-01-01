// SPDX-License-Identifier: MIT

package web

import (
	"cmp"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/id"
)

// The log of access and changes (ADR-29, M-5): opening and changing objects, and every change of rights, groups,
// administrators and links. A log that cannot be written is reported, and the request goes on.

// note writes an entry of the log in the name of whoever made the request, or of nobody for a visitor without an account.
// An agent's entry shows the person and that an agent did it, and an agent's read is none (T-44).
func (h *handler) note(r *http.Request, action, objectID, detail string) {
	if h.options.DB == nil {
		return
	}
	user, _ := account.From(r.Context())
	write := h.options.DB.Log
	if user.Agent() {
		write = h.options.DB.LogAgent
	}
	if err := write(r.Context(), user.ID, action, objectID, detail); err != nil {
		h.log.Error("log not written", slog.String("action", action), slog.String("error", err.Error()))
	}
}

// noteOpen logs that an object was opened, unless it is private: what lies in private notes is nobody's business.
func (h *handler) noteOpen(r *http.Request, o db.Object) {
	if o.Private {
		return
	}
	if private, err := h.options.DB.Private(r.Context(), o.ID); err != nil || private {
		return
	}
	h.note(r, db.LogOpen, o.ID, "")
}

// noteMade logs that an object was made, unless it is private.
func (h *handler) noteMade(r *http.Request, objectID string) {
	if private, err := h.options.DB.Private(r.Context(), objectID); err != nil || private {
		return
	}
	h.note(r, db.LogChange, objectID, "made")
}

// changeRoutes are the paths of the API under which a successful change changes the object named after their prefix.
// The rights have entries of their own (note), with what was changed.
var changeRoutes = []string{"/api/objects/", "/api/pages/", "/api/files/", "/api/lists/"}

// rightsPaths end the paths whose changes are logged by their handlers, with what was granted or taken back.
var rightsPaths = []string{"/grants", "/inherit", "/owner", "/links", "/access"}

// logged writes "change" for every change of the API that went through, once per account, object and hour.
func (h *handler) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || h.options.DB == nil {
			next.ServeHTTP(w, r)
			return
		}
		writer := &statusWriter{ResponseWriter: w, ctx: r.Context()}
		next.ServeHTTP(writer, r)
		if writer.status >= 400 {
			return
		}
		objectID := changedObject(r.URL.Path)
		if objectID == "" {
			return
		}
		if private, err := h.options.DB.Private(r.Context(), objectID); err != nil || private {
			return
		}
		h.note(r, db.LogChange, objectID, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api/"))
	})
}

// readPaths end the paths that are POSTs but change nothing: copying a stretch of a block, what a new text would take
// away, and whom it would mention (B-68). Logged as a change, a copy named the reader by object, while reads are off and
// outside a release (review of T-201); and as the change of that hour it kept the real one out of the log.
var readPaths = []string{"/excerpt", "/lost", "/mentions"}

// changedObject is the object a change of the API names, or "" for a change the log keeps otherwise or none at all.
func changedObject(path string) string {
	for _, suffix := range slices.Concat(rightsPaths, readPaths) {
		if strings.HasSuffix(path, suffix) {
			return ""
		}
	}
	for _, prefix := range changeRoutes {
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		objectID, _, _ := strings.Cut(rest, "/")
		if id.Valid(objectID) {
			return objectID
		}
	}
	return ""
}

type apiEntry struct {
	ID          int64  `json:"id"`
	At          string `json:"at"`
	Actor       string `json:"actor"`
	ActorName   string `json:"actorName"`
	Agent       bool   `json:"agent,omitempty"`
	Class       string `json:"class"`
	Action      string `json:"action"`
	Object      string `json:"object,omitempty"`
	ObjectTitle string `json:"objectTitle,omitempty"`
	Detail      string `json:"detail,omitempty"`
	// Masked is an entry of another read without ?actor=: what happened, not who did it.
	Masked bool `json:"masked,omitempty"`
	// Pseudonym stands for the actor of an entry of another the auditor reads under a pseudonym (T-133), never beside a
	// name.
	Pseudonym string `json:"pseudonym,omitempty"`
}

// apiLog answers the log: administrators and auditors read all of it, everyone else what they did and what happened to what they
// manage. ?object=, ?actor= and ?before= narrow it; an administrator's reading is logged, and ?actor= of another person
// needs ?reason= and is logged, of anyone (T-44). Without ?actor=, whoever only manages reads the entries of others
// without their actor and detail (masked).
func (h *handler) apiLog(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	entries, err := h.options.DB.LogEntries(r.Context(), h.actor(r), db.LogFilter{Object: q.Get("object"), Actor: q.Get("actor"), Before: before, Limit: limit,
		Reason: q.Get("reason")})
	if h.failed(w, err, "log") {
		return
	}
	out := []apiEntry{}
	for _, e := range entries {
		out = append(out, apiEntry{ID: e.ID, At: stamp(e.At), Actor: e.Actor, ActorName: e.ActorName, Agent: e.Agent, Class: e.Class, Action: e.Action, Object: e.Object,
			ObjectTitle: e.ObjectTitle, Detail: e.Detail, Masked: e.Masked, Pseudonym: e.Pseudonym})
	}
	writeJSON(w, http.StatusOK, out)
}

type apiLogClass struct {
	Name    string `json:"name"`
	Days    int    `json:"days"`
	Default int    `json:"default"`
	Min     int    `json:"min"`
	Max     int    `json:"max"`
}

type apiLogCase struct {
	Key     string `json:"key"`
	Where   string `json:"where"`
	Confirm string `json:"confirm"`
}

type apiLogSettings struct {
	Classes []apiLogClass `json:"classes"`
	// AccessOn logs who read which object; AccessConfirmed names who confirmed it, when and in which case.
	AccessOn        bool   `json:"accessOn"`
	AccessConfirmed string `json:"accessConfirmed,omitempty"`
	// Cases are the cases reads are switched on in, with what is confirmed for each (T-136).
	Cases []apiLogCase `json:"cases"`
}

// confirmationFor is the confirmation of reads ("<account> <moment>, <case>") as a reader gets it: the account only for
// an administrator, everyone else, the auditor too, reads the moment and the case (B-29). The account beside the moment
// of its entry "log kept" would tell whom the pseudonym of that entry stands for.
func confirmationFor(reader db.Actor, confirmed string) string {
	if reader.Admin || confirmed == "" {
		return confirmed
	}
	if _, rest, ok := strings.Cut(confirmed, " "); ok {
		return rest
	}
	return ""
}

func logSettingsOut(s db.LogSettings) apiLogSettings {
	days := map[string]int{db.LogClassVersions: s.VersionsDays, db.LogClassAudit: s.AuditDays, db.LogClassAccess: s.AccessDays, db.LogClassAI: s.AIDays, db.LogClassFeeds: s.FeedsDays}
	out := apiLogSettings{AccessOn: s.AccessOn, AccessConfirmed: s.AccessConfirmed, Cases: []apiLogCase{}}
	for _, c := range db.LogCases {
		out.Cases = append(out.Cases, apiLogCase{Key: c.Key, Where: c.Where, Confirm: c.Confirm})
	}
	for _, c := range db.LogClasses {
		out.Classes = append(out.Classes, apiLogClass{Name: c.Name, Days: days[c.Name], Default: c.DefaultDays, Min: c.MinDays, Max: c.MaxDays})
	}
	return out
}

// apiLogSettings tells how long each class of the log keeps an entry, within which bounds, and whether reads are logged
// (T-44). Everyone may read it: it is what the log keeps about them.
func (h *handler) apiLogSettings(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	s, err := h.options.DB.LogSettingsOf(r.Context())
	if h.failed(w, err, "log") {
		return
	}
	out := logSettingsOut(s)
	out.AccessConfirmed = confirmationFor(h.actor(r), out.AccessConfirmed)
	writeJSON(w, http.StatusOK, out)
}

// apiSetLogSettings sets the retention of the classes and whether reads are logged; only administrators do, and the change
// is logged with what it was before. Switching reads on needs the case (T-136: Germany or Austria, with or without a
// works council) and confirm, that what the case asks for is in place; the log names who confirmed it in which case.
func (h *handler) apiSetLogSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Versions int `json:"versions"`
		Audit    int `json:"audit"`
		Access   int `json:"access"`
		// AI is the class of the uses of AI (ADR-39); a client that sends none keeps what is set.
		AI int `json:"ai"`
		// Feeds is the class of what the server fetched (ADR-40); a client that sends none keeps what is set.
		Feeds    int    `json:"feeds"`
		AccessOn bool   `json:"accessOn"`
		Confirm  bool   `json:"confirm"`
		Case     string `json:"case"`
	}
	if _, ok := h.change(w, r, 1<<10, &in); !ok || !h.adminAPI(w, r) {
		return
	}
	before, err := h.options.DB.LogSettingsOf(r.Context())
	if h.failed(w, err, "log") {
		return
	}
	next := db.LogSettings{VersionsDays: in.Versions, AuditDays: in.Audit, AccessDays: in.Access, AIDays: cmp.Or(in.AI, before.AIDays),
		FeedsDays: cmp.Or(in.Feeds, before.FeedsDays), AccessOn: in.AccessOn}
	if in.AccessOn {
		next.AccessConfirmed = before.AccessConfirmed
		// The confirmation is given when reads go on and stays until they go off.
		if !before.AccessOn {
			c, known := db.LogCaseOf(in.Case)
			if !in.Confirm || !known {
				h.failed(w, db.ErrLogConfirm, "log")
				return
			}
			user, _ := account.From(r.Context())
			next.AccessConfirmed = user.ID + " " + stamp(time.Now()) + ", " + c.Where
		}
	}
	if h.failed(w, h.options.DB.SetLogSettings(r.Context(), next), "log") {
		return
	}
	h.note(r, db.LogKept, "", describeLogSettings(before)+" to "+describeLogSettings(next))
	after, err := h.options.DB.LogSettingsOf(r.Context())
	if h.failed(w, err, "log") {
		return
	}
	writeJSON(w, http.StatusOK, logSettingsOut(after))
}

// describeLogSettings is a line of the log for a setting of the log.
func describeLogSettings(s db.LogSettings) string {
	reads := "reads off"
	if s.AccessOn {
		reads = "reads on (confirmed by " + s.AccessConfirmed + ")"
	}
	return fmt.Sprintf("versions %d, audit %d, access %d, ai %d, feeds %d days, %s", s.VersionsDays, s.AuditDays, s.AccessDays, s.AIDays, s.FeedsDays, reads)
}
