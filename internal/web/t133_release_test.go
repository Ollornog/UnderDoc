// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/jackc/pgx/v5"
)

// walt is a second auditor (T-133).
var walt = merged2(auditorOf, map[string]string{"Remote-User": "walt", "Remote-Id": "1045", "Remote-Name": "Walt"})

// TestTheAuditViewIsReleasedByTwo: the auditor reads anna under a pseudonym, asks for a release by it, cannot release
// it themselves, nor can a person or an agent; an administrator releases it and the auditor reads anna by name, another
// auditor still under the pseudonym (T-133). The salt of the pseudonyms is in no answer of the API.
func TestTheAuditViewIsReleasedByTwo(t *testing.T) {
	urls := pgtest.URL(t)
	database, err := db.Open(context.Background(), urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database}, sample)
	s.send(http.MethodGet, "/api/state", "", plain)
	s.send(http.MethodGet, "/api/state", "", auditorOf)
	s.send(http.MethodGet, "/api/state", "", walt)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/log/settings", `{"versions":365,"audit":365,"access":90}`, sameSite).Code; got != http.StatusOK {
		t.Fatalf("anna keeps the log = %d", got)
	}
	kept := func(headers map[string]string) apiEntry {
		t.Helper()
		entries := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", headers))
		i := slices.IndexFunc(entries, func(e apiEntry) bool { return e.Action == "log kept" })
		if i < 0 {
			t.Fatalf("no entry log kept: %+v", entries)
		}
		return entries[i]
	}
	e := kept(auditorOf)
	if !strings.HasPrefix(e.Pseudonym, "p-") || e.Actor != e.Pseudonym || e.ActorName != e.Pseudonym || !e.Masked {
		t.Fatalf("the auditor reads anna: %+v", e)
	}
	pseudonym := e.Pseudonym
	if e := kept(sameSite); e.Actor != "1007" || e.Pseudonym != "" {
		t.Errorf("the administrator reads anna: %+v", e)
	}
	now := time.Now().UTC()
	body := `{"reason":"a complaint, case 7","since":"` + now.Add(-time.Hour).Format(time.RFC3339) + `","until":"` + now.Add(time.Hour).Format(time.RFC3339) +
		`","pseudonym":"` + pseudonym + `"}`
	for name, headers := range map[string]map[string]string{"an administrator": sameSite, "bob": plain,
		"an agent of vera": merged2(auditorOf, map[string]string{"Remote-Auth": "apikey"})} {
		if got := s.send(http.MethodPost, "/api/log/releases", body, headers).Code; got != http.StatusForbidden {
			t.Errorf("%s asks for a release: %d", name, got)
		}
	}
	if got := s.send(http.MethodPost, "/api/log/releases", `{"reason":"","since":"x","until":"y"}`, auditorOf).Code; got != http.StatusBadRequest {
		t.Errorf("a release without a time span: %d", got)
	}
	asked := s.send(http.MethodPost, "/api/log/releases", body, auditorOf)
	if asked.Code != http.StatusCreated {
		t.Fatalf("vera asks = %d %s", asked.Code, asked.Body.String())
	}
	id := decode[map[string]int64](t, asked)["id"]
	release := "/api/log/releases/" + strconv.FormatInt(id, 10) + "/release"
	for name, headers := range map[string]map[string]string{"vera, who asked": auditorOf, "bob": plain,
		"an agent of anna": merged2(gateHeaders, map[string]string{"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"})} {
		if got := s.send(http.MethodPost, release, "", headers).Code; got != http.StatusForbidden {
			t.Errorf("%s releases: %d", name, got)
		}
	}
	if got := s.send(http.MethodGet, "/api/log/releases", "", plain).Code; got != http.StatusForbidden {
		t.Errorf("bob lists the releases: %d", got)
	}
	if got := s.send(http.MethodPost, release, "", sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("anna releases = %d", got)
	}
	if got := s.send(http.MethodPost, release, "", walt).Code; got != http.StatusConflict {
		t.Errorf("a second decision = %d", got)
	}
	if e := kept(auditorOf); e.Actor != "1007" || e.Pseudonym != "" || e.Masked {
		t.Errorf("vera reads anna after the release: %+v", e)
	}
	if e := kept(walt); e.Pseudonym != pseudonym {
		t.Errorf("walt reads anna by the release of vera: %+v", e)
	}
	list := decode[[]apiLogRelease](t, s.send(http.MethodGet, "/api/log/releases", "", walt))
	if len(list) != 1 || list[0].State != "released" || list[0].DecidedBy != "1007" || list[0].Pseudonym != pseudonym || list[0].ExpiresAt == "" {
		t.Errorf("the releases: %+v", list)
	}
	// The list names anna as who decided, so walt, without a release, finds her pseudonym by no step of the release:
	// not by its ID, in the log or in the self-disclosure; the steps show by name. (Moments: the API gives seconds, the
	// test of internal/db compares them exactly.)
	for _, e := range decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log?limit=500", "", walt)) {
		if strings.HasPrefix(e.Action, "log release") && (e.Masked || e.Pseudonym != "") {
			t.Errorf("walt reads a step of the release under a pseudonym: %+v", e)
		}
		if e.Pseudonym != "" && strings.Contains(e.Detail, "release "+strconv.FormatInt(id, 10)) {
			t.Errorf("walt ties a pseudonym to the release: %+v", e)
		}
		// anna read the log right before she released: that reading shows by name too, its detail masked.
		if e.Action == "log read" && (e.Pseudonym != "" || e.Masked || e.Actor == "1007" && e.Detail != "all") {
			t.Errorf("walt reads a reading of the log: %+v", e)
		}
	}
	for _, e := range decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log?limit=500&actor="+pseudonym+"&reason=x", "", walt)) {
		if e.Action == "log read" || strings.HasPrefix(e.Action, "log release") {
			t.Errorf("walt by the pseudonym of anna meets: %+v", e)
		}
	}
	for _, format := range []string{"json", "csv"} {
		for name, headers := range map[string]map[string]string{"vera": auditorOf, "walt": walt} {
			if got := s.send(http.MethodGet, "/api/log/mine?format="+format, "", headers).Body.String(); strings.Contains(got, pseudonym) &&
				(strings.Contains(got, "1007") || strings.Contains(got, "Anna")) {
				t.Errorf("the self-disclosure of %s (%s) ties the pseudonym to anna: %s", name, format, got)
			}
		}
	}

	// The salt is in no answer: of the log of each, its settings, the profile, the self-disclosure, the releases, the
	// state, the rights and the export of a page.
	conn, err := pgx.Connect(context.Background(), pgtest.As(urls, pgtest.Owner))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	var salts []string
	rows, err := conn.Query(context.Background(), "SELECT encode(salt, 'hex'), encode(salt, 'base64') FROM log_salts")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var hex, b64 string
		if err := rows.Scan(&hex, &b64); err != nil {
			t.Fatal(err)
		}
		// Each also in part: the first half of the hex and of the base64 is as telling.
		salts = append(salts, hex, strings.ToUpper(hex), hex[:32], b64, strings.TrimRight(b64, "="), b64[:22])
	}
	if err := rows.Err(); err != nil || len(salts) == 0 {
		t.Fatalf("the salts: %d, %v", len(salts), err)
	}
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Plan","parent":"`+team.ID+`"}`, sameSite))
	for _, headers := range []map[string]string{sameSite, auditorOf, walt, plain} {
		for _, path := range []string{"/api/log?limit=500", "/api/log/settings", "/api/log/profile?lang=en", "/api/log/profile?lang=de",
			"/api/log/mine?format=json", "/api/log/mine?format=csv", "/api/log/releases", "/api/state", "/api/objects/" + team.ID + "/rights",
			"/api/objects/" + page.ID + "/export"} {
			got := s.send(http.MethodGet, path, "", headers)
			for _, salt := range salts {
				if strings.Contains(got.Body.String(), salt) {
					t.Errorf("%s holds the salt for %s", path, headers["Remote-User"])
				}
			}
		}
	}
}
