// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The tenant comes from the gate (T-45, TinySesam's ADR-20): UnderDoc finds the tenant of a request by its host, and the
// gate's client lets the request in only where the gate names exactly that tenant (Remote-Tenant). The same person, the
// same lasting ID 1007, works in Main and in acme. Attack through every door the gate opens, the web, its API, search,
// the export and MCP: no tenant, another tenant, a tenant UnderDoc does not know, and the same ID in the other tenant.
func TestTenantsComeFromTheGate(t *testing.T) {
	s, database := withTenants(t)
	team := s.sharedCollection(`{"title":"Acme team"}`, at(acmeHost))
	plan := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Acme plan","parent":"`+team.ID+`"}`, at(acmeHost)))
	if got := s.send(http.MethodPost, "/api/pages/"+plan.ID+"/blocks", `{"md":"acme merger secret"}`, at(acmeHost)).Code; got >= 400 {
		t.Fatalf("a block in acme: %d", got)
	}
	doors := []string{"/api/state", "/api/doc/" + plan.ID, "/api/search?q=merger", "/api/objects/" + plan.ID + "/export", "/o/" + plan.ID}
	for name, headers := range map[string]map[string]string{
		"no tenant":                  at(acmeHost, map[string]string{"Remote-Tenant": ""}),
		"Main's tenant on acme":      at(acmeHost, map[string]string{"Remote-Tenant": tenant.Main}),
		"acme's tenant on Main":      at(mainHost, map[string]string{"Remote-Tenant": "acme"}),
		"the hoster's tenant":        at(acmeHost, map[string]string{"Remote-Tenant": tenant.Hoster}),
		"a tenant in another case":   at(acmeHost, map[string]string{"Remote-Tenant": "ACME"}),
		"two tenants":                at(acmeHost, map[string]string{"Remote-Tenant": "acme,main"}),
		"acme's tenant for its host": at(acmeHost+".evil.example", map[string]string{"Remote-Tenant": "acme"}),
	} {
		for _, door := range doors {
			got := s.getWith(door, headers)
			if got.Code < 400 || strings.Contains(got.Body.String(), "merger secret") || strings.Contains(got.Body.String(), "Acme plan") {
				t.Errorf("%s, %s = %d", name, door, got.Code)
			}
		}
		// The gate did sign someone in, so it is refused, not taken for nobody signed in (B-3); a host of no tenant is
		// nothing here.
		want := http.StatusForbidden
		if headers["Host"] == acmeHost+".evil.example" {
			want = http.StatusNotFound
		}
		if got := s.getWith("/api/state", headers).Code; got != want {
			t.Errorf("%s: %d, want %d", name, got, want)
		}
		if got := s.send(http.MethodPost, "/api/pages", `{"title":"Planted","parent":"`+team.ID+`"}`, headers).Code; got < 400 {
			t.Errorf("%s writes = %d", name, got)
		}
		if got := mcpAt(s.http, headers, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","arguments":{"pages":["`+plan.ID+`"]}}}`); got.Code < 400 ||
			strings.Contains(got.Body.String(), "merger secret") {
			t.Errorf("%s reads through MCP = %d", name, got.Code)
		}
	}
	// The right tenant on its host: every door answers, MCP as well.
	for _, door := range doors {
		if got := s.getWith(door, at(acmeHost)); got.Code >= 400 {
			t.Errorf("acme, %s = %d", door, got.Code)
		}
	}
	agent := at(acmeHost, map[string]string{"Remote-Auth": "oauth"})
	if got := mcpAt(s.http, agent, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","arguments":{"pages":["`+plan.ID+`"]}}}`); got.Code != http.StatusOK ||
		!strings.Contains(got.Body.String(), "merger secret") {
		t.Errorf("acme's agent reads through MCP = %d %.300s", got.Code, got.Body.String())
	}
	// The same lasting ID with Main's tenant on Main's host is Main's person, who finds nothing of acme, through MCP neither.
	if got := mcpAt(s.http, at(mainHost, map[string]string{"Remote-Auth": "oauth"}),
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","arguments":{"pages":["`+plan.ID+`"]}}}`); strings.Contains(got.Body.String(), "merger secret") {
		t.Errorf("Main's agent reads acme's page through MCP: %d", got.Code)
	}
	// A tenant the gate names for a host UnderDoc does not know is no tenant: nothing answers, and none is made.
	for _, host := range []string{"nobody." + tenantDomain, "beta." + tenantDomain} {
		if got := s.getWith("/api/state", at(host)); got.Code != http.StatusNotFound {
			t.Errorf("%s = %d", host, got.Code)
		}
	}
	tenants, err := database.Tenants(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range tenants {
		if x.ID != tenant.Main && x.ID != "acme" && x.ID != tenant.Hoster {
			t.Errorf("a tenant came about from a request: %+v", x)
		}
	}
	// Share links carry no tenant of the gate: they are open, and a Remote-Tenant changes nothing of them.
	link := decode[map[string]any](t, s.send(http.MethodPost, "/api/objects/"+plan.ID+"/links", `{"mode":"read"}`, at(acmeHost)))
	address, _ := link["url"].(string)
	if i := strings.Index(address, "/s/"); i >= 0 {
		address = address[i:]
	}
	for name, headers := range map[string]map[string]string{
		"signed out":           {"Host": acmeHost},
		"with Main's tenant":   {"Host": acmeHost, "Remote-Tenant": tenant.Main},
		"on Main's host":       {"Host": mainHost},
		"on Main's host, acme": {"Host": mainHost, "Remote-Tenant": "acme"},
	} {
		got := s.getWith(address, headers)
		if open := got.Code == http.StatusOK && strings.Contains(got.Body.String(), "merger secret"); open != (headers["Host"] == acmeHost) {
			t.Errorf("the share link %s: %d", name, got.Code)
		}
	}
}

// TestTenantsNeedTheGatesTenant: a site of many tenants takes only a gate's client that checks the tenant, and nothing of
// the gate that acts in one tenant of it alone (T-45); a site of one tenant only a client that reads none.
func TestTenantsNeedTheGatesTenant(t *testing.T) {
	s, database := withTenants(t)
	_ = s
	for name, options := range map[string]Options{
		"many, a client of one":     {DB: database, Tenants: tenant.ModeMany, GateClient: gateOf(t, account.GateConfig{})},
		"one, a client of many":     {DB: database, Tenants: tenant.ModeOne, GateClient: gateOf(t, account.GateConfig{Tenants: true})},
		"many, the account API":     {DB: database, Tenants: tenant.ModeMany, Gate: &GateAPI{App: "underdoc"}},
		"many, its service account": {DB: database, Tenants: tenant.ModeMany, GateClient: gateOf(t, account.GateConfig{Tenants: true, ServiceAccounts: []string{"4242"}})},
	} {
		if _, err := New(s.store, slog.New(slog.DiscardHandler), options); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// mcpAt posts one JSON-RPC message to the MCP endpoint of the host the headers name.
func mcpAt(handler http.Handler, headers map[string]string, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, MCPPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	if host := headers["Host"]; host != "" {
		request.Host = host
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}
