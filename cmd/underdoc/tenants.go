// SPDX-License-Identifier: MIT

package main

import (
	"log/slog"
	"os"

	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// Many tenants (docs/tenants.md, T-45), from the environment:
//
//	UNDERDOC_TENANT_DOMAIN  with many tenants, the domain of the hoster: <tenant>.<domain> leads to a tenant
//	UNDERDOC_HOSTER_HOST    with many tenants, the host name of the hoster administration (none: no such page)
//
// Each request belongs to the tenant of its host, and the gate's client lets it in only where the gate names that tenant
// (Remote-Tenant). What the gate does in one of its tenants alone, its account API, its approvals and service accounts
// allowed by their lasting IDs, stops the start (web.New), and so does its token mode (account.NewGate).
func readTenants(options *web.Options, log *slog.Logger) {
	if options.Tenants != tenant.ModeMany {
		return
	}
	options.TenantDomain = os.Getenv("UNDERDOC_TENANT_DOMAIN")
	options.HosterHost = os.Getenv("UNDERDOC_HOSTER_HOST")
	if options.TenantDomain == "" {
		log.Warn("UNDERDOC_TENANT_DOMAIN is not set: tenants are found by a domain of their own only")
	}
}
