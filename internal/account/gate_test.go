// SPDX-License-Identifier: MIT

package account

import (
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/account/gatetest"
)

// newGate is a gate of cfg, in header mode where cfg names no mode (the default is signed mode).
func newGate(t *testing.T, cfg GateConfig) *Gate {
	t.Helper()
	if cfg.Mode == "" {
		cfg.Mode = GateHeader
	}
	g, err := NewGate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// request carries the headers a proxy of the gate sets, the way it reaches UnderDoc: from the proxy's address.
func request(headers map[string]string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:40000"
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	return r
}

func person(extra map[string]string) map[string]string {
	h := map[string]string{"Remote-User": "anna", "Remote-Id": "7", "Remote-Name": "Anna Berg", "Remote-Email": "anna@example.com",
		"Remote-Groups": "editors, ops,editors", "Remote-Auth": "session", "Remote-Kind": "user"}
	for k, v := range extra {
		if v == "-" {
			delete(h, k)
			continue
		}
		h[k] = v
	}
	return h
}

func TestGateReadsThePerson(t *testing.T) {
	g := newGate(t, GateConfig{})
	user, err := g.Identify(request(person(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "7" || user.RemoteID != "7" || user.Login != "anna" || user.Name != "Anna Berg" || user.Email != "anna@example.com" ||
		!slices.Equal(user.Groups, []string{"editors", "ops"}) || user.AuthKind != AuthSession || user.Kind != KindPerson ||
		user.GateKind != "user" || user.Admin || user.Agent() {
		t.Fatalf("%+v", user)
	}
	if user, _ := g.Identify(request(person(map[string]string{"Remote-Name": "-"}))); user.Name != "anna" {
		t.Errorf("without a name the login stands in: %+v", user)
	}
	if _, err := g.Identify(request(nil)); !errors.Is(err, tinysesam.ErrUnauthenticated) {
		t.Errorf("no headers: %v", err)
	}
}

// A person is bound by the lasting ID of the gate alone (ADR-35): without one nobody signs in, and the ID is a number.
func TestGateNeedsTheLastingID(t *testing.T) {
	g := newGate(t, GateConfig{})
	if _, err := g.Identify(request(person(map[string]string{"Remote-Id": "-"}))); !errors.Is(err, ErrNoID) {
		t.Errorf("without Remote-Id: %v", err)
	}
	if _, err := g.Identify(request(person(map[string]string{"Remote-Id": "u-7"}))); !errors.Is(err, tinysesam.ErrHeader) {
		t.Errorf("an ID that is no number: %v", err)
	}
}

// The way of signing in comes only from the client's result: exactly "session" is a session, anything else an agent.
func TestGateAuthKind(t *testing.T) {
	g := newGate(t, GateConfig{})
	for value, agent := range map[string]bool{"session": false, "oauth": true, "apikey": true, "app-password": true, "Session": true,
		" session": true, "-": true, "magic": true} {
		user, err := g.Identify(request(person(map[string]string{"Remote-Auth": value})))
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		if user.Agent() != agent {
			t.Errorf("Remote-Auth %q: agent %v, want %v (%q)", value, user.Agent(), agent, user.AuthKind)
		}
	}
	// A browser that adds its own Remote-Auth to the one of the proxy sends two: refused, never the better one.
	r := request(person(map[string]string{"Remote-Auth": "oauth"}))
	r.Header.Add("Remote-Auth", "session")
	if _, err := g.Identify(r); !errors.Is(err, tinysesam.ErrHeader) {
		t.Errorf("two Remote-Auth: %v", err)
	}
}

// Remote-Kind is required (ADR-32, B-3): the gate's proxies set it on every request and remove what the browser sent.
// A missing, empty or unknown kind is refused. KindLegacy (UNDERDOC_GATE_KIND=legacy) is the explicit way back for a
// proxy that does not set it yet: a missing kind is filled in as user and kept as unknown; an unknown one stays refused.
func TestGateKind(t *testing.T) {
	g := newGate(t, GateConfig{})
	if !g.KindRequired() {
		t.Error("required by default")
	}
	for name, kind := range map[string]string{"missing": "-", "empty": "", "unknown": "robot", "in capitals": "USER", "with a space": "user "} {
		if _, err := g.Identify(request(person(map[string]string{"Remote-Kind": kind}))); !errors.Is(err, tinysesam.ErrHeader) {
			t.Errorf("a %s Remote-Kind is refused: %v", name, err)
		}
	}
	if user, err := g.Identify(request(person(nil))); err != nil || user.GateKind != "user" || user.Kind != KindPerson || user.Agent() {
		t.Errorf("a person in a session is one: %+v %v", user, err)
	}
	if _, err := g.Identify(request(person(map[string]string{"Remote-Kind": "service", "Remote-Auth": "session"}))); err == nil {
		t.Error("a service account has no session")
	}

	legacy := newGate(t, GateConfig{KindLegacy: true})
	if legacy.KindRequired() {
		t.Error("the way back is the setting")
	}
	user, err := legacy.Identify(request(person(map[string]string{"Remote-Kind": "-", "Remote-Auth": "oauth"})))
	if err != nil || user.GateKind != "" || user.Kind != KindPerson || !user.Agent() {
		t.Fatalf("the way back, without Remote-Kind: %+v %v", user, err)
	}
	if user, err := legacy.Identify(request(person(map[string]string{"Remote-Kind": ""}))); err != nil || user.GateKind != "" || user.Agent() {
		t.Errorf("the way back, an empty Remote-Kind is none: %+v %v", user, err)
	}
	if _, err := legacy.Identify(request(person(map[string]string{"Remote-Kind": "robot"}))); !errors.Is(err, tinysesam.ErrHeader) {
		t.Errorf("the way back, an unknown kind: %v", err)
	}
	if _, err := NewGate(GateConfig{Mode: GateToken, KindLegacy: true, Issuer: gatetest.Issuer, Audience: gatetest.Audience,
		Keys: []string{gatetest.PublicKey()}}); err == nil {
		t.Error("the way back in token mode")
	}
}

// A service account comes in only with a lasting ID an administrator allowed, and is then always one: an agent (B-3).
// With the way back or without, refusing one can only make a request weaker; an allowed ID is a service account whatever
// kind a proxy passes on.
func TestGateServiceAccounts(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		required := !legacy
		g := newGate(t, GateConfig{KindLegacy: legacy, ServiceAccounts: []string{"42"}})
		if _, err := g.Identify(request(person(map[string]string{"Remote-Kind": "service", "Remote-Auth": "apikey"}))); !errors.Is(err, ErrService) {
			t.Errorf("required=%v: a service account nobody allowed: %v", required, err)
		}
		user, err := g.Identify(request(person(map[string]string{"Remote-Id": "42", "Remote-Kind": "service", "Remote-Auth": "apikey"})))
		if err != nil || user.Kind != KindService || !user.Agent() || user.GateKind != "service" {
			t.Errorf("required=%v: an allowed service account is one, and an agent: %+v %v", required, user, err)
		}
		user, err = g.Identify(request(person(map[string]string{"Remote-Id": "42", "Remote-Kind": "user", "Remote-Auth": "session",
			"Remote-Groups": "underdoc-admin,underdoc-spaces"})))
		if err != nil || user.Kind != KindService || !user.Agent() {
			t.Errorf("required=%v: an allowed ID passed on as a person in a session is still a service account: %+v %v", required, user, err)
		}
		// The roles of the app make no administrator and no maker of spaces of a service account (B-4).
		if user.Admin || user.Spaces {
			t.Errorf("required=%v: a service account with the roles of the app administers or makes spaces: %+v", required, user)
		}
	}
	// The way back takes a request without Remote-Kind as a person's: a service account nobody allowed comes in as a
	// person there, as the warning at the start says; an allowed one stays a service account (B-4).
	legacy := newGate(t, GateConfig{KindLegacy: true, ServiceAccounts: []string{"42"}})
	unlisted := person(map[string]string{"Remote-Id": "43", "Remote-Auth": "apikey"})
	delete(unlisted, "Remote-Kind")
	if user, err := legacy.Identify(request(unlisted)); err != nil || user.Kind != KindPerson || user.GateKind != "" {
		t.Errorf("the way back, an unlisted ID without Remote-Kind: %+v %v", user, err)
	}
	listed := person(map[string]string{"Remote-Id": "42", "Remote-Auth": "apikey", "Remote-Groups": "underdoc-admin"})
	delete(listed, "Remote-Kind")
	if user, err := legacy.Identify(request(listed)); err != nil || user.Kind != KindService || user.Admin {
		t.Errorf("the way back, an allowed ID without Remote-Kind: %+v %v", user, err)
	}
	for _, bad := range []string{"svc", "4 2", "-1"} {
		if _, err := NewGate(GateConfig{Mode: GateHeader, ServiceAccounts: []string{bad}}); err == nil {
			t.Errorf("a service account named %q", bad)
		}
	}
}

// The role of the app to create spaces is read like the administrator's, compared exactly (ADR-35, B-3).
func TestGateSpacesRole(t *testing.T) {
	g := newGate(t, GateConfig{})
	if user, _ := g.Identify(request(person(map[string]string{"Remote-Groups": "underdoc-spaces"}))); !user.Spaces || user.Admin {
		t.Errorf("the default role: %+v", user)
	}
	if user, _ := g.Identify(request(person(map[string]string{"Remote-Groups": "Underdoc-Spaces, underdoc-spaces-x"}))); user.Spaces {
		t.Errorf("compared exactly: %+v", user)
	}
	own := newGate(t, GateConfig{SpacesRole: "wiki-spaces"})
	if user, _ := own.Identify(request(person(map[string]string{"Remote-Groups": "wiki-spaces"}))); !user.Spaces || own.SpacesRole() != "wiki-spaces" {
		t.Errorf("a role of its own: %+v", user)
	}
	if _, err := NewGate(GateConfig{Mode: GateHeader, SpacesRole: "admin"}); err == nil {
		t.Error("the gate's own administrator creates spaces")
	}
}

// Only the role of the app makes an administrator, compared exactly; the gate's own administrator never does (ADR-35).
func TestGateAdminRole(t *testing.T) {
	if _, err := NewGate(GateConfig{Mode: GateHeader, AdminRole: "admin"}); err == nil {
		t.Error("the gate's own administrator as the role of the app")
	}
	g := newGate(t, GateConfig{})
	for groups, admin := range map[string]bool{"underdoc-admin": true, "ops, underdoc-admin": true, "admin": false, "Underdoc-Admin": false,
		"underdoc-admins": false, "underdoc-admin ": true, "": false} {
		user, err := g.Identify(request(person(map[string]string{"Remote-Groups": groups})))
		if err != nil {
			t.Fatal(err)
		}
		if user.Admin != admin {
			t.Errorf("groups %q: admin %v", groups, user.Admin)
		}
	}
	other := newGate(t, GateConfig{AdminRole: "wiki-admins"})
	if user, _ := other.Identify(request(person(map[string]string{"Remote-Groups": "wiki-admins"}))); !user.Admin {
		t.Error("a role of its own")
	}
}

// Only the proxy of the gate may set the headers: from any other address they are refused, whatever they say.
func TestGateTrustsTheProxyAlone(t *testing.T) {
	g := newGate(t, GateConfig{Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}})
	if _, err := g.Identify(request(person(nil))); err != nil {
		t.Fatal(err)
	}
	past := request(person(map[string]string{"Remote-Groups": "underdoc-admin"}))
	past.RemoteAddr = "198.51.100.9:5555"
	if _, err := g.Identify(past); !errors.Is(err, tinysesam.ErrUntrustedPeer) {
		t.Errorf("headers from past the gate: %v", err)
	}
}

// The gate may rename its headers; then the default names count for nothing.
func TestGateRenamedHeaders(t *testing.T) {
	g := newGate(t, GateConfig{Headers: tinysesam.HeaderNames{User: "X-Gate-User", ID: "X-Gate-Id", Auth: "X-Gate-Auth", Kind: "X-Gate-Kind"}})
	r := request(map[string]string{"X-Gate-User": "anna", "X-Gate-Id": "7", "X-Gate-Auth": "session", "X-Gate-Kind": "user"})
	user, err := g.Identify(r)
	if err != nil || user.RemoteID != "7" || user.Agent() {
		t.Fatalf("%+v %v", user, err)
	}
	if _, err := g.Identify(request(person(nil))); !errors.Is(err, tinysesam.ErrUnauthenticated) {
		t.Errorf("the default names after a rename: %v", err)
	}
}

func tokenGate(t *testing.T) *Gate {
	return newGate(t, GateConfig{Mode: GateToken, Issuer: gatetest.Issuer, Audience: gatetest.Audience, Keys: []string{gatetest.PublicKey()}})
}

func withToken(token string, headers map[string]string) *http.Request {
	r := request(headers)
	r.AddCookie(&http.Cookie{Name: tinysesam.DefaultGateCookie, Value: token})
	return r
}

// In token mode the signed token alone counts: Remote headers say nothing, and the kind of account is signed.
func TestGateToken(t *testing.T) {
	g := tokenGate(t)
	user, err := g.Identify(withToken(gatetest.Token("7", map[string]any{"ts_auth": "oauth", "ts_groups": "underdoc-admin"}),
		map[string]string{"Remote-Auth": "session", "Remote-User": "root", "Remote-Id": "1"}))
	if err != nil {
		t.Fatal(err)
	}
	if user.RemoteID != "7" || user.Login != "user7" || !user.Agent() || user.AuthKind != AuthOAuth {
		t.Errorf("an agent's token with Remote-Auth: session in a header: %+v", user)
	}
	// A token of a gate before 0.26.3 has no ts_auth: an agent until it expires.
	if user, err := g.Identify(withToken(gatetest.Token("7", map[string]any{"ts_auth": nil}), nil)); err != nil || !user.Agent() {
		t.Errorf("without ts_auth: %+v %v", user, err)
	}
	if _, err := g.Identify(withToken(gatetest.Token("8", map[string]any{"ts_kind": "service", "ts_auth": "apikey"}), nil)); !errors.Is(err, ErrService) {
		t.Errorf("a signed service account nobody allowed: %v", err)
	}
	allowed := newGate(t, GateConfig{Mode: GateToken, Issuer: gatetest.Issuer, Audience: gatetest.Audience, Keys: []string{gatetest.PublicKey()},
		ServiceAccounts: []string{"8"}})
	if user, err := allowed.Identify(withToken(gatetest.Token("8", map[string]any{"ts_kind": "service", "ts_auth": "apikey"}), nil)); err != nil ||
		user.Kind != KindService || !user.Agent() {
		t.Errorf("an allowed signed service account is one, an agent: %+v %v", user, err)
	}
	if _, err := g.Identify(withToken(gatetest.Token("7", map[string]any{"ts_kind": nil}), nil)); err == nil {
		t.Error("a token without ts_kind")
	}
	if _, err := g.Identify(request(person(nil))); err == nil {
		t.Error("headers without a token")
	}
	stranger := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	forged := gatetest.SignWith(stranger, map[string]any{"iss": gatetest.Issuer, "aud": gatetest.Audience, "sub": "7"})
	if _, err := g.Identify(withToken(forged, nil)); !errors.Is(err, tinysesam.ErrKid) {
		t.Errorf("a token signed by another key: %v", err)
	}
	if _, err := g.Identify(withToken(gatetest.Token("7", map[string]any{"aud": "other.example.com"}), nil)); !errors.Is(err, tinysesam.ErrAudience) {
		t.Errorf("a token for another app: %v", err)
	}
}

func TestGateConfiguration(t *testing.T) {
	for name, cfg := range map[string]GateConfig{
		"unknown mode":           {Mode: "cookie"},
		"token without keys":     {Mode: GateToken, Issuer: gatetest.Issuer, Audience: gatetest.Audience},
		"token without issuer":   {Mode: GateToken, Audience: gatetest.Audience, Keys: []string{gatetest.PublicKey()}},
		"header with a token":    {Mode: GateHeader, Issuer: gatetest.Issuer},
		"token with proxies":     {Mode: GateToken, Issuer: gatetest.Issuer, Audience: gatetest.Audience, Keys: []string{gatetest.PublicKey()}, Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}},
		"two equal header names": {Mode: GateHeader, Headers: tinysesam.HeaderNames{User: "Remote-Id"}},
	} {
		if _, err := NewGate(cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Signed mode is the default: a gate that names no mode believes the Remote headers only with the identity token, and
// without its issuer, audience or keys it stops the start with the settings named, never falling back to header mode.
func TestGateSignedByDefault(t *testing.T) {
	keys := []string{gatetest.PublicKey()}
	for name, cfg := range map[string]GateConfig{
		"nothing":               {},
		"no issuer":             {Audience: gatetest.Audience, Keys: keys},
		"no audience":           {Issuer: gatetest.Issuer, Keys: keys},
		"no keys":               {Issuer: gatetest.Issuer, Audience: gatetest.Audience},
		"proxies, nothing else": {Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}},
	} {
		if _, err := NewGate(cfg); err == nil || !strings.Contains(err.Error(), "UNDERDOC_GATE_ISSUER") || !strings.Contains(err.Error(), "UNDERDOC_GATE_JWKS_URL") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Not newGate, which names header mode where cfg names none.
	g, err := NewGate(GateConfig{Issuer: gatetest.Issuer, Audience: gatetest.Audience, Keys: keys})
	if err != nil || g.Mode() != GateSigned {
		t.Fatalf("no mode: %v", err)
	}
	if _, err := g.Identify(request(person(nil))); !errors.Is(err, tinysesam.ErrHeaderMismatch) {
		t.Errorf("the Remote headers without a token: %v", err)
	}
	if user, err := g.Identify(signed(person(nil), nil)); err != nil || user.RemoteID != "7" {
		t.Errorf("the headers with their token: %+v %v", user, err)
	}
	// Many tenants take no audience, and the key set instead of the keys.
	if _, err := NewGate(GateConfig{Tenants: true, Issuer: "https://auth.example.com", TenantIssuer: "https://{tenant}.auth.example.com",
		JWKSURL: "https://auth.example.com/auth/identity/jwks.json"}); err != nil {
		t.Errorf("many tenants by default: %v", err)
	}
}

// The delegated administrator (T-33): the role of the app makes one of a person, never of a service account, and its
// permissions hold for a person in a session only, never for an agent.
func TestTheDelegatedAdministratorRole(t *testing.T) {
	g := newGate(t, GateConfig{ServiceAccounts: []string{"42"}})
	user, err := g.Identify(request(person(map[string]string{"Remote-Groups": "underdoc-delegate"})))
	if err != nil || !user.Delegate || user.Admin || !user.Has(PermAccounts) || !user.Has(PermArchiveGroups) || user.Has(PermAdminister) {
		t.Errorf("a person with the delegate's role: %+v %v", user, err)
	}
	user.AuthKind = AuthOAuth
	if user.Has(PermAccounts) || user.Has(PermArchiveGroups) {
		t.Error("the agent of a delegated administrator holds its permissions")
	}
	service, err := g.Identify(request(person(map[string]string{"Remote-Id": "42", "Remote-Kind": "user", "Remote-Auth": "session",
		"Remote-Groups": "underdoc-delegate"})))
	if err != nil || service.Delegate {
		t.Errorf("a service account with the delegate's role is one: %+v %v", service, err)
	}
	admin := User{Admin: true, AuthKind: AuthSession}
	if !admin.Has(PermAccounts) || !admin.Has(PermArchiveGroups) || !admin.Has(PermAdminister) {
		t.Error("an administrator lacks a permission")
	}
	if _, err := NewGate(GateConfig{Mode: GateHeader, DelegateRole: "admin"}); err == nil {
		t.Error("the gate's own admin as the delegate's role")
	}
	if _, err := NewGate(GateConfig{Mode: GateHeader, DelegateRole: "underdoc-admin"}); err == nil {
		t.Error("the administrator's role as the delegate's role")
	}
	// B-7: who creates spaces is no delegate.
	if _, err := NewGate(GateConfig{Mode: GateHeader, DelegateRole: DefaultSpacesRole}); err == nil {
		t.Error("the role to create spaces as the delegate's role")
	}
	if _, err := NewGate(GateConfig{Mode: GateHeader, DelegateRole: "staff", SpacesRole: "staff"}); err == nil {
		t.Error("one role for the delegate and for who creates spaces")
	}
}

// The gate's permissions of the app (T-98): where they are on, they alone make the two levels of administration, compared
// exactly, and the roles of administrators make nothing; where they are off, the default, a Remote-Permissions makes
// nothing, since a proxy older than the permissions passes one a client sends on.
func TestTheGatePermissions(t *testing.T) {
	on := newGate(t, GateConfig{Permissions: true, ServiceAccounts: []string{"42"}})
	off := newGate(t, GateConfig{})
	for _, c := range []struct {
		groups, perms     string
		admin, delegate   bool
		offAdmin, offDele bool
	}{
		{"", "underdoc.administer", true, false, false, false},
		{"", "underdoc.accounts", false, true, false, false},
		{"", "underdoc.administer,underdoc.accounts", true, true, false, false},
		{"underdoc-admin", "", false, false, true, false},
		{"underdoc-delegate", "", false, false, false, true},
		{"underdoc-admin,underdoc-delegate", "underdoc.read", false, false, true, true},
		{"", "Underdoc.Administer", false, false, false, false},
		{"", "underdoc.administer.all", false, false, false, false},
		{"", "underdoc.*", false, false, false, false},
		{"", "administer", false, false, false, false},
		{"underdoc.administer", "", false, false, false, false},
	} {
		h := person(map[string]string{"Remote-Groups": c.groups, "Remote-Permissions": c.perms})
		user, err := on.Identify(request(h))
		if err != nil {
			t.Fatal(err)
		}
		if user.Admin != c.admin || user.Delegate != c.delegate {
			t.Errorf("on, groups %q, permissions %q: admin %v, delegate %v", c.groups, c.perms, user.Admin, user.Delegate)
		}
		if user.Has(PermAdminister) != c.admin || user.Has(PermAccounts) != (c.admin || c.delegate) {
			t.Errorf("on, groups %q, permissions %q: what the user may does not follow", c.groups, c.perms)
		}
		if user, _ = off.Identify(request(h)); user.Admin != c.offAdmin || user.Delegate != c.offDele {
			t.Errorf("off, groups %q, permissions %q: admin %v, delegate %v", c.groups, c.perms, user.Admin, user.Delegate)
		}
	}
	// The role to create spaces stays a role.
	if user, _ := on.Identify(request(person(map[string]string{"Remote-Groups": "underdoc-spaces"}))); !user.Spaces {
		t.Error("with the permissions on, the role to create spaces makes nothing")
	}
	// An agent holds nothing, and a service account is no administrator whatever the gate gives it (B-4).
	agent, _ := on.Identify(request(person(map[string]string{"Remote-Auth": "oauth", "Remote-Permissions": "underdoc.administer"})))
	if agent.Has(PermAdminister) || agent.Has(PermAccounts) {
		t.Error("the agent of an administrator holds the permissions")
	}
	service, err := on.Identify(request(person(map[string]string{"Remote-Id": "42", "Remote-Permissions": "underdoc.administer,underdoc.accounts"})))
	if err != nil || service.Admin || service.Delegate {
		t.Errorf("a service account with the permissions: %+v %v", service, err)
	}
	// In token mode the signed ts_perms counts, never a header.
	token := newGate(t, GateConfig{Mode: GateToken, Issuer: gatetest.Issuer, Audience: gatetest.Audience, Keys: []string{gatetest.PublicKey()},
		Permissions: true})
	if user, err := token.Identify(withToken(gatetest.Token("7", map[string]any{"ts_perms": "underdoc.administer"}), nil)); err != nil || !user.Admin {
		t.Errorf("a signed permission: %+v %v", user, err)
	}
	if user, _ := token.Identify(withToken(gatetest.Token("7", nil), map[string]string{"Remote-Permissions": "underdoc.administer"})); user.Admin {
		t.Error("a Remote-Permissions beside a token makes an administrator")
	}
	if !Privileged([]string{"underdoc.read", GatePermAccounts}) || !Privileged([]string{GatePermAdminister}) || Privileged([]string{"underdoc.read"}) || Privileged(nil) {
		t.Error("Privileged")
	}
}

// The auditor (T-44): the role of the app, or with the gate's permissions on the permission, makes one who reads the audit
// log; an administrator does not hold it for being one, an agent and a service account never.
func TestTheAuditor(t *testing.T) {
	roles := newGate(t, GateConfig{ServiceAccounts: []string{"42"}})
	perms := newGate(t, GateConfig{Permissions: true})
	for name, c := range map[string]struct {
		g       *Gate
		headers map[string]string
		audit   bool
	}{
		"the role":                    {roles, map[string]string{"Remote-Groups": "underdoc-audit"}, true},
		"an administrator":            {roles, map[string]string{"Remote-Groups": "underdoc-admin"}, false},
		"the role in another case":    {roles, map[string]string{"Remote-Groups": "Underdoc-Audit"}, false},
		"the permission without them": {roles, map[string]string{"Remote-Permissions": "underdoc.audit"}, false},
		"the permission":              {perms, map[string]string{"Remote-Permissions": "underdoc.audit"}, true},
		"the role with them":          {perms, map[string]string{"Remote-Groups": "underdoc-audit"}, false},
		"an administrator by them":    {perms, map[string]string{"Remote-Permissions": "underdoc.administer"}, false},
		"an agent":                    {roles, map[string]string{"Remote-Groups": "underdoc-audit", "Remote-Auth": "oauth"}, false},
		"a service account":           {roles, map[string]string{"Remote-Groups": "underdoc-audit", "Remote-Id": "42"}, false},
	} {
		user, err := c.g.Identify(request(person(c.headers)))
		if err != nil {
			t.Fatal(err)
		}
		if user.Has(PermAudit) != c.audit {
			t.Errorf("%s: audit %v", name, user.Has(PermAudit))
		}
	}
	if (User{Admin: true, AuthKind: AuthSession}).Has(PermAudit) {
		t.Error("an administrator holds the audit for being one")
	}
	for _, cfg := range []GateConfig{{Mode: GateHeader, AuditRole: "admin"}, {Mode: GateHeader, AuditRole: "underdoc-admin"}, {Mode: GateHeader, AuditRole: "underdoc-delegate"}} {
		if _, err := NewGate(cfg); err == nil {
			t.Errorf("the audit role %q", cfg.AuditRole)
		}
	}
	if g := newGate(t, GateConfig{AuditRole: "auditors"}); g.AuditRole() != "auditors" || !g.HasAuditRole([]string{"auditors"}) {
		t.Error("a role of its own")
	}
}

// Many tenants (T-45): the gate names the tenant of the host (Remote-Tenant), and the client takes a request only where
// it names exactly the tenant UnderDoc found for that host. Attack: no tenant, another tenant, a tenant for another host,
// and the one-tenant mode that never reads the header.
func TestGateTenants(t *testing.T) {
	g := newGate(t, GateConfig{Tenants: true})
	at := func(host string, extra map[string]string) *http.Request {
		r := request(person(extra))
		r.Host = host
		return r
	}
	if _, err := g.Identify(at("acme.docs.example", map[string]string{"Remote-Tenant": "acme"})); !errors.Is(err, ErrTenantNeeded) {
		t.Errorf("Identify without the tenant of the host: %v", err)
	}
	if user, err := g.IdentifyTenant(at("acme.docs.example", map[string]string{"Remote-Tenant": "acme"}), "acme"); err != nil || user.RemoteID != "7" {
		t.Errorf("the tenant of the host: %+v %v", user, err)
	}
	if _, err := g.IdentifyTenant(at("acme.docs.example:443", map[string]string{"Remote-Tenant": "acme"}), "acme"); err != nil {
		t.Errorf("the host with a port: %v", err)
	}
	for name, c := range map[string]struct {
		host, header, tenant string
	}{
		"no tenant":              {"acme.docs.example", "", "acme"},
		"another tenant":         {"acme.docs.example", "main", "acme"},
		"a tenant in other case": {"acme.docs.example", "Acme", "acme"},
		"no tenant found":        {"acme.docs.example", "acme", ""},
		"no host":                {"", "acme", "acme"},
	} {
		if _, err := g.IdentifyTenant(at(c.host, map[string]string{"Remote-Tenant": c.header}), c.tenant); !errors.Is(err, tinysesam.ErrTenant) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The same person of another tenant's host with that tenant: their own, the client made for that host alone.
	if _, err := g.IdentifyTenant(at("main.docs.example", map[string]string{"Remote-Tenant": "main"}), "main"); err != nil {
		t.Errorf("main: %v", err)
	}
	if _, err := g.IdentifyTenant(at("main.docs.example", map[string]string{"Remote-Tenant": "acme"}), "main"); !errors.Is(err, tinysesam.ErrTenant) {
		t.Errorf("acme's tenant on main's host: %v", err)
	}
	// One tenant never reads it.
	one := newGate(t, GateConfig{})
	if _, err := one.IdentifyTenant(at("acme.docs.example", map[string]string{"Remote-Tenant": "elsewhere"}), "main"); err != nil {
		t.Errorf("one tenant reads Remote-Tenant: %v", err)
	}
	if _, err := NewGate(GateConfig{Tenants: true, Mode: GateToken, Issuer: gatetest.Issuer, Audience: gatetest.Audience,
		Keys: []string{gatetest.PublicKey()}}); err == nil {
		t.Error("many tenants in token mode")
	}
}

// signedGate is the gate in signed mode (T-117) with the made-up identity key of gatetest.
func signedGate(t *testing.T, cfg GateConfig) *Gate {
	cfg.Mode, cfg.Keys = GateSigned, []string{gatetest.PublicKey()}
	if !cfg.Tenants {
		cfg.Issuer, cfg.Audience = gatetest.Issuer, gatetest.Audience
	}
	return newGate(t, cfg)
}

// signed is a request with the Remote headers of headers and an identity token whose claims say the same of the account
// 7, changed by claims.
func signed(headers map[string]string, claims map[string]any) *http.Request {
	signedClaims := map[string]any{"ts_user": "anna", "ts_name": "Anna Berg", "ts_email": "anna@example.com",
		"ts_groups": "editors, ops,editors", "ts_auth": "session", "ts_kind": "user"}
	for k, v := range claims {
		signedClaims[k] = v
	}
	r := request(headers)
	r.Header.Set(tinysesam.DefaultIdentityHeader, gatetest.Identity("7", signedClaims))
	return r
}

// In signed mode the Remote headers count only together with the identity token the gate signed for them, and only
// where every one says what the token says (T-117): the attacks of the review of T-39 fail.
func TestGateSigned(t *testing.T) {
	g := signedGate(t, GateConfig{})
	user, err := g.Identify(signed(person(nil), nil))
	if err != nil || user.RemoteID != "7" || user.Login != "anna" || user.Name != "Anna Berg" || user.AuthKind != AuthSession {
		t.Fatalf("the headers with their token: %+v %v", user, err)
	}
	for name, c := range map[string]struct {
		r    *http.Request
		want error
	}{
		// A header from the host, or from a browser past a proxy that does not strip, without the gate's token.
		"Remote headers without a token": {request(person(nil)), tinysesam.ErrHeaderMismatch},
		// A valid token beside a header that says something else: another person, a role, another way in.
		"another person beside a token": {signed(person(map[string]string{"Remote-User": "root"}), nil), tinysesam.ErrHeaderMismatch},
		"a role beside a token":         {signed(person(map[string]string{"Remote-Groups": "underdoc-admin"}), nil), tinysesam.ErrHeaderMismatch},
		"a session beside an agent":     {signed(person(nil), map[string]any{"ts_auth": "oauth"}), tinysesam.ErrHeaderMismatch},
		"a header left out":             {signed(person(map[string]string{"Remote-Email": "-"}), nil), tinysesam.ErrHeaderMismatch},
		"a tenant beside a token":       {signed(person(map[string]string{"Remote-Tenant": "acme"}), nil), tinysesam.ErrHeaderMismatch},
		// A token the gate signed for another host, an expired one, one of another key, a gate token.
		"a token of another host": {signed(person(nil), map[string]any{"aud": "other.example.com"}), tinysesam.ErrAudience},
		"a token of another gate": {signed(person(nil), map[string]any{"iss": "https://gate.example.net"}), tinysesam.ErrIssuer},
		"an expired token": {signed(person(nil), map[string]any{"iat": time.Now().Unix() - 200, "nbf": time.Now().Unix() - 200,
			"exp": time.Now().Unix() - 100}), tinysesam.ErrExpired},
	} {
		if _, err := g.Identify(c.r); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	gateToken := request(person(nil))
	gateToken.Header.Set(tinysesam.DefaultIdentityHeader, gatetest.Token("7", map[string]any{"ts_user": "anna"}))
	if _, err := g.Identify(gateToken); err == nil {
		t.Error("a gate token in place of the identity token")
	}
	stranger := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	forged := request(person(nil))
	forged.Header.Set(tinysesam.DefaultIdentityHeader, gatetest.SignAs(stranger, "tinysesam-identity+jwt",
		map[string]any{"iss": gatetest.Issuer, "aud": gatetest.Audience, "sub": "7", "ts_user": "anna"}))
	if _, err := g.Identify(forged); !errors.Is(err, tinysesam.ErrKid) {
		t.Errorf("a token of another key: %v", err)
	}
	if _, err := g.Identify(request(nil)); !errors.Is(err, tinysesam.ErrUnauthenticated) {
		t.Errorf("nobody: %v", err)
	}
	// The proxies still count where they are named.
	behind := signedGate(t, GateConfig{Proxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")}})
	if _, err := behind.Identify(signed(person(nil), nil)); !errors.Is(err, tinysesam.ErrUntrustedPeer) {
		t.Errorf("a valid token from another address than the proxy's: %v", err)
	}
	for name, cfg := range map[string]GateConfig{
		"the way back for Remote-Kind":    {KindLegacy: true},
		"the gate cookie":                 {Cookie: "gate"},
		"the key set of the gate":         {JWKSURL: "https://auth.example.com/auth/gate/jwks.json"},
		"the tenants' issuer, one tenant": {TenantIssuer: "https://{tenant}.auth.example.com"},
	} {
		cfg.Mode, cfg.Issuer, cfg.Audience = GateSigned, gatetest.Issuer, gatetest.Audience
		if cfg.JWKSURL == "" {
			cfg.Keys = []string{gatetest.PublicKey()}
		}
		if _, err := NewGate(cfg); err == nil {
			t.Errorf("signed mode with %s: accepted", name)
		}
	}
}

// Signed mode with many tenants (T-117, T-45): each host checks the token against the issuer of its tenant and the
// host as the audience, and a token the gate signed for another tenant is refused as that.
func TestGateSignedTenants(t *testing.T) {
	g := signedGate(t, GateConfig{Tenants: true, Issuer: "https://auth.example.com", TenantIssuer: "https://{tenant}.auth.example.com"})
	at := func(host string, headers map[string]string, claims map[string]any) *http.Request {
		r := signed(headers, claims)
		r.Host = host
		return r
	}
	acme := map[string]any{"iss": "https://acme.auth.example.com", "aud": "acme.docs.example", "ts_tenant": "acme"}
	// What the log of a refused token names (B-41).
	if issuer, audience := g.Expected("acme.docs.example:443", "acme"); issuer != "https://acme.auth.example.com" || audience != "acme.docs.example" {
		t.Errorf("expected of acme's host: %q %q", issuer, audience)
	}
	if user, err := g.IdentifyTenant(at("acme.docs.example", person(map[string]string{"Remote-Tenant": "acme"}), acme), "acme"); err != nil || user.RemoteID != "7" {
		t.Fatalf("acme's token on acme's host: %+v %v", user, err)
	}
	hosterGate := signedGate(t, GateConfig{Tenants: true, Issuer: "https://auth.example.com", TenantIssuer: "https://{tenant}.auth.example.com",
		HosterIssuer: "https://hoster.example.com"})
	hoster := map[string]any{"iss": "https://hoster.example.com", "aud": "admin.docs.example", "ts_tenant": "hoster"}
	if _, err := hosterGate.IdentifyTenant(at("admin.docs.example", person(map[string]string{"Remote-Tenant": "hoster"}), hoster), "hoster"); err != nil {
		t.Errorf("the hoster's token at the hoster's issuer: %v", err)
	}
	if _, err := g.IdentifyTenant(at("admin.docs.example", person(map[string]string{"Remote-Tenant": "hoster"}), hoster), "hoster"); !errors.Is(err, tinysesam.ErrIssuer) {
		t.Errorf("the hoster's token without its issuer: %v", err)
	}
	main := map[string]any{"iss": "https://auth.example.com", "aud": "docs.example", "ts_tenant": "main"}
	if _, err := g.IdentifyTenant(at("docs.example", person(map[string]string{"Remote-Tenant": "main"}), main), "main"); err != nil {
		t.Errorf("main's token on main's host: %v", err)
	}
	if _, err := g.Identify(at("acme.docs.example", person(map[string]string{"Remote-Tenant": "acme"}), acme)); !errors.Is(err, ErrTenantNeeded) {
		t.Errorf("Identify without the tenant of the host: %v", err)
	}
	for name, c := range map[string]struct {
		r      *http.Request
		tenant string
		want   error
	}{
		// The gate gives a host to acme that UnderDoc gives to globex: refused as another tenant, not as nobody.
		"acme's token on globex's host": {at("globex.docs.example", person(map[string]string{"Remote-Tenant": "acme"}),
			map[string]any{"iss": "https://acme.auth.example.com", "aud": "globex.docs.example", "ts_tenant": "acme"}), "globex", tinysesam.ErrTenant},
		"acme's token, another tenant's issuer": {at("globex.docs.example", person(map[string]string{"Remote-Tenant": "globex"}),
			map[string]any{"iss": "https://acme.auth.example.com", "aud": "globex.docs.example", "ts_tenant": "globex"}), "globex", tinysesam.ErrIssuer},
		"a token of acme's other host": {at("acme.docs.example", person(map[string]string{"Remote-Tenant": "acme"}),
			map[string]any{"iss": "https://acme.auth.example.com", "aud": "acme2.docs.example", "ts_tenant": "acme"}), "acme", tinysesam.ErrAudience},
		"a tenant beside the token": {at("acme.docs.example", person(map[string]string{"Remote-Tenant": "acme"}),
			map[string]any{"iss": "https://acme.auth.example.com", "aud": "acme.docs.example", "ts_tenant": "globex"}), "acme", tinysesam.ErrHeaderMismatch},
	} {
		if _, err := g.IdentifyTenant(c.r, c.tenant); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	for name, cfg := range map[string]GateConfig{
		"no issuer of the tenants":   {Issuer: "https://auth.example.com"},
		"no placeholder":             {Issuer: "https://auth.example.com", TenantIssuer: "https://acme.auth.example.com"},
		"an audience for every host": {Issuer: "https://auth.example.com", TenantIssuer: "https://{tenant}.auth.example.com", Audience: "docs.example"},
		"no issuer of main":          {TenantIssuer: "https://{tenant}.auth.example.com"},
		"two placeholders":           {Issuer: "https://auth.example.com", TenantIssuer: "https://{tenant}.{tenant}.example.com"},
	} {
		cfg.Mode, cfg.Tenants, cfg.Keys = GateSigned, true, []string{gatetest.PublicKey()}
		if _, err := NewGate(cfg); err == nil {
			t.Errorf("many tenants in signed mode with %s: accepted", name)
		}
	}
}
