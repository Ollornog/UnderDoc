// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// TestReviewLogKeptTiesThePseudonymOfWhoSwitchedReadsOn: anna switches reads on; the auditor reads her entry "log kept"
// under a pseudonym (T-133). Its detail kept her ID ("confirmed by 1007 …"), and the settings of the log, which everyone
// reads, named her ID with the moment (review of wave 1, B-29). Now the detail names nobody, and the settings and the
// profile name the account only to an administrator.
func TestReviewLogKeptTiesThePseudonymOfWhoSwitchedReadsOn(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database}, sample)
	s.send(http.MethodGet, "/api/state", "", plain)
	s.send(http.MethodGet, "/api/state", "", auditorOf)
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90,"accessOn":true,"confirm":true,"case":"de-none"}`, sameSite); got.Code != http.StatusOK {
		t.Fatalf("anna switches reads on = %d %s", got.Code, got.Body.String())
	}
	entries := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", auditorOf))
	i := slices.IndexFunc(entries, func(e apiEntry) bool { return e.Action == "log kept" })
	if i < 0 {
		t.Fatalf("no entry log kept: %+v", entries)
	}
	e := entries[i]
	if e.Pseudonym == "" {
		t.Fatalf("the auditor reads anna by name: %+v", e)
	}
	if strings.Contains(e.Detail, "1007") {
		t.Errorf("the entry under %s names the ID of anna: %q", e.Pseudonym, e.Detail)
	}
	for name, headers := range map[string]map[string]string{"the auditor": auditorOf, "bob": plain} {
		settings := decode[apiLogSettings](t, s.send(http.MethodGet, "/api/log/settings", "", headers))
		if !settings.AccessOn || settings.AccessConfirmed == "" || strings.Contains(settings.AccessConfirmed, "1007") {
			t.Errorf("the settings for %s: %+v", name, settings)
		}
		for _, lang := range []string{"en", "de"} {
			if got := s.send(http.MethodGet, "/api/log/profile?lang="+lang, "", headers).Body.String(); strings.Contains(got, "1007") || strings.Contains(got, "Anna") {
				t.Errorf("the profile (%s) for %s names anna: %s", lang, name, got)
			}
		}
	}
	if settings := decode[apiLogSettings](t, s.send(http.MethodGet, "/api/log/settings", "", sameSite)); !strings.HasPrefix(settings.AccessConfirmed, "1007 ") {
		t.Errorf("the administrator reads who confirmed: %q", settings.AccessConfirmed)
	}
	if got := s.send(http.MethodGet, "/api/log/profile?lang=en", "", sameSite).Body.String(); !strings.Contains(got, "confirmed by Anna") {
		t.Errorf("the profile for the administrator names who confirmed: %s", got)
	}
}
