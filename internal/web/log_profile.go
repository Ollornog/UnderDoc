// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The log profile (T-135, docs/log-and-co-determination.md): every class of the log, what it holds, who reads it and
// how long it stays, from the live settings of the workspace, in English or German, as an attachment to a works
// agreement. A class without its text here is a gap the test of the profile names.

// profileText is what the profile says, per language.
type profileText struct {
	Title, Generated, Class, Holds, Readers, Kept, Days, ReadsOff, ReadsOn, Always, Pattern string
	// AnAdministrator stands for the account that confirmed reads, for whoever is no administrator (B-29).
	AnAdministrator string
	// Classes says, per class, what it holds and who reads it.
	Classes map[string][2]string
	Notes   []string
}

var profileTexts = map[string]profileText{
	"en": {
		Title:     "Log profile of UnderDoc",
		Generated: "Generated %s from the settings of this workspace.",
		Class:     "Class", Holds: "What it holds", Readers: "Who reads it", Kept: "Kept",
		Days:            "%d days",
		ReadsOff:        "Reads of people are not logged.",
		ReadsOn:         "Reads of people are logged, confirmed by %s.",
		AnAdministrator: "an administrator",
		Classes: map[string][2]string{
			db.LogClassVersions: {"who changed which object when, beside the versions of the content",
				"the person who acted; administrators and auditors; whoever manages the object"},
			db.LogClassAudit: {"rights, groups, accounts, invitations, locks, settings, shared links, refusals, secrets, readings of the log, and every action of an agent on behalf of a person",
				"the person who acted; administrators and auditors; for entries on an object, whoever manages it"},
			db.LogClassAccess: {"who read which object",
				"the person who read; auditors, only within a release by two"},
			db.LogClassAI: {"each use of the module AI: purpose, model, sizes and tokens, never the text",
				"the person who used it; administrators and auditors"},
			db.LogClassFeeds: {"what the server fetched for the module News: the host and how many fetches, never an address or a person",
				"administrators and auditors"},
		},
		Always: "Always:",
		Notes: []string{
			"Reading the log of others by person needs a reason and is logged (log read), also for whoever manages an object; administrators' and auditors' readings are logged always.",
			"Whoever manages an object reads what happened to it without who did it, unless they read by person.",
			"Auditors are named by the role underdoc-audit in the gate; they read the whole log, the reads of others only within a release, and change nothing.",
			"Auditors read the entries of others under pseudonyms; the names of a time span, optionally of one object or pseudonym, show only for 24 hours after a second person (an administrator or another auditor, never the one who asked) released them for a reason. Who read what (the class access) auditors read only within such a release, by name; outside one not at all, not under a pseudonym and not as a number. Each request, release, refusal and withdrawal is an entry of the class audit.",
			"An agent's read is never an entry; an agent's action is an entry of the person it acts for.",
			"The retention covers the log only: the versions of the content keep author and time with the content, and logs outside UnderDoc and backups have retentions of their own.",
			"Everyone exports what the log holds about them (tab Rights, Log); the export is not the full answer to a request for access.",
			"There is no report by person, no activity score and no ranking.",
		},
		Pattern: "A pattern, not legal advice: agree it with the works council and with legal counsel before using it.",
	},
	"de": {
		Title:     "Protokollprofil von UnderDoc",
		Generated: "Erstellt am %s aus den Einstellungen dieses Arbeitsbereichs.",
		Class:     "Klasse", Holds: "Was sie enthält", Readers: "Wer sie liest", Kept: "Aufbewahrung",
		Days:            "%d Tage",
		ReadsOff:        "Lesezugriffe von Personen werden nicht protokolliert.",
		ReadsOn:         "Lesezugriffe von Personen werden protokolliert, bestätigt von %s.",
		AnAdministrator: "einer Administratorin oder einem Administrator",
		Classes: map[string][2]string{
			db.LogClassVersions: {"wer welches Objekt wann geändert hat, neben den Versionen der Inhalte",
				"die handelnde Person; Administratoren und Auditoren; wer das Objekt verwaltet"},
			db.LogClassAudit: {"Rechte, Gruppen, Konten, Einladungen, Sperren, Einstellungen, geteilte Links, Ablehnungen, Geheimnisse, Lesungen des Protokolls und jede Aktion eines Agenten im Auftrag einer Person",
				"die handelnde Person; Administratoren und Auditoren; bei Einträgen zu einem Objekt, wer es verwaltet"},
			db.LogClassAccess: {"wer welches Objekt gelesen hat",
				"die lesende Person; Auditoren, nur innerhalb einer Freigabe durch zwei"},
			db.LogClassAI: {"jede Nutzung des Moduls KI: Zweck, Modell, Größen und Tokens, nie der Text",
				"die nutzende Person; Administratoren und Auditoren"},
			db.LogClassFeeds: {"was der Server für das Modul News abgerufen hat: der Host und wie oft, nie eine Adresse oder eine Person",
				"Administratoren und Auditoren"},
		},
		Always: "Immer:",
		Notes: []string{
			"Das Protokoll anderer nach Person zu lesen braucht einen Grund und wird protokolliert (log read), auch für Verwalter eines Objekts; Lesungen von Administratoren und Auditoren werden immer protokolliert.",
			"Wer ein Objekt verwaltet, liest, was damit geschah, ohne wer es tat, außer beim Lesen nach Person.",
			"Auditoren bestimmt die Rolle underdoc-audit im Gate; sie lesen das ganze Protokoll, die Lesezugriffe anderer nur innerhalb einer Freigabe, und ändern nichts.",
			"Auditoren lesen die Einträge anderer unter Pseudonymen; die Namen eines Zeitraums, optional eines Objekts oder Pseudonyms, zeigen sich nur 24 Stunden lang, nachdem eine zweite Person (eine Administratorin oder ein anderer Auditor, nie wer gefragt hat) sie mit Grund freigegeben hat. Wer was gelesen hat (die Klasse access), lesen Auditoren nur innerhalb einer solchen Freigabe, mit Namen; außerhalb gar nicht, weder unter Pseudonym noch als Zahl. Jeder Antrag, jede Freigabe, Ablehnung und Rücknahme ist ein Eintrag der Klasse audit.",
			"Das Lesen eines Agenten ist nie ein Eintrag; die Aktion eines Agenten ist ein Eintrag der Person, für die er handelt.",
			"Die Aufbewahrung gilt nur für das Protokoll: Die Versionen der Inhalte behalten Autor und Zeitpunkt beim Inhalt, und Protokolle außerhalb von UnderDoc sowie Sicherungen haben eigene Fristen.",
			"Jede Person exportiert, was das Protokoll über sie enthält (Reiter Rechte, Protokoll); der Export ist nicht die vollständige Auskunft.",
			"Es gibt keinen Bericht nach Person, keinen Aktivitätswert und kein Ranking.",
		},
		Pattern: "Muster, keine Rechtsberatung: mit dem Betriebsrat und einer Rechtsberatung abstimmen, bevor es verwendet wird.",
	},
}

// logProfile writes the profile of the settings s in the language lang, as Markdown; confirmedBy names who confirmed
// reads, in which case.
func logProfile(s db.LogSettings, lang string, now time.Time, confirmedBy string) (string, error) {
	t, ok := profileTexts[lang]
	if !ok {
		return "", fmt.Errorf("no profile in %q", lang)
	}
	days := map[string]int{db.LogClassVersions: s.VersionsDays, db.LogClassAudit: s.AuditDays, db.LogClassAccess: s.AccessDays, db.LogClassAI: s.AIDays, db.LogClassFeeds: s.FeedsDays}
	cell := func(text string) string { return strings.ReplaceAll(text, "|", "\\|") }
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", t.Title, fmt.Sprintf(t.Generated, now.Format("2006-01-02")))
	fmt.Fprintf(&b, "| %s | %s | %s | %s |\n|---|---|---|---|\n", t.Class, t.Holds, t.Readers, t.Kept)
	for _, c := range db.LogClasses {
		text, ok := t.Classes[c.Name]
		if !ok {
			return "", fmt.Errorf("the profile in %q has no text for the class %q", lang, c.Name)
		}
		kept := fmt.Sprintf(t.Days, days[c.Name])
		if c.Name == db.LogClassAccess && !s.AccessOn {
			kept = "–"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", c.Name, cell(text[0]), cell(text[1]), kept)
	}
	if s.AccessOn {
		fmt.Fprintf(&b, "\n%s\n", fmt.Sprintf(t.ReadsOn, cell(confirmedBy)))
	} else {
		fmt.Fprintf(&b, "\n%s\n", t.ReadsOff)
	}
	fmt.Fprintf(&b, "\n%s\n\n", t.Always)
	for _, n := range t.Notes {
		fmt.Fprintf(&b, "- %s\n", n)
	}
	fmt.Fprintf(&b, "\n> %s\n", t.Pattern)
	return b.String(), nil
}

// apiLogProfile answers GET /api/log/profile?lang=en|de: the log profile of the workspace as a Markdown file
// (T-135). Everyone may read it, as they may read the settings; an agent takes none.
func (h *handler) apiLogProfile(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	if h.me(r).Agent() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "the log profile is taken in the browser, not by an agent"})
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = "en"
	}
	if _, ok := profileTexts[lang]; !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "lang is en or de"})
		return
	}
	s, err := h.options.DB.LogSettingsOf(r.Context())
	if h.failed(w, err, "log") {
		return
	}
	confirmedBy := s.AccessConfirmed
	// The account in the confirmation is named, as in the tab Rights, for an administrator; everyone else reads the moment
	// and the case without it (B-29).
	if !h.actor(r).Admin {
		if rest := confirmationFor(h.actor(r), confirmedBy); rest != "" {
			confirmedBy = profileTexts[lang].AnAdministrator + " " + rest
		}
	} else if id, rest, ok := strings.Cut(confirmedBy, " "); ok {
		if a, err := h.options.DB.AccountByID(r.Context(), id); err == nil && a.Name != "" {
			confirmedBy = a.Name + " " + rest
		}
	}
	text, err := logProfile(s, lang, time.Now(), confirmedBy)
	if h.failed(w, err, "log") {
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/markdown; charset=utf-8")
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "log-profile." + lang + ".md"}))
	header.Set("Cache-Control", "private, no-store")
	_, _ = w.Write([]byte(text))
}
