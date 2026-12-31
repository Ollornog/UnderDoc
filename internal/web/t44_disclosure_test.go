// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/csv"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// A person takes away what the log holds about them, as JSON or CSV (T-44): their own entries, those of others about
// them without who made them, how long each class keeps an entry; a text a spreadsheet program would run is defused.
// The export is logged, and without its entry there is no export. An agent takes none away for its person.
func TestTheSelfDisclosureExport(t *testing.T) {
	url := pgtest.URL(t)
	database, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database}, sample)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"=HYPERLINK(\"x\")"}`, sameSite)
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"person","who":"1002","role":"manage"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"tenant","role":"read"}`, plain).Code; got != http.StatusNoContent {
		t.Fatalf("bob grants = %d", got)
	}

	answer := s.send(http.MethodGet, "/api/log/mine", "", plain)
	if answer.Code != http.StatusOK || !strings.Contains(answer.Header().Get("Content-Disposition"), "my-log.json") {
		t.Fatalf("the export = %d %v", answer.Code, answer.Header())
	}
	out := decode[apiDisclosure](t, answer)
	if out.Account != "1002" || out.Kept["audit"] != 365 || out.Kept["access"] != 90 || !strings.Contains(out.Note, "on request") || !strings.Contains(out.Note, "not the full answer") {
		t.Errorf("the head of the export: %+v", out)
	}
	if !slices.ContainsFunc(out.Entries, func(e apiDisclosed) bool { return e.By == "you" && e.Action == "grant" && e.Detail == "tenant read" }) ||
		!slices.ContainsFunc(out.Entries, func(e apiDisclosed) bool {
			return e.By == "someone else" && e.Action == "grant" && e.Detail == "you manage"
		}) {
		t.Errorf("the export of bob: %+v", out.Entries)
	}
	if strings.Contains(answer.Body.String(), "1007") || strings.Contains(answer.Body.String(), "Anna") {
		t.Errorf("the export names anna: %s", answer.Body.String())
	}
	answer = s.send(http.MethodGet, "/api/log/mine?format=csv", "", plain)
	rows, err := csv.NewReader(strings.NewReader(answer.Body.String())).ReadAll()
	if err != nil || answer.Code != http.StatusOK || !strings.HasPrefix(answer.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("the CSV = %d %v %q", answer.Code, err, answer.Body.String())
	}
	if !slices.ContainsFunc(rows, func(r []string) bool { return len(r) == 9 && r[6] == `'=HYPERLINK("x")` }) {
		t.Errorf("a title that is a formula is defused: %q", rows)
	}
	if strings.Contains(answer.Body.String(), "1007") {
		t.Errorf("the CSV names anna: %s", answer.Body.String())
	}
	if last := rows[len(rows)-1]; !strings.Contains(last[7], "masked") || rows[0][8] != "masked" {
		t.Errorf("the CSV says what it masks: %q %q", rows[0], last)
	}
	exports := 0
	for _, e := range decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", plain)) {
		if e.Action == "log export" && e.Actor == "1002" {
			exports++
		}
	}
	if exports != 2 {
		t.Errorf("each export is logged: %d", exports)
	}
	if got := s.send(http.MethodGet, "/api/log/mine?format=xml", "", plain).Code; got != http.StatusBadRequest {
		t.Errorf("an unknown format = %d", got)
	}
	if got := s.send(http.MethodGet, "/api/log/mine", "", merged2(plain, map[string]string{"Remote-Auth": "apikey"})).Code; got != http.StatusForbidden {
		t.Errorf("an agent of bob takes his export = %d", got)
	}
	// Where the entry cannot be written there is no export.
	conn, err := pgx.Connect(inMain(), url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(inMain()) }()
	for _, sql := range []string{
		`CREATE FUNCTION t44_no_export() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF NEW.action = 'log export' THEN RAISE EXCEPTION 't44: no export'; END IF; RETURN NEW; END $$`,
		`CREATE TRIGGER t44_no_export BEFORE INSERT ON audit_log FOR EACH ROW EXECUTE FUNCTION t44_no_export()`,
	} {
		if _, err := conn.Exec(inMain(), sql); err != nil {
			t.Fatal(err)
		}
	}
	if answer := s.send(http.MethodGet, "/api/log/mine", "", plain); answer.Code < 500 || strings.Contains(answer.Body.String(), "tenant read") {
		t.Errorf("an export without its entry = %d %s", answer.Code, answer.Body.String())
	}
}

// Bob, who manages a space, reads by anna only with a reason, and the reading is in the log (review of T-44); the
// self-disclosure of anna says her entries were read, and masks in bob's own export whom he read.
func TestAManagerReadsTheLogByPersonWithAReason(t *testing.T) {
	url := pgtest.URL(t)
	database, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database}, sample)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	s.send(http.MethodPut, "/api/objects/"+team.ID+"/grants", `{"kind":"person","who":"1002","role":"manage"}`, sameSite)
	if got := s.send(http.MethodGet, "/api/log?actor=1007", "", plain).Code; got != http.StatusBadRequest {
		t.Errorf("bob by anna without a reason = %d", got)
	}
	answer := s.send(http.MethodGet, "/api/log?actor=1007&object="+team.ID+"&reason=a+page+went+missing", "", plain)
	if answer.Code != http.StatusOK {
		t.Fatalf("bob by anna with a reason = %d %s", answer.Code, answer.Body.String())
	}
	if entries := decode[[]apiEntry](t, answer); len(entries) == 0 || slices.ContainsFunc(entries, func(e apiEntry) bool { return e.Actor != "1007" }) {
		t.Errorf("bob reads anna's entries on the team: %+v", entries)
	}
	// Without a person, bob reads what anna did to the team, not that it was her (review round 5 of T-44).
	if entries := decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log?object="+team.ID, "", plain)); !slices.ContainsFunc(entries, func(e apiEntry) bool { return e.Masked }) ||
		slices.ContainsFunc(entries, func(e apiEntry) bool { return e.Actor != "1002" && (!e.Masked || e.Actor != "" || e.Detail != "") }) {
		t.Errorf("bob reads the log of the team with who: %+v", entries)
	}
	logged := false
	for _, e := range decode[[]apiEntry](t, s.send(http.MethodGet, "/api/log", "", sameSite)) {
		logged = logged || e.Action == "log read" && e.Actor == "1002" && e.Detail == "actor 1007: a page went missing"
	}
	if !logged {
		t.Error("the administrator does not see that bob read anna's entries")
	}
	mine := decode[apiDisclosure](t, s.send(http.MethodGet, "/api/log/mine", "", plain))
	if !slices.ContainsFunc(mine.Entries, func(e apiDisclosed) bool {
		return e.By == "you" && e.Action == "log read" && e.Masked && !strings.Contains(e.Detail, "1007") && !strings.Contains(e.Detail, "missing")
	}) {
		t.Errorf("bob's export masks whom he read and why: %+v", mine.Entries)
	}
}
