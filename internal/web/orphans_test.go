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

// The administrator of the tenant sees a page alive below something in the trash and puts it into the trash after its
// place (T-52); nobody else reaches the page, an administrator's agent and the delegated administrator neither, and a
// form from another site changes nothing.
func TestAnAdministratorRepairsTheTrash(t *testing.T) {
	address := pgtest.URL(t)
	database, err := db.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database, Vault: testVault(t)}, sample)
	admin := newClientWith(t, s, merged2(gateHeaders, sameSite))
	team := admin.sharedCollection(`{"title":"Team"}`)
	a := decode[apiNode](t, admin.post("/api/pages", `{"title":"A","parent":"`+team.ID+`"}`))
	kid := decode[apiNode](t, admin.post("/api/pages", `{"title":"Kid","parent":"`+a.ID+`"}`))
	if got := admin.do(http.MethodDelete, "/api/objects/"+a.ID, "", ""); got.Code != http.StatusNoContent {
		t.Fatalf("delete A = %d", got.Code)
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
	if _, err := conn.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = $1", kid.ID); err != nil {
		t.Fatal(err)
	}
	alive := func() bool {
		var alive bool
		if err := conn.QueryRow(ctx, "SELECT deleted_at IS NULL FROM objects WHERE id = $1", kid.ID).Scan(&alive); err != nil {
			t.Fatal(err)
		}
		return alive
	}
	for name, headers := range map[string]map[string]string{
		"bob":                         merged2(bob, sameSite),
		"the delegated administrator": merged2(map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "dora", "Remote-Id": "1004", "Remote-Name": "Dora", "Remote-Groups": "underdoc-delegate"}, sameSite),
		"the administrator's agent":   merged2(gateHeaders, map[string]string{"Remote-Auth": "oauth", "Sec-Fetch-Site": "same-origin"}),
	} {
		c := newClientWith(t, s, headers)
		if got := c.get("/admin/trash"); got.Code != http.StatusNotFound || strings.Contains(got.Body.String(), "Kid") {
			t.Errorf("%s sees the page: %d", name, got.Code)
		}
		if got := c.form("/admin/trash", url.Values{}); got.Code != http.StatusNotFound {
			t.Errorf("%s repairs: %d", name, got.Code)
		}
	}
	if !alive() {
		t.Fatal("someone but the administrator repaired the trash")
	}
	got := admin.get("/admin/trash")
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `data-orphan="`+kid.ID+`"`) || !strings.Contains(got.Body.String(), "Put them into the trash") {
		t.Fatalf("the administrator's page = %d %s", got.Code, got.Body.String())
	}
	crossSite := newClientWith(t, s, merged2(gateHeaders, map[string]string{"Sec-Fetch-Site": "cross-site"}))
	if got := crossSite.form("/admin/trash", url.Values{}); got.Code != http.StatusForbidden || !alive() {
		t.Errorf("a form from another site = %d", got.Code)
	}
	got = admin.form("/admin/trash", url.Values{})
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "1 put into the trash") || !strings.Contains(got.Body.String(), "data-orphans-none") {
		t.Fatalf("the repair = %d %s", got.Code, got.Body.String())
	}
	if alive() {
		t.Error("Kid is alive after the repair")
	}
	var actor string
	if err := conn.QueryRow(ctx, "SELECT actor FROM audit_log WHERE action = $1 AND object = $2", db.LogOrphan, kid.ID).Scan(&actor); err != nil || actor == "" {
		t.Errorf("the log of the repair: actor %q, %v", actor, err)
	}
}
