// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// The administrator of the tenant sets whether later readers get the old versions (T-67); nobody else reaches the page,
// an administrator's agent and the delegated administrator neither, a form from another site changes nothing, and the
// change is in the log with what it was before.
func TestAnAdministratorSetsTheHistoryForLaterReaders(t *testing.T) {
	address := pgtest.URL(t)
	database, err := db.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database, Vault: testVault(t)}, sample)
	admin := newClientWith(t, s, merged2(gateHeaders, sameSite))
	if got := admin.get("/admin/modules"); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `href="/admin/history"`) {
		t.Fatalf("the modules page links no setting: %d", got.Code)
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, address.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', 'main', false)"); err != nil {
		t.Fatal(err)
	}
	on := func() bool {
		var on bool
		if err := conn.QueryRow(ctx, "SELECT coalesce((SELECT later_readers FROM history_settings), false)").Scan(&on); err != nil {
			t.Fatal(err)
		}
		return on
	}
	set := url.Values{"later_readers": {"on"}}
	for name, headers := range map[string]map[string]string{
		"bob":                         merged2(bob, sameSite),
		"the delegated administrator": merged2(map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "dora", "Remote-Id": "1004", "Remote-Name": "Dora", "Remote-Groups": "underdoc-delegate"}, sameSite),
		"the administrator's agent":   merged2(gateHeaders, map[string]string{"Remote-Auth": "oauth", "Sec-Fetch-Site": "same-origin"}),
	} {
		c := newClientWith(t, s, headers)
		if got := c.get("/admin/history"); got.Code != http.StatusNotFound {
			t.Errorf("%s sees the page: %d", name, got.Code)
		}
		if got := c.form("/admin/history", set); got.Code != http.StatusNotFound {
			t.Errorf("%s sets it: %d", name, got.Code)
		}
	}
	crossSite := newClientWith(t, s, merged2(gateHeaders, map[string]string{"Sec-Fetch-Site": "cross-site"}))
	if got := crossSite.form("/admin/history", set); got.Code != http.StatusForbidden {
		t.Errorf("a form from another site = %d", got.Code)
	}
	if on() {
		t.Fatal("someone but the administrator set it")
	}
	got := admin.get("/admin/history")
	if got.Code != http.StatusOK || strings.Contains(got.Body.String(), "checked") || strings.Contains(got.Body.String(), "data-history-changed") {
		t.Fatalf("the page = %d %s", got.Code, got.Body.String())
	}
	got = admin.form("/admin/history", set)
	if got.Code != http.StatusOK || !on() || !strings.Contains(got.Body.String(), "checked") || !strings.Contains(got.Body.String(), "data-history-changed") {
		t.Fatalf("set = %d %s", got.Code, got.Body.String())
	}
	if got := admin.form("/admin/history", url.Values{}); got.Code != http.StatusOK || on() {
		t.Fatalf("unset = %d", got.Code)
	}
	// The choice on an entry through the API: "history" kept as given, none where it is left out (T-67).
	space := admin.sharedCollection(`{"title":"Handbook"}`)
	stored := func() *bool {
		var h *bool
		if err := conn.QueryRow(ctx, "SELECT history FROM grants WHERE object = $1 AND kind = 'tenant' AND action = 'read'", space.ID).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	for _, c := range []struct {
		body string
		want string
	}{
		{`{"kind":"tenant","who":"","role":"read","history":false}`, "false"},
		{`{"kind":"tenant","who":"","role":"read","history":true}`, "true"},
		{`{"kind":"tenant","who":"","role":"comment"}`, "true"},
	} {
		if got := admin.do(http.MethodPut, "/api/objects/"+space.ID+"/grants", "application/json", c.body); got.Code != http.StatusNoContent {
			t.Fatalf("%s = %d", c.body, got.Code)
		}
		if h := stored(); h == nil || map[bool]string{false: "false", true: "true"}[*h] != c.want {
			t.Errorf("after %s the entry keeps %v, want %s", c.body, h, c.want)
		}
	}
	var details []string
	rows, err := conn.Query(ctx, "SELECT detail FROM audit_log WHERE action = $1 ORDER BY id", db.LogHistorySetting)
	if err != nil {
		t.Fatal(err)
	}
	if details, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil || len(details) != 2 ||
		details[0] != "without the history → with the history" || details[1] != "with the history → without the history" {
		t.Errorf("the log holds %q: %v", details, err)
	}
}
