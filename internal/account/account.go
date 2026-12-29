// SPDX-License-Identifier: MIT

// Package account knows who is signed in. UnderDoc signs in only through the gate in front of it, TinySesam, whose Go
// client checks what the gate passes on (ADR-32, gate.go). A person is bound by the lasting ID the gate gives the
// account, never by a name.
package account

import (
	"context"
	"strings"
	"unicode/utf8"
)

// How a request signed in (ADR-35, ADR-36). Only an interactive session is a person at work; every other way is an
// agent acting for them.
const (
	AuthSession     = "session"
	AuthOAuth       = "oauth"
	AuthAPIKey      = "apikey"
	AuthAppPassword = "app-password"
)

// Kinds of accounts: a person, or a service account that gets what is granted to it (ADR-35).
const (
	KindPerson  = "person"
	KindService = "service"
)

// User is the person behind a request.
type User struct {
	// ID is the account in UnderDoc. For an account of the gate it is the account bound to RemoteID, mostly that ID.
	ID string
	// RemoteID is the lasting ID of the account in the gate (Remote-Id, ts_id): the one key a person is bound by.
	RemoteID string
	Login    string
	Name     string
	Email    string
	Groups   []string
	// Admin tells that the user administers the tenant: the gate gives the role of the app, or the account is marked so.
	Admin bool
	// AdminRole tells that the gate gives the role of the app, not only the mark of the command line.
	AdminRole bool
	// Spaces tells that the gate gives the role of the app to create spaces, the collections at the top (B-3).
	Spaces bool
	// Delegate tells that the gate gives the role of the delegated administrator (T-33, ADR-35): accounts of every group
	// and archiving groups, nothing else an administrator does. Never for a service account, and an agent loses it.
	Delegate bool
	// Auditor tells that the gate gives the role (or, with its permissions on, the permission) to read the audit log
	// (T-44, ADR-35). Never for a service account; an agent holds nothing of it, and an administrator not by being one.
	Auditor bool
	// AuthKind is how this request signed in (AuthSession, AuthOAuth, …), as the gate's client checked it. Empty or
	// unknown counts as an agent.
	AuthKind string
	// Kind is KindService for a service account an administrator allowed by its lasting ID (B-3); anything else is a
	// person.
	Kind string
	// GateKind is the kind of account the gate passed on ("user" or "service"), kept as it came; empty when it sent none.
	GateKind string
	// MCP tells that the request came through the MCP endpoint (ADR-34): it is an agent whatever way it signed in.
	MCP bool
}

// Agent tells whether the request belongs to the built-in group Agents (ADR-36): every sign-in that is not an
// interactive session, and a missing or unknown one too (fail closed). A service account is always an agent (B-3), and
// so is every request through the MCP endpoint (ADR-34), also one a browser session sent there.
func (u User) Agent() bool {
	if u.Kind == KindService || u.MCP {
		return true
	}
	return u.AuthKind != AuthSession
}

// Permissions of the app (T-33, ADR-35): what the two levels of administration may. They are decided here, in one
// place: who is on which level comes from the roles of the app, or from the gate's permissions of the app where they
// are on (T-98, GateConfig.Permissions), without the callers changing.
type Permission string

const (
	// PermAccounts is managing the accounts of every group through the gate: invite, lock, a new sign-in link.
	PermAccounts Permission = "accounts"
	// PermArchiveGroups is archiving and restoring groups (B-5).
	PermArchiveGroups Permission = "groups.archive"
	// PermAdminister is everything else an administrator does: modules, how long the log keeps, the rules page, the marks
	// of administrators, the rights of every object, and the accounts of administrators.
	PermAdminister Permission = "administer"
	// PermAudit is reading the audit log (T-44): an auditor's alone, which an administrator does not hold for being one.
	PermAudit Permission = "audit.read"
)

// Has tells whether the user holds a permission of the app. The administrator holds every one, the delegated
// administrator PermAccounts and PermArchiveGroups, the auditor PermAudit, which no other holds. An agent holds none, a
// service account included (B-4).
func (u User) Has(p Permission) bool {
	if u.Agent() {
		return false
	}
	switch p {
	case PermAccounts, PermArchiveGroups:
		return u.Admin || u.Delegate
	case PermAdminister:
		return u.Admin
	case PermAudit:
		return u.Auditor
	}
	return false
}

// Initials are up to two letters for the avatar: the first letters of the first and the last word of the name.
func (u User) Initials() string {
	words := strings.Fields(u.Name)
	if len(words) == 0 {
		return "?"
	}
	first := func(word string) string {
		r, _ := utf8.DecodeRuneInString(word)
		return strings.ToUpper(string(r))
	}
	if len(words) == 1 {
		return first(words[0])
	}
	return first(words[0]) + first(words[len(words)-1])
}

type contextKey struct{}

// With returns a context that carries the user.
func With(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, contextKey{}, user)
}

// From returns the user a context carries.
func From(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(contextKey{}).(User)
	return user, ok
}
