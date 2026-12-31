// SPDX-License-Identifier: MIT

//go:build gate

package account_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// UnderDoc with its own gate (T-39): deploy/gate/compose.yml as it is shipped, started by scripts/check-gate.sh with
// the published images of TinySesam and its Caddy, UnderDoc built from this checkout, and the provider block of
// deploy/gate/tinysesam.toml switched on against a made-up provider (scripts/gate/idp.py). The test plays the browser
// over TLS: it reaches Caddy on loopback while the names and the certificates are those of the stack. Without the stack
// this test fails: a skipped test is not a green one.

const (
	authHost = "auth.example.com"
	wikiHost = "wiki.example.com"
)

// stackFacts are what scripts/gate/seed.py made in the gate for this run, all made up.
type stackFacts struct {
	Key           string            `json:"key"`
	Password      string            `json:"password"`
	Lead          int               `json:"lead"`
	Boss          int               `json:"boss"`
	Outsider      int               `json:"outsider"`
	Keeper        int               `json:"keeper"`
	SessionCookie string            `json:"session_cookie"`
	Sessions      map[string]string `json:"sessions"`
}

type stack struct {
	t     *testing.T
	facts stackFacts
	roots *x509.CertPool
	dial  map[string]string
}

func builtInGate(t *testing.T) *stack {
	t.Helper()
	ca, connect, idp, path := os.Getenv("UNDERDOC_TEST_GATE_CA"), os.Getenv("UNDERDOC_TEST_GATE_CONNECT"),
		os.Getenv("UNDERDOC_TEST_IDP_CONNECT"), os.Getenv("UNDERDOC_TEST_GATE_FACTS")
	if ca == "" || connect == "" || idp == "" || path == "" {
		t.Fatal("UNDERDOC_TEST_GATE_CA, _CONNECT, UNDERDOC_TEST_IDP_CONNECT and UNDERDOC_TEST_GATE_FACTS are not set: run scripts/check-gate.sh")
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
	s := &stack{t: t, roots: roots, dial: map[string]string{authHost + ":443": connect, wikiHost + ":443": connect, "idp:9000": idp}}
	if err := json.Unmarshal(raw, &s.facts); err != nil {
		t.Fatal(err)
	}
	return s
}

// browser is a fresh browser: its own cookies, following redirects as a browser does, every name of the stack on
// loopback. It refuses to leave the stack.
func (s *stack) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: s.roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			to, ok := s.dial[addr]
			if !ok {
				s.t.Errorf("the browser was sent out of the stack, to %s", addr)
				return nil, net.UnknownNetworkError(addr)
			}
			return dialer.DialContext(ctx, network, to)
		},
	}
	return &http.Client{Jar: jar, Transport: transport, Timeout: 30 * time.Second}
}

// withSession is a browser signed in to the gate with a session of seed.py, as if that person had signed in before.
func (s *stack) withSession(who string) *http.Client {
	b := s.browser()
	u, _ := url.Parse("https://" + authHost + "/")
	b.Jar.SetCookies(u, []*http.Cookie{{Name: s.facts.SessionCookie, Value: s.facts.Sessions[who], Path: "/", Secure: true}})
	return b
}

type answer struct {
	status int
	url    *url.URL
	body   string
	header http.Header
}

func call(t *testing.T, b *http.Client, method, target string, form url.Values, header map[string]string) answer {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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

// stateUser is who UnderDoc says is signed in, from the start of the workspace (/api/state).
type stateUser struct {
	ID       string   `json:"id"`
	Login    string   `json:"login"`
	Name     string   `json:"name"`
	Groups   []string `json:"groups"`
	Admin    bool     `json:"admin"`
	Agent    bool     `json:"agent"`
	Delegate bool     `json:"delegate"`
	Accounts bool     `json:"accounts"`
}

func (s *stack) state(b *http.Client, header map[string]string) stateUser {
	s.t.Helper()
	a := call(s.t, b, http.MethodGet, "https://"+wikiHost+"/api/state", nil, header)
	if a.status != http.StatusOK || a.url.Host != wikiHost {
		s.t.Fatalf("UnderDoc's state: %d at %s: %.300s", a.status, a.url, a.body)
	}
	var st struct {
		User stateUser `json:"user"`
	}
	if err := json.Unmarshal([]byte(a.body), &st); err != nil {
		s.t.Fatalf("UnderDoc's state: %v: %.300s", err, a.body)
	}
	return st.User
}

var hiddenInput = regexp.MustCompile(`<input type=hidden name=([A-Za-z_]+) value='([^']*)'>`)

// signInForm is what the sign-in form of a page sends besides the login and the password: its hidden fields (the
// address to go on to, the CSRF token).
func signInForm(t *testing.T, body, login, password string) url.Values {
	t.Helper()
	form := url.Values{"username": {login}, "password": {password}}
	for _, m := range hiddenInput.FindAllStringSubmatch(body, -1) {
		if form.Get(m[1]) == "" {
			form.Set(m[1], html.UnescapeString(m[2]))
		}
	}
	if form.Get("_csrf") == "" {
		t.Fatalf("the sign-in page has no form: %.400s", body)
	}
	return form
}

// signInPage follows UnderDoc's address to the sign-in page of the gate, as a browser without a session does.
func (s *stack) signInPage(b *http.Client) answer {
	s.t.Helper()
	a := call(s.t, b, http.MethodGet, "https://"+wikiHost+"/", nil, nil)
	if a.status != http.StatusOK || a.url.Host != authHost || !strings.HasPrefix(a.url.Path, "/auth/login") {
		s.t.Fatalf("without a session UnderDoc's address leads to %d at %s, not the gate's sign-in", a.status, a.url)
	}
	return a
}

// TestTheBuiltInGateBelievesCaddyAlone: UnderDoc takes the gate's headers from Caddy's address alone, not from its
// network, whose gateway is this machine. Anything here reaches UnderDoc through the bridge, beside Caddy, with every
// header of an administrator; it gets nobody (found in the review of T-39).
func TestTheBuiltInGateBelievesCaddyAlone(t *testing.T) {
	s := builtInGate(t)
	direct := os.Getenv("UNDERDOC_TEST_DIRECT")
	if direct == "" {
		t.Fatal("UNDERDOC_TEST_DIRECT is not set: scripts/check-gate.sh names UnderDoc's address in the edge network")
	}
	req, err := http.NewRequest(http.MethodGet, direct+"/api/state", nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"Remote-User": "boss", "Remote-Id": strconv.Itoa(s.facts.Boss), "Remote-Groups": "underdoc-admin",
		"Remote-Auth": "session", "Remote-Kind": "user", "Remote-Name": "Boss", "Remote-Permissions": "underdoc.administer"} {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		// Not reached proves nothing: the bridge reaches every container from here.
		t.Fatalf("UnderDoc is not reached beside Caddy: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || strings.Contains(string(body), `"admin"`) {
		t.Errorf("a peer beside Caddy is believed: %d %.300s", resp.StatusCode, body)
	}
}

// TestTheBuiltInGateKeepsTheDoorShut: nobody reaches UnderDoc without the gate, whatever the browser sends; only the
// paths of share links and what their page loads are open, and there nobody is signed in.
func TestTheBuiltInGateKeepsTheDoorShut(t *testing.T) {
	s := builtInGate(t)
	forged := map[string]string{"Remote-User": "boss", "Remote-Id": strconv.Itoa(s.facts.Boss), "Remote-Groups": "underdoc-admin",
		"Remote-Auth": "session", "Remote-Kind": "user"}
	for _, path := range []string{"/", "/api/state", "/o/anything", "/api/users"} {
		for name, header := range map[string]map[string]string{"nothing": nil, "forged headers": forged} {
			a := call(t, s.browser(), http.MethodGet, "https://"+wikiHost+path, nil, header)
			if a.url.Host != authHost || !strings.HasPrefix(a.url.Path, "/auth/login") {
				t.Errorf("%s with %s reached %d at %s, not the gate's sign-in", path, name, a.status, a.url)
			}
		}
	}
	// A share link answers without a sign-in, from UnderDoc itself; an unknown token is nothing there. Forged headers
	// sign nobody in on that path.
	a := call(t, s.browser(), http.MethodGet, "https://"+wikiHost+"/s/"+strings.Repeat("x", 43), nil, forged)
	if a.url.Host != wikiHost || a.status != http.StatusNotFound {
		t.Errorf("a share link without a sign-in: %d at %s", a.status, a.url)
	}
	a = call(t, s.browser(), http.MethodGet, "https://"+wikiHost+"/favicon.ico", nil, nil)
	if a.url.Host != wikiHost || a.status != http.StatusOK {
		t.Errorf("the icon of a share page: %d at %s", a.status, a.url)
	}
	// A path that climbs out of the open part is not open.
	a = call(t, s.browser(), http.MethodGet, "https://"+wikiHost+"/s/%2e%2e/api/state", nil, forged)
	if a.url.Host != authHost {
		t.Errorf("a path that climbs out of /s/ reached %d at %s", a.status, a.url)
	}
}

// TestTheBuiltInGateSignsInLocalAccounts: a local account of the gate signs in with its password on the gate's page,
// comes back to UnderDoc through the connection of its host, and UnderDoc takes the person and the role of the app
// from the gate alone, whatever the browser forges.
func TestTheBuiltInGateSignsInLocalAccounts(t *testing.T) {
	s := builtInGate(t)
	b := s.browser()
	page := s.signInPage(b)
	if !strings.Contains(page.body, "name=password") || !strings.Contains(page.body, "/auth/oidc/start") {
		t.Errorf("the sign-in page does not offer the password and the provider side by side: %.400s", page.body)
	}
	a := call(t, b, http.MethodPost, page.url.String(), signInForm(t, page.body, "boss", s.facts.Password), nil)
	if a.status != http.StatusOK || a.url.Host != wikiHost {
		t.Fatalf("after the sign-in: %d at %s: %.300s", a.status, a.url, a.body)
	}
	boss := s.state(b, map[string]string{"Remote-Id": strconv.Itoa(s.facts.Lead), "Remote-Groups": "", "Remote-Auth": "apikey"})
	if boss.ID != strconv.Itoa(s.facts.Boss) || boss.Login != "boss" || !boss.Admin || boss.Agent || !slices.Contains(boss.Groups, "underdoc-admin") {
		t.Errorf("UnderDoc sees %+v, not the administrator boss of the gate", boss)
	}
	// With the account API of the gate on (its start checked the key of svc-underdoc), an administrator manages accounts.
	if !boss.Accounts {
		t.Errorf("the administrator may not manage accounts through the gate: %+v", boss)
	}
	// Someone with a session of the gate and no role of the app comes in as a person, no administrator, whatever the
	// browser says of the roles.
	lead := s.state(s.withSession("lead"), map[string]string{"Remote-Groups": "underdoc-admin", "Remote-Id": strconv.Itoa(s.facts.Boss)})
	if lead.ID != strconv.Itoa(s.facts.Lead) || lead.Admin || lead.Agent {
		t.Errorf("UnderDoc sees %+v, not lead without a role of administrators", lead)
	}
	// The levels follow the gate's permissions here (T-98): keeper is an administrator by a permission alone, through
	// a role that names none, and a Remote-Permissions the browser sends never reaches UnderDoc (the proxy strips it).
	keeper := s.state(s.withSession("keeper"), nil)
	if keeper.ID != strconv.Itoa(s.facts.Keeper) || !keeper.Admin || slices.Contains(keeper.Groups, "underdoc-admin") {
		t.Errorf("UnderDoc sees %+v, not keeper, an administrator by the permission", keeper)
	}
	forged := s.state(s.withSession("lead"), map[string]string{"Remote-Permissions": "underdoc.administer,underdoc.accounts"})
	if forged.Admin || forged.Delegate {
		t.Errorf("lead's browser forges the permissions of administrators: %+v", forged)
	}
	// A wrong password stays at the gate.
	b = s.browser()
	page = s.signInPage(b)
	a = call(t, b, http.MethodPost, page.url.String(), signInForm(t, page.body, "boss", s.facts.Password+"x"), nil)
	if a.url.Host == wikiHost {
		t.Errorf("a wrong password reached UnderDoc: %d at %s", a.status, a.url)
	}
}

// TestTheBuiltInGateSignsInThroughAProvider: a person of the OpenID Connect provider signs in on the same page, the
// group of the provider (wiki-spaces) becomes the role of the app
// (underdoc-spaces), and UnderDoc takes the person by the lasting ID of the gate.
func TestTheBuiltInGateSignsInThroughAProvider(t *testing.T) {
	s := builtInGate(t)
	b := s.browser()
	page := s.signInPage(b)
	start := "https://" + authHost + "/auth/oidc/start"
	if next := page.url.Query().Get("next"); next != "" {
		start += "?next=" + url.QueryEscape(next)
	}
	a := call(t, b, http.MethodGet, start, nil, nil)
	if a.url.Host != wikiHost {
		t.Fatalf("after the provider: %d at %s: %.300s", a.status, a.url, a.body)
	}
	kim := s.state(b, nil)
	if kim.Login != "kim" || kim.Name != "Kim Example" || kim.Admin || kim.Agent || !slices.Contains(kim.Groups, "underdoc-spaces") {
		t.Errorf("UnderDoc sees %+v, not kim of the provider with the role underdoc-spaces", kim)
	}
	for _, id := range []int{s.facts.Lead, s.facts.Boss, s.facts.Outsider} {
		if kim.ID == strconv.Itoa(id) {
			t.Errorf("kim of the provider came into the local account %d", id)
		}
	}
}
