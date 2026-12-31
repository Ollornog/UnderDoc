// SPDX-License-Identifier: MIT

package account

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// Sign-in through the gate (ADR-32): TinySesam signs people in, and its Go client checks what reaches UnderDoc: the Remote
// headers that the proxy of the gate sets (header mode), the same headers only together with the identity token the
// gate signed for the request (signed mode, T-117), or the gate token itself (token mode). UnderDoc never reads who
// someone is, how they signed in or what kind of account they have from a header on its own.

// Modes of the gate (GateConfig.Mode).
const (
	// GateHeader reads the Remote headers the proxy of the gate sets after asking it, believed by the address they come
	// from: only where it is named, and the start of the binary refuses it without the proxy's addresses.
	GateHeader = "header"
	// GateToken checks the gate token, signed by the gate, and ignores every Remote header.
	GateToken = "token"
	// GateSigned believes the Remote headers only with the identity token the gate signed for this very request, for
	// its host, and only where every header says what the token says (TinySesam's signed header mode, ADR-21, T-117):
	// a header from anywhere but the gate's answer counts for nothing, whatever address it comes from. The default.
	GateSigned = "signed"
)

// TenantPlaceholder stands for the tenant's ID in GateConfig.TenantIssuer.
const TenantPlaceholder = "{tenant}"

// DefaultAdminRole is the role of the app in the gate whose holders administer UnderDoc (ADR-35).
const DefaultAdminRole = "underdoc-admin"

// DefaultDelegateRole is the role of the app in the gate whose holders are delegated administrators (T-33, ADR-35).
const DefaultDelegateRole = "underdoc-delegate"

// DefaultAuditRole is the role of the app in the gate whose holders read the audit log (T-44).
const DefaultAuditRole = "underdoc-audit"

// DefaultSpacesRole is the role of the app in the gate whose holders may create spaces, the collections at the top
// (ADR-35, B-3). Administrators may anyway.
const DefaultSpacesRole = "underdoc-spaces"

// gateAdmin is the name under which the gate passes on its own administrators. It is never a right in UnderDoc (ADR-35).
const gateAdmin = "admin"

// The permissions of the app in the gate (T-98, TinySesam's permission layer) that make the two levels of administration
// when GateConfig.Permissions is on: the operator assigns them to roles in the gate's panel, and the gate passes on what
// a person holds for UnderDoc's host (Remote-Permissions, ts_perms). They are named in the gate's configuration as the
// manifest of the app (deploy/gate/tinysesam.toml).
const (
	// GatePermAdminister makes an administrator: everything of account.Has.
	GatePermAdminister = "underdoc.administer"
	// GatePermAccounts makes a delegated administrator: the accounts of every group and archiving groups.
	GatePermAccounts = "underdoc.accounts"
	// GatePermAudit makes an auditor, who reads the audit log (T-44).
	GatePermAudit = "underdoc.audit"
)

// GateConfig says how the gate reaches UnderDoc. The names of the headers and of the claims are those of the gate unless
// its configuration renames them.
type GateConfig struct {
	// Mode is GateSigned (empty), GateHeader or GateToken.
	Mode string
	// Proxies are the addresses the proxy of the gate connects from (header and signed mode). A request from any other
	// address is refused. Empty: any address, so in header mode UnderDoc must be reachable through the proxy alone (the
	// start of the binary refuses header mode without them).
	Proxies []netip.Prefix
	// Headers renames the Remote headers where the gate's forward_headers does (header and signed mode).
	Headers tinysesam.HeaderNames
	// Token mode: the issuer (the gate's base address), the audience the proxy names, the public keys of the gate or
	// the address of its key set, and where the token comes from (the gate cookie by default, or a header).
	// Signed mode: the issuer and the audience (UnderDoc's host) of the identity token, and the gate's identity keys or
	// the address of their key set (<gate>/auth/identity/jwks.json), never the gate token's.
	Issuer, Audience string
	Keys             []string
	JWKSURL          string
	Cookie           string
	TokenHeader      string
	// TenantIssuer (signed mode with many tenants): the issuer of the identity token of every tenant but main, with
	// TenantPlaceholder for its ID, e.g. https://{tenant}.auth.example.com: the gate signs a tenant's token with the
	// address of the tenant's sign-in host. Issuer is main's; the audience is the request's host.
	TenantIssuer string
	// HosterIssuer (signed mode with many tenants, optional): the issuer of the tenant hoster, the address of the gate's
	// hoster host (tenants.hoster_host); TenantIssuer with hoster when empty.
	HosterIssuer string
	// AdminRole is the role of the app that makes an administrator; DefaultAdminRole when empty.
	AdminRole string
	// SpacesRole is the role of the app that lets a person create spaces; DefaultSpacesRole when empty.
	SpacesRole string
	// DelegateRole is the role of the app that makes a delegated administrator; DefaultDelegateRole when empty.
	DelegateRole string
	// AuditRole is the role of the app that makes an auditor (T-44); DefaultAuditRole when empty.
	AuditRole string
	// Permissions takes the two levels of administration from the gate's permissions of the app (GatePermAdminister,
	// GatePermAccounts) instead of AdminRole and DelegateRole (T-98). Off by default: a proxy of the gate older than its
	// permissions passes a Remote-Permissions a client sends on, so it is turned on only behind one that strips it.
	// SpacesRole stays a role either way.
	Permissions bool
	// Tenants is the mode many tenants (T-45, TinySesam's ADR-20): every request must carry the tenant the gate names
	// for its host (Remote-Tenant), and Identify refuses it; IdentifyTenant checks it against the tenant UnderDoc found
	// for the host. Header and signed mode.
	Tenants bool
	// ServiceAccounts are the lasting IDs (Remote-Id) of the service accounts an administrator allowed (B-3). A request
	// the gate names a service account is refused unless its ID is here; an ID here is a service account whatever the
	// request says of its kind.
	ServiceAccounts []string
	// KindLegacy is the way back for a proxy of the gate that does not set Remote-Kind yet (header mode): a missing
	// Remote-Kind is filled in as user, so that the client checks everything else, and kept as unknown. Off, the default
	// since the gate's proxies set Remote-Kind on every request, a request without it or with an unknown one is refused,
	// as the gate's client does on its own (ADR-32, B-3). What makes a service account does not depend on it.
	KindLegacy bool
	// Logger receives one line for each refused request, with the reason's class only.
	Logger *slog.Logger
}

// Gate identifies the person behind a request through the gate.
type Gate struct {
	client       *tinysesam.Gate
	mode         string
	kindHeader   string
	adminRole    string
	spacesRole   string
	delegateRole string
	auditRole    string
	permissions  bool
	services     []string
	kindRequired bool
	// With many tenants: the configuration of the client, and a client for each host and tenant made from it, which
	// checks Remote-Tenant against exactly that tenant (T-45). In signed mode with a key set address all of them fetch
	// it through keys, one cache for the gate (T-159); made again past maxTenantClients, the clients keep it.
	tenants   bool
	tenantHdr string
	issuer    string
	tenantIss string
	hosterIss string
	base      tinysesam.Config
	byTenant  map[string]*tinysesam.Gate
	byTenantM sync.Mutex
	keys      *keyShare
}

// maxTenantClients bounds the clients kept for hosts and tenants; past it they are made again.
const maxTenantClients = 4096

// ErrNoID is a request whose sign-in names no lasting ID. A person is bound by that ID alone (ADR-35), never by a name.
var ErrNoID = errors.New("the gate passed on no Remote-Id")

// ErrService is a service account whose lasting ID no administrator allowed (B-3).
var ErrService = errors.New("a service account that is not allowed")

// NewGate checks the configuration. Anything contradictory or incomplete stops the start.
func NewGate(cfg GateConfig) (*Gate, error) {
	g := &Gate{mode: cfg.Mode, adminRole: strings.TrimSpace(cfg.AdminRole), kindRequired: !cfg.KindLegacy,
		permissions: cfg.Permissions, tenants: cfg.Tenants}
	// Signed mode by default: the headers count with the gate's signature alone, never for the address they come from
	// unless that is asked for by name.
	if g.mode == "" {
		g.mode = GateSigned
	}
	if g.adminRole == "" {
		g.adminRole = DefaultAdminRole
	}
	if g.adminRole == gateAdmin {
		return nil, fmt.Errorf("the role %q is the gate's own administrator, which is no right in UnderDoc: name a role of the app", gateAdmin)
	}
	if g.spacesRole = strings.TrimSpace(cfg.SpacesRole); g.spacesRole == "" {
		g.spacesRole = DefaultSpacesRole
	}
	if g.spacesRole == gateAdmin {
		return nil, fmt.Errorf("the role %q is the gate's own administrator, which is no right in UnderDoc: name a role of the app", gateAdmin)
	}
	if g.delegateRole = strings.TrimSpace(cfg.DelegateRole); g.delegateRole == "" {
		g.delegateRole = DefaultDelegateRole
	}
	if g.delegateRole == gateAdmin {
		return nil, fmt.Errorf("the role %q is the gate's own administrator, which is no right in UnderDoc: name a role of the app", gateAdmin)
	}
	if g.auditRole = strings.TrimSpace(cfg.AuditRole); g.auditRole == "" {
		g.auditRole = DefaultAuditRole
	}
	// Reading the audit log is a role of its own: no administrator of any kind holds it for being one.
	if g.auditRole == gateAdmin || g.auditRole == g.adminRole || g.auditRole == g.delegateRole {
		return nil, errors.New("the auditor needs a role of their own, neither the gate's admin nor a role of administrators")
	}
	if g.delegateRole == g.adminRole {
		return nil, errors.New("the delegated administrator needs a role of its own, not the administrator's")
	}
	// Who creates spaces is no administrator: the role that makes one must not make a delegate as well (B-7).
	if g.delegateRole == g.spacesRole {
		return nil, errors.New("the delegated administrator needs a role of its own, not the role to create spaces")
	}
	for _, id := range cfg.ServiceAccounts {
		if id = strings.TrimSpace(id); !digits(id) {
			return nil, fmt.Errorf("a service account is named by its lasting ID in the gate, a number: %q is none", id)
		}
		g.services = append(g.services, id)
	}
	// Every setting goes to the client, which refuses one that does not belong to the mode.
	client := tinysesam.Config{Logger: cfg.Logger, TrustedProxies: cfg.Proxies, HeaderNames: cfg.Headers, Issuer: cfg.Issuer,
		Audience: cfg.Audience, GateKeys: cfg.Keys, JWKSURL: cfg.JWKSURL, CookieName: cfg.Cookie, TokenHeader: cfg.TokenHeader}
	switch g.mode {
	case GateHeader:
		client.Mode = tinysesam.HeaderMode
		g.kindHeader = cfg.Headers.Kind
		if g.kindHeader == "" {
			g.kindHeader = tinysesam.DefaultHeaderNames.Kind
		}
	case GateSigned:
		// The default mode, so its settings are named as the start reads them: the client's own message names none.
		if cfg.Issuer == "" || (cfg.Audience == "" && !cfg.Tenants) || (len(cfg.Keys) == 0 && cfg.JWKSURL == "") {
			return nil, errors.New("signed mode, the default (UNDERDOC_GATE_MODE), believes the gate's headers only with the identity token it signed for them: it needs UNDERDOC_GATE_ISSUER (the gate's base address), UNDERDOC_GATE_AUDIENCE (UnderDoc's host; with many tenants none) and UNDERDOC_GATE_JWKS_URL (https://<gate>/auth/identity/jwks.json) or UNDERDOC_GATE_KEYS; UNDERDOC_GATE_MODE=header only behind a proxy named in UNDERDOC_GATE_PROXIES (docs/sign-in.md)")
		}
		// The keys and the key set are the identity token's: the client refuses the gate's or the approvals' set.
		client.Mode = tinysesam.SignedHeaderMode
		client.GateKeys, client.JWKSURL = nil, ""
		client.IdentityKeys, client.IdentityJWKSURL = cfg.Keys, cfg.JWKSURL
		// A Remote-Kind filled in by UnderDoc would differ from the signed one: there is no way back here.
		if cfg.KindLegacy {
			return nil, errors.New("the way back for Remote-Kind is for header mode only: the identity token always carries its kind")
		}
	case GateToken:
		client.Mode = tinysesam.TokenMode
		// A signed token always carries the kind of the account (ts_kind): the client refuses one without it, and
		// there is no way back.
		if cfg.KindLegacy {
			return nil, errors.New("the way back for Remote-Kind is for header mode only: a gate token always carries its kind")
		}
	default:
		return nil, fmt.Errorf("unknown mode of the gate %q: %s, %s or %s", cfg.Mode, GateHeader, GateSigned, GateToken)
	}
	if g.tenants && g.mode == GateToken {
		// A gate token of many tenants is checked per host against an issuer and audience of each (the client's
		// TokenHosts), which UnderDoc does not set up for the gate token.
		return nil, errors.New("many tenants take the tenant from the Remote headers of the gate's proxy: set UNDERDOC_GATE_MODE=header or UNDERDOC_GATE_MODE=signed")
	}
	if (cfg.TenantIssuer != "" || cfg.HosterIssuer != "") && (!g.tenants || g.mode != GateSigned) {
		return nil, errors.New("the issuer of the tenants is for many tenants in signed mode only")
	}
	if g.tenants {
		g.tenantHdr = cfg.Headers.Tenant
		if g.tenantHdr == "" {
			g.tenantHdr = tinysesam.DefaultHeaderNames.Tenant
		}
	}
	var err error
	if g.tenants && g.mode == GateSigned {
		// Issuer and audience differ by host (the client's TokenHosts): the issuer is main's, or the tenants' with the
		// ID in place of TenantPlaceholder, the audience the host itself. A client of one made-up host checks the rest.
		if cfg.Issuer == "" || cfg.Audience != "" {
			return nil, errors.New("signed mode with many tenants takes main's issuer (UNDERDOC_GATE_ISSUER) and no audience: the audience is each tenant's host")
		}
		if strings.Count(cfg.TenantIssuer, TenantPlaceholder) != 1 {
			return nil, fmt.Errorf("signed mode with many tenants takes the issuer of the tenants (UNDERDOC_GATE_TENANT_ISSUER) with %s once, e.g. https://%s.auth.example.com", TenantPlaceholder, TenantPlaceholder)
		}
		g.issuer, g.tenantIss, g.hosterIss = cfg.Issuer, cfg.TenantIssuer, cfg.HosterIssuer
		client.Issuer = ""
		if _, err = tinysesam.New(g.signedFor(client, "tenant.invalid", "probe")); err != nil {
			return nil, err
		}
		// The clients of all hosts fetch the one key set through one cache (T-159); the address the probe checked.
		if cfg.JWKSURL != "" {
			if g.keys, err = newKeyShare(cfg.JWKSURL); err != nil {
				return nil, err
			}
		}
	} else if g.client, err = tinysesam.New(client); err != nil {
		return nil, err
	}
	g.base, g.byTenant = client, map[string]*tinysesam.Gate{}
	return g, nil
}

// signedFor is the configuration of signed mode for one host of a tenant: the identity token of tenantID for host.
func (g *Gate) signedFor(cfg tinysesam.Config, host, tenantID string) tinysesam.Config {
	var issuer string
	switch {
	case tenantID == tenant.Main:
		issuer = g.issuer
	case tenantID == tenant.Hoster && g.hosterIss != "":
		issuer = g.hosterIss
	default:
		issuer = strings.Replace(g.tenantIss, TenantPlaceholder, tenantID, 1)
	}
	cfg.Tenants = map[string]string{host: tenantID}
	cfg.TokenHosts = map[string]tinysesam.TokenHost{host: {Issuer: issuer, Audience: host}}
	return cfg
}

// HasServiceAccounts tells that an administrator allowed service accounts by their lasting IDs (B-3).
func (g *Gate) HasServiceAccounts() bool { return len(g.services) > 0 }

// Tenants tells that the mode is many tenants, whose requests carry the tenant the gate names (T-45).
func (g *Gate) Tenants() bool { return g.tenants }

// ErrTenantNeeded is a request identified without the tenant of its host in the mode many tenants.
var ErrTenantNeeded = errors.New("with many tenants a request is identified within the tenant of its host")

// IdentifyTenant is Identify for a request UnderDoc found the tenant tenantID for, by its host (T-45). With many tenants,
// the gate's client checks that Remote-Tenant names exactly that tenant for exactly that host, and refuses a request
// without it or with any other (tinysesam.ErrTenant): a tenant the gate names is never taken on its own. With one tenant
// it is Identify, and Remote-Tenant is not read.
func (g *Gate) IdentifyTenant(r *http.Request, tenantID string) (User, error) {
	if !g.tenants {
		return g.identify(g.client, r)
	}
	if g.mode == GateSigned {
		// The signed token of another tenant fails at its issuer before the client compares the tenant: a request whose
		// gate names another tenant is refused as that, never taken for nobody signed in. Refusing early only refuses.
		for _, v := range headerValues(r.Header, g.tenantHdr) {
			if v != tenantID {
				return User{}, tinysesam.ErrTenant
			}
		}
	}
	client, err := g.clientFor(tinysesam.RequestHost(r.Host), tenantID)
	if err != nil {
		return User{}, err
	}
	return g.identify(client, r)
}

// clientFor returns the client that knows the one host with its tenant, made once.
func (g *Gate) clientFor(host, tenantID string) (*tinysesam.Gate, error) {
	if host == "" || tenantID == "" {
		return nil, tinysesam.ErrTenant
	}
	key := host + "\x00" + tenantID
	g.byTenantM.Lock()
	defer g.byTenantM.Unlock()
	if c, ok := g.byTenant[key]; ok {
		return c, nil
	}
	cfg := g.base
	cfg.Tenants = map[string]string{host: tenantID}
	if g.mode == GateSigned {
		cfg = g.signedFor(cfg, host, tenantID)
	}
	if g.keys != nil {
		// Its own issuer, audience and tenant, the key set of all hosts (T-159).
		cfg.HTTPClient = g.keys.client()
	}
	c, err := tinysesam.New(cfg)
	if err != nil {
		// A host or tenant the client's rules refuse is no tenant of the gate either.
		return nil, fmt.Errorf("%w: %v", tinysesam.ErrTenant, err)
	}
	if len(g.byTenant) >= maxTenantClients {
		clear(g.byTenant)
	}
	g.byTenant[key] = c
	return c, nil
}

// Mode is GateHeader, GateSigned or GateToken.
func (g *Gate) Mode() string { return g.mode }

// Expected is the issuer and the audience a token has to name for a request to host within the tenant tenantID, as
// configured, for the log of a refused one.
func (g *Gate) Expected(host, tenantID string) (issuer, audience string) {
	if g.tenants && g.mode == GateSigned {
		name := tinysesam.RequestHost(host)
		expected := g.signedFor(g.base, name, tenantID).TokenHosts[name]
		return expected.Issuer, expected.Audience
	}
	return g.base.Issuer, g.base.Audience
}

// Permissions tells that the two levels of administration follow the gate's permissions of the app (T-98).
func (g *Gate) Permissions() bool { return g.permissions }

// Privileged tells whether the permissions of the app the gate names for an account make an administrator or a
// delegated administrator (T-98).
func Privileged(permissions []string) bool {
	return slices.Contains(permissions, GatePermAdminister) || slices.Contains(permissions, GatePermAccounts)
}

// KindRequired tells whether a request without Remote-Kind is refused: always, but where UNDERDOC_GATE_KIND=legacy
// takes the way back in header mode.
func (g *Gate) KindRequired() bool { return g.kindRequired }

// SpacesRole is the role of the app that lets a person create spaces.
func (g *Gate) SpacesRole() string { return g.spacesRole }

// HasSpacesRole tells whether groups hold the role to create spaces, compared exactly.
func (g *Gate) HasSpacesRole(groups []string) bool { return slices.Contains(groups, g.spacesRole) }

// DelegateRole is the role of the app that makes a delegated administrator.
func (g *Gate) DelegateRole() string { return g.delegateRole }

// HasDelegateRole tells whether groups hold the role of the delegated administrator, compared exactly.
func (g *Gate) HasDelegateRole(groups []string) bool { return slices.Contains(groups, g.delegateRole) }

// AuditRole is the role of the app that makes an auditor (T-44).
func (g *Gate) AuditRole() string { return g.auditRole }

// HasAuditRole tells whether groups hold the role of the auditor, compared exactly.
func (g *Gate) HasAuditRole(groups []string) bool { return slices.Contains(groups, g.auditRole) }

// AdminRole is the role of the app that makes an administrator.
func (g *Gate) AdminRole() string { return g.adminRole }

// HasAdminRole tells whether groups hold the role of the app, compared exactly.
func (g *Gate) HasAdminRole(groups []string) bool { return slices.Contains(groups, g.adminRole) }

// Identify returns the person behind a request as the gate's client checked it, or an error that means "not signed
// in". ID and RemoteID are the lasting ID of the account in the gate; the web binds the account of UnderDoc to it.
func (g *Gate) Identify(r *http.Request) (User, error) {
	if g.tenants {
		return User{}, ErrTenantNeeded
	}
	return g.identify(g.client, r)
}

func (g *Gate) identify(client *tinysesam.Gate, r *http.Request) (User, error) {
	checked := r
	kindSent := true
	if g.mode == GateHeader && !g.kindRequired && !sent(r.Header, g.kindHeader) {
		// The way back (KindLegacy): the client of the gate refuses a request without Remote-Kind, so it is filled in as
		// user and the client checks everything else as if a person had come; the kind stays unknown. This can only make
		// the request weaker, never a service account.
		kindSent = false
		checked = r.Clone(r.Context())
		for name := range checked.Header {
			if strings.EqualFold(name, g.kindHeader) {
				delete(checked.Header, name)
			}
		}
		checked.Header.Set(g.kindHeader, string(tinysesam.AccountUser))
	}
	id, err := client.Identify(checked)
	if err != nil {
		return User{}, err
	}
	if id.ID == "" {
		return User{}, ErrNoID
	}
	user := User{ID: id.ID, RemoteID: id.ID, Login: id.User, Name: id.Name, Email: id.Email, Groups: id.Groups,
		AuthKind: id.Auth, Kind: KindPerson}
	if user.Name == "" {
		user.Name = user.Login
	}
	if kindSent {
		user.GateKind = string(id.AccountKind)
	}
	// A service account comes in only with the lasting ID an administrator allowed, and is then always one, an agent
	// (B-3). Refusing one the gate names a service account can only make a request weaker, so it holds whether or not
	// the kind is required; an allowed ID is a service account even where a proxy passed on another kind.
	allowed := slices.Contains(g.services, id.ID)
	if id.IsService() && !allowed {
		return User{}, ErrService
	}
	if allowed {
		user.Kind = KindService
	}
	// The roles of the app make an administrator, a delegated administrator and one who creates spaces, compared exactly; the gate's own
	// administrator is no right here. Where the permissions of the app are on, they make the two levels of
	// administration instead, compared exactly too, and the roles of administrators make nothing (T-98). A service
	// account holds neither, whatever roles or permissions the gate gives it (B-4): it gets only what is granted to it.
	if user.Kind != KindService {
		user.Spaces = id.HasRole(g.spacesRole)
		if g.permissions {
			user.Admin = id.HasPermission(GatePermAdminister)
			user.Delegate = id.HasPermission(GatePermAccounts)
			user.Auditor = id.HasPermission(GatePermAudit)
		} else {
			user.Admin = id.HasRole(g.adminRole)
			user.Delegate = id.HasRole(g.delegateRole)
			user.Auditor = id.HasRole(g.auditRole)
		}
	}
	return user, nil
}

// digits tells whether s is a non-empty string of ASCII digits, as a lasting ID of the gate is.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// headerValues returns every value of a header, in any spelling of its name.
func headerValues(header http.Header, name string) []string {
	var out []string
	for key, values := range header {
		if strings.EqualFold(key, name) {
			out = append(out, values...)
		}
	}
	return out
}

// sent tells whether a request carries a header with a value, in any spelling of its name.
func sent(header http.Header, name string) bool {
	for key, values := range header {
		if !strings.EqualFold(key, name) {
			continue
		}
		for _, v := range values {
			if v != "" {
				return true
			}
		}
	}
	return false
}
