// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The log profile names every class of the log, in English and in German, with the days the settings keep it (T-135):
// a class added without its text in the profile fails here, as does a text for a class that is none.
func TestTheLogProfileNamesEveryClass(t *testing.T) {
	var classes []string
	for _, c := range db.LogClasses {
		classes = append(classes, c.Name)
	}
	slices.Sort(classes)
	s := db.LogSettings{VersionsDays: 101, AuditDays: 202, AccessDays: 33, AIDays: 404, AccessOn: true}
	days := map[string]int{db.LogClassVersions: 101, db.LogClassAudit: 202, db.LogClassAccess: 33, db.LogClassAI: 404}
	for lang, text := range profileTexts {
		if got := slices.Sorted(maps.Keys(text.Classes)); !slices.Equal(got, classes) {
			t.Errorf("the profile in %s has texts for %q, the log has the classes %q", lang, got, classes)
		}
		if len(text.Notes) != len(profileTexts["en"].Notes) {
			t.Errorf("the profile in %s has %d notes, in English %d", lang, len(text.Notes), len(profileTexts["en"].Notes))
		}
		out, err := logProfile(s, lang, time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC), "Anna 2026-12-29, Germany, with a works council")
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range db.LogClasses {
			row := fmt.Sprintf("| `%s` | %s | %s | %s |", c.Name, text.Classes[c.Name][0], text.Classes[c.Name][1], fmt.Sprintf(text.Days, days[c.Name]))
			if !strings.Contains(out, row) {
				t.Errorf("the profile in %s lacks the row %q:\n%s", lang, row, out)
			}
		}
		if !strings.Contains(out, "2026-12-29") || !strings.Contains(out, "Anna 2026-12-29, Germany, with a works council") || !strings.Contains(out, text.Pattern) {
			t.Errorf("the profile in %s:\n%s", lang, out)
		}
	}
	if _, err := logProfile(s, "fr", time.Now(), ""); err == nil {
		t.Error("a profile in French")
	}
	// Without reads, the class access keeps nothing.
	off, _ := logProfile(db.LogSettings{VersionsDays: 1, AuditDays: 1, AccessDays: 33, AIDays: 1}, "en", time.Now(), "")
	if strings.Contains(off, "33 days") || !strings.Contains(off, profileTexts["en"].ReadsOff) {
		t.Errorf("the profile with reads off:\n%s", off)
	}
}

// The profile comes from the live settings (T-135): a change of the days and the confirmation of reads show in it, in
// the language asked for; an unknown language is refused, and an agent takes none.
func TestTheLogProfileFollowsTheSettings(t *testing.T) {
	s, _ := adminSite(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":730,"access":30,"ai":365,"accessOn":true,"confirm":true,"case":"at-council"}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("the settings = %d", got)
	}
	answer := s.send(http.MethodGet, "/api/log/profile?lang=de", "", plain)
	body := answer.Body.String()
	if answer.Code != http.StatusOK || !strings.HasPrefix(answer.Header().Get("Content-Type"), "text/markdown") ||
		!strings.Contains(answer.Header().Get("Content-Disposition"), "log-profile.de.md") {
		t.Fatalf("the profile = %d %v", answer.Code, answer.Header())
	}
	if !strings.Contains(body, "# Protokollprofil von UnderDoc") || !strings.Contains(body, "| 730 Tage |") || !strings.Contains(body, "| 30 Tage |") ||
		!strings.Contains(body, "bestätigt von einer Administratorin oder einem Administrator 20") || !strings.Contains(body, "Austria, with a works council") ||
		strings.Contains(body, "1007") || strings.Contains(body, "Anna") {
		t.Errorf("the profile in German:\n%s", body)
	}
	// Who confirmed is named to an administrator only (B-29): to the auditor the account would tell whom the pseudonym of
	// the entry "log kept" of switching reads on stands for.
	if de := s.send(http.MethodGet, "/api/log/profile?lang=de", "", sameSite).Body.String(); !strings.Contains(de, "bestätigt von Anna") || strings.Contains(de, "1007") {
		t.Errorf("the profile in German for the administrator:\n%s", de)
	}
	if en := s.send(http.MethodGet, "/api/log/profile", "", plain).Body.String(); !strings.Contains(en, "# Log profile of UnderDoc") || !strings.Contains(en, "| 730 days |") {
		t.Errorf("the profile in English:\n%s", en)
	}
	if got := s.send(http.MethodGet, "/api/log/profile?lang=fr", "", plain).Code; got != http.StatusBadRequest {
		t.Errorf("a profile in French = %d", got)
	}
	if got := s.send(http.MethodGet, "/api/log/profile", "", merged2(plain, map[string]string{"Remote-Auth": "apikey"})).Code; got != http.StatusForbidden {
		t.Errorf("an agent takes the profile = %d", got)
	}
}
