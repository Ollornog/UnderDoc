// SPDX-License-Identifier: MIT

//go:build gate

package account_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Many tenants with UnderDoc's own gate (T-116): the second part of scripts/check-gate.sh starts deploy/gate/compose.yml
// again from fresh volumes, the gate with the table [tenants] of TinySesam's template and UnderDoc with
// UNDERDOC_TENANTS=many. scripts/gate/seed_tenants.py made two tenants in the gate, acme and globex, each with one
// person; UnderDoc has acme, globex and crossed. The gate gives two hosts more to acme: crossed's workspace, which is a
// mistake of the hoster, and stray, which UnderDoc does not know. Without the stack these tests fail: a skipped test is
// not a green one.

const tenantDomain = "wiki.example.com"

// tenantFacts are what seed_tenants.py made in the gate for this run, all made up.
type tenantFacts struct {
	Password      string `json:"password"`
	SessionCookie string `json:"session_cookie"`
	Tenants       map[string]struct {
		ID      int      `json:"id"`
		Login   string   `json:"login"`
		Session string   `json:"session"`
		Key     string   `json:"key"`
		SignIn  string   `json:"sign_in"`
		Hosts   []string `json:"hosts"`
	} `json:"tenants"`
}

type tenantsStack struct {
	t       *testing.T
	facts   tenantFacts
	roots   *x509.CertPool
	connect string
}

func tenantsOfTheGate(t *testing.T) *tenantsStack {
	t.Helper()
	ca, connect, path := os.Getenv("UNDERDOC_TEST_GATE_CA"), os.Getenv("UNDERDOC_TEST_GATE_CONNECT"), os.Getenv("UNDERDOC_TEST_GATE_TENANTS")
	if ca == "" || connect == "" || path == "" {
		t.Fatal("UNDERDOC_TEST_GATE_CA, _CONNECT and _TENANTS are not set: run scripts/check-gate.sh")
	}
	pem, err := os.ReadFile(ca)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		t.Fatal("no certificate in UNDERDOC_TEST_GATE_CA")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &tenantsStack{t: t, roots: roots, connect: connect}
	if err := json.Unmarshal(raw, &s.facts); err != nil {
		t.Fatal(err)
	}
	if len(s.facts.Tenants) != 2 {
		t.Fatalf("seed_tenants.py made %d tenants, not acme and globex", len(s.facts.Tenants))
	}
	return s
}

// browser is a fresh browser: its own cookies, following redirects, every name of the stack on loopback. It refuses
// to leave the stack.
func (s *tenantsStack) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: s.roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, _ := net.SplitHostPort(addr)
			if port != "443" || (host != "auth.example.com" && host != "hoster.example.com" &&
				!strings.HasSuffix(host, ".auth.example.com") && host != tenantDomain && !strings.HasSuffix(host, "."+tenantDomain)) {
				s.t.Errorf("the browser was sent out of the stack, to %s", addr)
				return nil, net.UnknownNetworkError(addr)
			}
			return dialer.DialContext(ctx, network, s.connect)
		},
	}
	return &http.Client{Jar: jar, Transport: transport, Timeout: 30 * time.Second}
}

// withSession is a browser with the session of a tenant's person on the given sign-in host: its own (signed in before),
// or another tenant's (a stolen cookie carried over).
func (s *tenantsStack) withSession(of, signInHost string) *http.Client {
	b := s.browser()
	u, _ := url.Parse("https://" + signInHost + "/")
	b.Jar.SetCookies(u, []*http.Cookie{{Name: s.facts.SessionCookie, Value: s.facts.Tenants[of].Session, Path: "/", Secure: true}})
	return b
}

func wiki(name string) string { return "https://" + name + "." + tenantDomain }

// sameSite is a change from a page of the application itself: UnderDoc lets changes through only from its own origin.
func sameSite() map[string]string {
	return map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "same-origin"}
}

func send(t *testing.T, b *http.Client, method, target, body string, header map[string]string) answer {
	t.Helper()
	req, err := http.NewRequest(method, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := b.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return answer{status: resp.StatusCode, url: resp.Request.URL, body: string(raw), header: resp.Header}
}

// stateOf is who UnderDoc says is signed in on the host, from /api/state.
func stateOf(t *testing.T, b *http.Client, host string, header map[string]string) stateUser {
	t.Helper()
	a := call(t, b, http.MethodGet, host+"/api/state", nil, header)
	if a.status != http.StatusOK || "https://"+a.url.Host != host {
		t.Fatalf("UnderDoc's state at %s: %d at %s: %.300s", host, a.status, a.url, a.body)
	}
	var st struct {
		User stateUser `json:"user"`
	}
	if err := json.Unmarshal([]byte(a.body), &st); err != nil {
		t.Fatalf("UnderDoc's state at %s: %v: %.300s", host, err, a.body)
	}
	return st.User
}

// plant makes a team shared with the whole tenant, a page in it and a block with the secret, as the person of the
// browser, on the host of its tenant. It returns the ID of the page.
func plant(t *testing.T, b *http.Client, host, name, secret string) string {
	t.Helper()
	// The browser connects to the host first, as a page does: the gate's way there is a redirect, which a POST would not
	// survive as a POST.
	stateOf(t, b, host, nil)
	made := func(target, body string) string {
		a := send(t, b, http.MethodPost, host+target, body, sameSite())
		var node struct {
			ID string `json:"id"`
		}
		if a.status >= 400 || json.Unmarshal([]byte(a.body), &node) != nil || node.ID == "" {
			t.Fatalf("POST %s at %s: %d %.300s", target, host, a.status, a.body)
		}
		return node.ID
	}
	team := made("/api/collections", `{"title":"`+name+` team"}`)
	if a := send(t, b, http.MethodPut, host+"/api/objects/"+team+"/grants", `{"kind":"tenant","role":"edit"}`, sameSite()); a.status != http.StatusNoContent {
		t.Fatalf("sharing %s's team with its tenant: %d %.300s", name, a.status, a.body)
	}
	// The search of the stack has no search service and finds titles alone: the word it looks for is in the title.
	plan := made("/api/pages", `{"title":"`+name+` merger plan","parent":"`+team+`"}`)
	if a := send(t, b, http.MethodPost, host+"/api/pages/"+plan+"/blocks", `{"md":"`+secret+`"}`, sameSite()); a.status >= 400 {
		t.Fatalf("a block in %s: %d %.300s", name, a.status, a.body)
	}
	return plan
}

// doors are the ways into the content of a tenant: the start of the workspace with its places, a page, the search with
// its count, the people, the export, the page of an object, and MCP.
func doors(plan string) []string {
	return []string{"/api/state", "/api/doc/" + plan, "/api/search?q=merger", "/api/users", "/api/objects/" + plan + "/export", "/o/" + plan}
}

func mcpRead(plan string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read","arguments":{"pages":["` + plan + `"]}}}`
}

var mcpHeader = map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Sec-Fetch-Site": "same-origin"}

// TestTenantsOfTheBuiltInGateKeepThemApart: a person of each tenant signs in on the sign-in host of that tenant and works
// in its workspace; the two have the same lasting ID of the gate and are two people. Neither sees a place, a search hit
// or a count of the other, and the session, the automation key and the password of one are nothing on the hosts of the
// other: the gate does not let them through to UnderDoc at all.
func TestTenantsOfTheBuiltInGateKeepThemApart(t *testing.T) {
	s := tenantsOfTheGate(t)
	acme, globex := s.facts.Tenants["acme"], s.facts.Tenants["globex"]
	if acme.ID != globex.ID {
		t.Fatalf("anna of acme (%d) and gus of globex (%d) do not share the lasting ID, so their separation shows nothing", acme.ID, globex.ID)
	}
	anna, gus := s.withSession("acme", acme.SignIn), s.withSession("globex", globex.SignIn)
	// Each comes in on the workspace of their tenant through its own sign-in host, as an administrator of it.
	for who, c := range map[string]struct {
		b     *http.Client
		host  string
		login string
	}{"anna": {anna, wiki("acme"), "anna"}, "gus": {gus, wiki("globex"), "gus"}} {
		st := stateOf(t, c.b, c.host, nil)
		if st.Login != c.login || st.ID != strconv.Itoa(acme.ID) || !st.Admin {
			t.Fatalf("%s at %s: UnderDoc sees %+v", who, c.host, st)
		}
	}
	acmePlan := plant(t, anna, wiki("acme"), "Acme", "acme merger secret")
	globexPlan := plant(t, gus, wiki("globex"), "Globex", "globex merger secret")

	// Within the own tenant every door answers, with the own content and nothing of the other.
	for _, c := range []struct {
		b               *http.Client
		host, plan      string
		mine, other     string
		mineTitle, them string
	}{
		{anna, wiki("acme"), acmePlan, "acme merger secret", "globex merger secret", "Acme", "Globex"},
		{gus, wiki("globex"), globexPlan, "globex merger secret", "acme merger secret", "Globex", "Acme"},
	} {
		for _, door := range doors(c.plan) {
			a := call(t, c.b, http.MethodGet, c.host+door, nil, nil)
			if a.status != http.StatusOK || "https://"+a.url.Host != c.host {
				t.Errorf("%s%s: %d at %s", c.host, door, a.status, a.url)
			}
			if strings.Contains(a.body, c.other) || strings.Contains(a.body, c.them+" merger plan") || strings.Contains(a.body, c.them+" team") {
				t.Errorf("%s%s shows something of the other tenant: %.300s", c.host, door, a.body)
			}
		}
		if a := call(t, c.b, http.MethodGet, c.host+"/api/search?q=merger", nil, nil); !strings.Contains(a.body, c.mineTitle+" merger plan") {
			t.Errorf("the search at %s does not find its own page, so its silence on the other proves nothing: %.300s", c.host, a.body)
		}
		if a := send(t, c.b, http.MethodPost, c.host+"/mcp", mcpRead(c.plan), mcpHeader); a.status != http.StatusOK || !strings.Contains(a.body, c.mine) {
			t.Errorf("MCP at %s does not read its own page: %d %.300s", c.host, a.status, a.body)
		}
	}

	// A person of one tenant on the hosts of the other: the stolen session cookie carried to the other sign-in host, the
	// automation key, the password on the other sign-in page. The gate lets none of it through to UnderDoc, at any door.
	for _, c := range []struct {
		who, of, at, plan string
	}{{"anna", "acme", "globex", globexPlan}, {"gus", "globex", "acme", acmePlan}} {
		mine, theirs := s.facts.Tenants[c.of], s.facts.Tenants[c.at]
		host := wiki(c.at)
		ways := map[string]func() *http.Client{
			"a session of " + c.of + " at " + theirs.SignIn: func() *http.Client { return s.withSession(c.of, theirs.SignIn) },
			"a session of " + c.of + " at " + host: func() *http.Client {
				b := s.browser()
				u, _ := url.Parse(host + "/")
				b.Jar.SetCookies(u, []*http.Cookie{{Name: s.facts.SessionCookie, Value: mine.Session, Path: "/", Secure: true}})
				return b
			},
		}
		for name, browser := range ways {
			for _, door := range doors(c.plan) {
				a := call(t, browser(), http.MethodGet, host+door, nil, nil)
				if a.url.Host != theirs.SignIn || !strings.HasPrefix(a.url.Path, "/auth/login") {
					t.Errorf("%s with %s: %d at %s, not %s's sign-in", c.who, name, a.status, a.url, c.at)
				}
			}
			if a := send(t, browser(), http.MethodPost, host+"/api/pages", `{"title":"Planted"}`, sameSite()); "https://"+a.url.Host == host && a.status < 400 {
				t.Errorf("%s with %s writes in %s: %d", c.who, name, c.at, a.status)
			}
		}
		for _, door := range append(doors(c.plan), "/mcp") {
			a := call(t, s.browser(), http.MethodGet, host+door, nil, map[string]string{"Authorization": "Bearer " + mine.Key})
			if "https://"+a.url.Host == host && a.status < 400 {
				t.Errorf("the key of %s at %s%s: %d %.200s", c.who, host, door, a.status, a.body)
			}
			if strings.Contains(a.body, "merger secret") || strings.Contains(a.body, "merger plan") {
				t.Errorf("the key of %s reads %s%s", c.who, host, door)
			}
		}
		// The own key works on the own host, so the refusal above is the other tenant's.
		if a := call(t, s.browser(), http.MethodGet, wiki(c.of)+"/api/state", nil, map[string]string{"Authorization": "Bearer " + mine.Key}); a.status != http.StatusOK || !strings.Contains(a.body, `"`+c.who+`"`) {
			t.Errorf("the key of %s on its own host: %d at %s %.200s", c.who, a.status, a.url, a.body)
		}
		b := s.browser()
		page := call(t, b, http.MethodGet, host+"/", nil, nil)
		if page.url.Host != theirs.SignIn {
			t.Fatalf("%s's workspace leads to %d at %s, not its sign-in", c.at, page.status, page.url)
		}
		if a := call(t, b, http.MethodPost, page.url.String(), signInForm(t, page.body, c.who, s.facts.Password), nil); a.url.Host != theirs.SignIn {
			t.Errorf("%s signs in to %s with the password of %s: %d at %s", c.who, c.at, c.of, a.status, a.url)
		}
	}
}

// TestTenantsOfTheBuiltInGateRefuseAnotherTenant: where the gate names another tenant than UnderDoc's for a host,
// UnderDoc refuses at every door (403, its own answer, not the proxy's), whatever tenant the browser sends; a host the
// gate gives to a tenant and UnderDoc does not know is nothing (404 of UnderDoc), and a host the gate does not know is
// nothing at the gate (404). A Remote-Tenant the browser sends never decides.
func TestTenantsOfTheBuiltInGateRefuseAnotherTenant(t *testing.T) {
	s := tenantsOfTheGate(t)
	acme := s.facts.Tenants["acme"]
	anna := s.withSession("acme", acme.SignIn)
	// crossed: the gate signs anna in (the host is acme's there) and names acme; UnderDoc's tenant there is crossed, which
	// is empty: the refusal is the answer before anything is looked up. First of all, so that it is measured also where the
	// proxy passes no tenant of the gate at all, and the one the browser sends would decide.
	crossed := wiki("crossed")
	plan := "x0x0x0x0x0"
	for name, header := range map[string]map[string]string{"nothing": nil, "Remote-Tenant: crossed": {"Remote-Tenant": "crossed"}, "Remote-Tenant: acme": {"Remote-Tenant": "acme"}} {
		for _, door := range doors(plan) {
			a := call(t, anna, http.MethodGet, crossed+door, nil, header)
			if "https://"+a.url.Host != crossed || a.status != http.StatusForbidden || !strings.Contains(a.body, "Refused") {
				t.Errorf("anna at crossed%s with %s: %d at %s %.200s, not UnderDoc's refusal", door, name, a.status, a.url, a.body)
			}
		}
		h := sameSite()
		for k, v := range header {
			h[k] = v
		}
		if a := send(t, anna, http.MethodPost, crossed+"/api/collections", `{"title":"Planted"}`, h); a.status != http.StatusForbidden {
			t.Errorf("anna writes at crossed with %s: %d %.200s", name, a.status, a.body)
		}
		m := map[string]string{}
		for k, v := range mcpHeader {
			m[k] = v
		}
		for k, v := range header {
			m[k] = v
		}
		if a := send(t, anna, http.MethodPost, crossed+"/mcp", mcpRead(plan), m); a.status != http.StatusForbidden {
			t.Errorf("anna through MCP at crossed with %s: %d %.200s", name, a.status, a.body)
		}
	}
	plant(t, anna, wiki("acme"), "Acme", "acme merger secret")
	// On its own host the browser's tenant changes nothing: anna stays in acme.
	for _, forged := range []string{"globex", "crossed", "main", "acme,globex"} {
		if st := stateOf(t, anna, wiki("acme"), map[string]string{"Remote-Tenant": forged}); st.Login != "anna" {
			t.Errorf("Remote-Tenant: %s at acme: UnderDoc sees %+v", forged, st)
		}
	}
	// stray: the gate signs anna in, UnderDoc knows no tenant there.
	if a := call(t, anna, http.MethodGet, wiki("stray")+"/api/state", nil, nil); a.url.Host != "stray."+tenantDomain || a.status != http.StatusNotFound || !strings.Contains(a.body, "Nothing here") {
		t.Errorf("anna at stray, a host UnderDoc does not know: %d at %s %.200s", a.status, a.url, a.body)
	}
	// nobody: a host Caddy serves and neither the gate nor UnderDoc knows; the gate answers it.
	if a := call(t, anna, http.MethodGet, wiki("nobody")+"/api/state", nil, nil); a.status != http.StatusNotFound || strings.Contains(a.body, "Nothing here") {
		t.Errorf("a host of no tenant: %d at %s %.200s", a.status, a.url, a.body)
	}
	// Beside Caddy, a peer that names a tenant and a person is nobody.
	direct := os.Getenv("UNDERDOC_TEST_DIRECT")
	if direct == "" {
		t.Fatal("UNDERDOC_TEST_DIRECT is not set: scripts/check-gate.sh names UnderDoc's address in the edge network")
	}
	req, err := http.NewRequest(http.MethodGet, direct+"/api/state", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "acme." + tenantDomain
	for k, v := range map[string]string{"Remote-User": "anna", "Remote-Id": strconv.Itoa(acme.ID), "Remote-Groups": "underdoc-admin",
		"Remote-Auth": "session", "Remote-Kind": "user", "Remote-Tenant": "acme"} {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("UnderDoc is not reached beside Caddy: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("a peer beside Caddy with acme's tenant is believed: %d", resp.StatusCode)
	}
}
