// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// The sign-in gate (ADR-32, docs/sign-in.md), from the environment:
//
//	UNDERDOC_GATE_MODE          "signed" (the Remote headers of the gate's proxy, only with the identity token the gate
//	                            signed for the request, T-117), "header" (the same headers, believed by the address
//	                            they come from) or "token" (the gate token) ("signed")
//	UNDERDOC_GATE_PROXIES       header and signed mode: the addresses or networks the proxy connects from, separated by
//	                            commas; every other peer is refused (none: any; header mode does not start without it,
//	                            signed mode warns where UnderDoc listens beyond loopback)
//	UNDERDOC_GATE_HEADER_USER, _NAME, _EMAIL, _GROUPS, _ID, _AUTH, _KIND, _PERMISSIONS
//	                            header and signed mode: the names of the Remote headers, where the gate's forward_headers
//	                            renames them
//	UNDERDOC_GATE_ISSUER, UNDERDOC_GATE_AUDIENCE, UNDERDOC_GATE_KEYS (comma separated) or UNDERDOC_GATE_JWKS_URL,
//	UNDERDOC_GATE_COOKIE or UNDERDOC_GATE_TOKEN_HEADER
//	                            token mode: what the token is checked against, and where it comes from; signed mode:
//	                            the issuer and audience (UnderDoc's host) of the identity token, and the gate's identity
//	                            keys or their key set (https://<gate>/auth/identity/jwks.json)
//	UNDERDOC_GATE_TENANT_ISSUER signed mode with many tenants: the issuer of every tenant but main, with {tenant} for
//	                            its ID (https://{tenant}.auth.example.com); UNDERDOC_GATE_ISSUER is main's, and the
//	                            audience is each tenant's host
//	UNDERDOC_GATE_HOSTER_ISSUER signed mode with many tenants: the issuer of the tenant hoster, the gate's hoster host
//	                            (UNDERDOC_GATE_TENANT_ISSUER with hoster)
//	UNDERDOC_GATE_KIND          a request without Remote-Kind, or with one the gate's client does not know, is refused
//	                            (none or "required"); "legacy" is the way back for a proxy that does not set it yet:
//	                            a missing one is filled in as user, with a warning at the start (header mode only)
//	UNDERDOC_ADMIN_ROLE         the role of the app in the gate that makes an administrator ("underdoc-admin")
//	UNDERDOC_SPACES_ROLE        the role of the app in the gate that lets a person create spaces ("underdoc-spaces")
//	UNDERDOC_DELEGATE_ROLE      the role of the app in the gate that makes a delegated administrator ("underdoc-delegate")
//	UNDERDOC_AUDIT_ROLE         the role of the app in the gate that makes an auditor, who reads the audit log ("underdoc-audit")
//	UNDERDOC_GATE_PERMISSIONS   "on": the gate's permissions of the app underdoc.administer and underdoc.accounts make the
//	                            two levels of administration instead of the two roles (T-98); only behind a proxy that
//	                            strips Remote-Permissions. "off" or none: the roles
//	UNDERDOC_SERVICE_ACCOUNTS   the lasting IDs (Remote-Id) of the service accounts allowed in, separated by commas;
//	                            any other service account is refused (none)
func readGateConfig(log *slog.Logger) (account.GateConfig, error) {
	cfg := account.GateConfig{
		Mode:        os.Getenv("UNDERDOC_GATE_MODE"),
		Issuer:      os.Getenv("UNDERDOC_GATE_ISSUER"),
		Audience:    os.Getenv("UNDERDOC_GATE_AUDIENCE"),
		Keys:        list(os.Getenv("UNDERDOC_GATE_KEYS")),
		JWKSURL:     os.Getenv("UNDERDOC_GATE_JWKS_URL"),
		Cookie:      os.Getenv("UNDERDOC_GATE_COOKIE"),
		TokenHeader: os.Getenv("UNDERDOC_GATE_TOKEN_HEADER"),
		// Signed mode with many tenants (T-117).
		TenantIssuer: os.Getenv("UNDERDOC_GATE_TENANT_ISSUER"),
		HosterIssuer: os.Getenv("UNDERDOC_GATE_HOSTER_ISSUER"),
		AdminRole:    os.Getenv("UNDERDOC_ADMIN_ROLE"),
		SpacesRole:   os.Getenv("UNDERDOC_SPACES_ROLE"),
		// The delegated administrator of T-33.
		DelegateRole: os.Getenv("UNDERDOC_DELEGATE_ROLE"),
		AuditRole:    os.Getenv("UNDERDOC_AUDIT_ROLE"),
		// account.NewGate checks that each is a lasting ID.
		ServiceAccounts: list(os.Getenv("UNDERDOC_SERVICE_ACCOUNTS")),
		Headers: tinysesam.HeaderNames{
			User: os.Getenv("UNDERDOC_GATE_HEADER_USER"), Name: os.Getenv("UNDERDOC_GATE_HEADER_NAME"),
			Email: os.Getenv("UNDERDOC_GATE_HEADER_EMAIL"), Groups: os.Getenv("UNDERDOC_GATE_HEADER_GROUPS"),
			ID: os.Getenv("UNDERDOC_GATE_HEADER_ID"), Auth: os.Getenv("UNDERDOC_GATE_HEADER_AUTH"),
			Kind: os.Getenv("UNDERDOC_GATE_HEADER_KIND"), Permissions: os.Getenv("UNDERDOC_GATE_HEADER_PERMISSIONS"),
		},
		Logger: log,
	}
	// A header of another name is UnderDoc's to read, but not the proxy's to strip: Caddy's `request_header -Remote-*`
	// lines of deploy/gate/Caddyfile and the gate's templates remove the Remote-* names alone, so a browser could send
	// the renamed one itself (T-98 review).
	if renamed := renamedHeaders(cfg.Headers); len(renamed) > 0 {
		log.Warn("the gate's headers have names of their own: the proxy must remove each of them from what the client sends, on every path, as it removes the Remote-* headers", slog.String("headers", strings.Join(renamed, ", ")))
	}
	if cfg.AdminRole == "" {
		if group := os.Getenv("UNDERDOC_ADMIN_GROUP"); group != "" {
			// The name before ADR-32, still read so that an instance keeps its administrators until it is renamed.
			cfg.AdminRole = group
			log.Warn("UNDERDOC_ADMIN_GROUP is the old name of UNDERDOC_ADMIN_ROLE: rename it")
		}
	}
	switch kind := os.Getenv("UNDERDOC_GATE_KIND"); kind {
	case "":
	case "required":
	case "legacy":
		cfg.KindLegacy = true
		log.Warn("UNDERDOC_GATE_KIND=legacy: a request without Remote-Kind is let through as a person's, so a service account nobody allowed comes in as a person where the proxy leaves the kind out; only for a proxy of the gate that does not set Remote-Kind yet, remove it once it does")
	default:
		return cfg, fmt.Errorf("UNDERDOC_GATE_KIND: %q is neither empty, required nor legacy", kind)
	}
	switch perms := os.Getenv("UNDERDOC_GATE_PERMISSIONS"); perms {
	case "", "off":
	case "on":
		cfg.Permissions = true
	default:
		return cfg, fmt.Errorf("UNDERDOC_GATE_PERMISSIONS: %q is neither on nor off", perms)
	}
	for _, item := range list(os.Getenv("UNDERDOC_GATE_PROXIES")) {
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			addr, aerr := netip.ParseAddr(item)
			if aerr != nil {
				return cfg, fmt.Errorf("UNDERDOC_GATE_PROXIES: %q is no address or network", item)
			}
			prefix = netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen())
		}
		cfg.Proxies = append(cfg.Proxies, prefix.Masked())
	}
	if len(cfg.Proxies) == 0 {
		switch cfg.Mode {
		case account.GateHeader:
			// Header mode believes the headers for the address they come from: without the proxy's, anybody who reaches
			// UnderDoc beside it would be whoever they name, an administrator included. A warning in the log does not
			// stop that.
			return cfg, errors.New("UNDERDOC_GATE_MODE=header believes the gate's headers for the address they come from: name the proxy's in UNDERDOC_GATE_PROXIES (its fixed address with /32), or take signed mode, the default (docs/sign-in.md)")
		case "", account.GateSigned:
			// In signed mode a header counts only with the gate's signature, whatever address it comes from; the
			// proxies still narrow who could replay a token copied from a request until it expires (TinySesam's
			// clients/go README). On loopback only the host itself reaches UnderDoc, so nothing is said there.
			if addr := env("UNDERDOC_ADDR", defaultAddr); !loopback(addr) {
				log.Warn("UNDERDOC_GATE_PROXIES is not set and UnderDoc listens beyond loopback: an identity token copied from a request could be replayed from any address that reaches UnderDoc until it expires; name the proxy's address", slog.String("addr", addr))
			}
		}
	}
	return cfg, nil
}

// loopback tells whether addr (host:port) listens on a loopback address alone.
func loopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// list splits a value at commas and drops empty items.
func list(value string) []string {
	var out []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// renamedHeaders are the names UNDERDOC_GATE_HEADER_* gives the gate's headers, sorted.
func renamedHeaders(h tinysesam.HeaderNames) []string {
	var out []string
	for _, name := range []string{h.User, h.Name, h.Email, h.Groups, h.ID, h.Auth, h.Kind, h.Permissions, h.Tenant} {
		if name != "" {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}
