// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/gateapi"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// What UnderDoc may do in the gate itself (T-33, docs/accounts.md), from the environment. All of it is off unless named:
//
//	UNDERDOC_GATE_URL               the gate's own address (its base_url), which the calls go to directly
//	UNDERDOC_GATE_SERVICE_KEY_FILE  a file that holds the automation key of UnderDoc's service account in the gate, and
//	                                nothing else (never the key itself in the environment)
//	UNDERDOC_GATE_APP               the id of UnderDoc in the gate's apps ("underdoc")
//	UNDERDOC_ACCOUNTS_ROLES         the roles of the app UnderDoc gives a person it invites, separated by commas: its
//	                                allowlist, a part of the gate's; set, it turns the accounts on (none: off)
//	UNDERDOC_APPROVALS              "on": deleting for good waits for a signed approval of the gate (none: off)
//	UNDERDOC_DELEGATE_ROLE          the role of the app that makes a delegated administrator ("underdoc-delegate")

// readGateAPI reads what UnderDoc may do in the gate, and checks it against the gate where the accounts are on. nil when
// none of it is configured. A contradiction stops the start.
func readGateAPI(ctx context.Context, gate *account.Gate, log *slog.Logger) (*web.GateAPI, error) {
	roles := list(os.Getenv("UNDERDOC_ACCOUNTS_ROLES"))
	approvals := false
	switch v := os.Getenv("UNDERDOC_APPROVALS"); v {
	case "", "off":
	case "on":
		approvals = true
	default:
		return nil, fmt.Errorf("UNDERDOC_APPROVALS: %q is neither on nor off", v)
	}
	url, keyFile := os.Getenv("UNDERDOC_GATE_URL"), os.Getenv("UNDERDOC_GATE_SERVICE_KEY_FILE")
	if len(roles) == 0 && !approvals {
		if url != "" || keyFile != "" {
			log.Warn("UNDERDOC_GATE_URL or UNDERDOC_GATE_SERVICE_KEY_FILE is set, but neither UNDERDOC_ACCOUNTS_ROLES nor UNDERDOC_APPROVALS: nothing is asked of the gate")
		}
		return nil, nil
	}
	if url == "" || keyFile == "" {
		return nil, errors.New("the accounts and approvals of the gate need UNDERDOC_GATE_URL and UNDERDOC_GATE_SERVICE_KEY_FILE")
	}
	client, err := gateapi.New(gateapi.Config{URL: url, KeyFile: keyFile})
	if err != nil {
		return nil, fmt.Errorf("the gate's account API: %w", err)
	}
	app := env("UNDERDOC_GATE_APP", "underdoc")
	g := &web.GateAPI{Client: client, App: app, Approvals: approvals}
	if len(roles) == 0 {
		return g, nil
	}
	// Never a role that makes an administrator of any kind: a group admin would hand it out with an invitation. Nor the
	// auditor's, who reads the audit log of every person (T-44): it is given one by one, never with an invitation.
	for _, role := range roles {
		if role == "admin" || role == gate.AdminRole() || role == gate.DelegateRole() || role == gate.SpacesRole() {
			return nil, fmt.Errorf("UNDERDOC_ACCOUNTS_ROLES: %q is a role of administrators or of who creates spaces, which an invitation never gives", role)
		}
		if role == gate.AuditRole() {
			return nil, fmt.Errorf("UNDERDOC_ACCOUNTS_ROLES: %q is the auditor's role, which an invitation never gives: give it to each auditor in the gate", role)
		}
	}
	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p, err := client.Provisioning(checkCtx)
	if err != nil {
		return nil, fmt.Errorf("the gate's account API does not answer as expected: %w", err)
	}
	switch {
	case p.App != app:
		return nil, fmt.Errorf("the key of the service account belongs to the app %q of the gate, not to UNDERDOC_GATE_APP %q", p.App, app)
	case !p.Has(gateapi.ScopeRead) || !p.Has(gateapi.ScopeInvite) || !p.Has(gateapi.ScopeDisable):
		return nil, fmt.Errorf("the gate gives UnderDoc %s; it needs at least %s, %s and %s", strings.Join(p.Scopes, ", "),
			gateapi.ScopeRead, gateapi.ScopeInvite, gateapi.ScopeDisable)
	}
	for _, role := range roles {
		if !slices.Contains(p.Roles, role) {
			return nil, fmt.Errorf("UNDERDOC_ACCOUNTS_ROLES: the gate does not let UnderDoc give %q (its allowlist: %s)", role, strings.Join(p.Roles, ", "))
		}
		if role == p.ApproverRole {
			return nil, fmt.Errorf("UNDERDOC_ACCOUNTS_ROLES: %q is the gate's approver role, which is never on the allowlist", role)
		}
	}
	// Where the levels of administration follow the gate's permissions (T-98), whether an account is an administrator's
	// is for the gate's permission API to say: without it, a delegate could not tell one from anybody else.
	if gate.Permissions() {
		if _, err := client.Permissions(checkCtx, "0", app); err != nil && !errors.Is(err, gateapi.ErrNotFound) {
			return nil, fmt.Errorf("UNDERDOC_GATE_PERMISSIONS=on needs the gate's permission API: give the app %q the scope %s in apps.%s.permission_scopes (%w)",
				app, gateapi.ScopePermissions, app, err)
		}
		// A role of the allowlist that carries a permission of administrators in the gate would make an administrator
		// of everyone invited with it: the gate's role API says what each role carries (T-131).
		m, err := client.RolePermissions(checkCtx, app)
		if err != nil {
			return nil, fmt.Errorf("UNDERDOC_GATE_PERMISSIONS=on needs the gate's role API (TinySesam 0.40.0 or later) with the scope %s in apps.%s.permission_scopes, to check UNDERDOC_ACCOUNTS_ROLES: %w",
				gateapi.ScopePermissions, app, err)
		}
		if bad := m.RolesWith(roles, account.GatePermAdminister, account.GatePermAccounts); len(bad) > 0 {
			return nil, fmt.Errorf("UNDERDOC_ACCOUNTS_ROLES: %s carries a permission of administrators in the gate (%s or %s), which an invitation never gives",
				strings.Join(bad, ", "), account.GatePermAdminister, account.GatePermAccounts)
		}
		if bad := m.RolesWith(roles, account.GatePermAudit); len(bad) > 0 {
			return nil, fmt.Errorf("UNDERDOC_ACCOUNTS_ROLES: %s carries the auditor's permission in the gate (%s), which an invitation never gives: give it to each auditor in the gate with a role of its own",
				strings.Join(bad, ", "), account.GatePermAudit)
		}
	}
	g.Roles = roles
	if p.Has(gateapi.ScopeReset) && p.ApproverRole != "" {
		g.ApproverRole = p.ApproverRole
		if !gate.Permissions() && p.ApproverRole != gate.AdminRole() {
			log.Warn("the gate's approver role for resetting access is not UnderDoc's administrator role (ADR-35)", slog.String("approver", p.ApproverRole))
		}
	}
	log.Info("accounts through the gate", slog.String("app", app), slog.String("roles", strings.Join(roles, ",")),
		slog.Bool("reset", g.ApproverRole != ""), slog.Bool("approvals", approvals))
	return g, nil
}
