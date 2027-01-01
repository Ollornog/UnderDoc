// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// Sign-in only through the gate (ADR-32). TinySesam signs people in, and its Go client checks every request that comes
// through it (account.Gate). UnderDoc keeps no credentials of a person: no passwords, no passkeys, no sessions of its
// own. Sign-out, the ways in and the security of an account are the gate's.

// formLimit is the most a form of the administration may carry.
const formLimit = 16 << 10

// errNotSignedIn is a request without anyone signed in.
var errNotSignedIn = errors.New("not signed in")

// errLocked is a request of an account UnderDoc locked (T-33).
var errLocked = errors.New("locked")

// errRefused is a request the gate passed on in a way UnderDoc does not take: a Remote header or a claim of the token the
// gate's client refuses, such as a missing or unknown Remote-Kind while it is required (ADR-32, B-3).
var errRefused = errors.New("refused")

// who finds who sent a request: the person the gate's client checked, bound to their account, else the user that stands
// in for development. It fails with errNotSignedIn, or with db.ErrQuota for a person new to a tenant that has as many
// accounts as its hoster allows.
func (h *handler) who(r *http.Request) (account.User, error) {
	user, err := h.whoAny(r)
	// An agent administers nothing, also for an administrator (ADR-36): agents never manage rights. The delegated
	// administrator's permissions are decided by account.User.Has, which an agent never passes.
	if err == nil && user.Agent() {
		user.Admin, user.AdminRole = false, false
	}
	return user, err
}

func (h *handler) whoAny(r *http.Request) (account.User, error) {
	ctx := r.Context()
	// Who someone is, how they signed in and what kind of account they have come only from what the gate's client
	// checked, never raw from a header. The role of the app makes an administrator (ADR-35). With many tenants the
	// client also checks that the gate names the tenant UnderDoc found for the host (T-45).
	t, _ := tenant.From(ctx)
	user, err := h.options.GateClient.IdentifyTenant(r, t)
	if err == nil {
		user.AdminRole = user.Admin
		return h.bindGate(ctx, user)
	}
	// A service account no administrator allowed, and what the gate passed on wrongly, are refused, not taken for
	// nobody signed in: the gate did sign someone in (B-3).
	if errors.Is(err, account.ErrService) {
		return account.User{}, account.ErrService
	}
	// In signed mode a Remote header beside no identity token, or one that differs from it, is refused too (T-117).
	if errors.Is(err, tinysesam.ErrHeader) || errors.Is(err, tinysesam.ErrClaims) || errors.Is(err, tinysesam.ErrTenant) ||
		errors.Is(err, tinysesam.ErrHeaderMismatch) {
		return account.User{}, errRefused
	}
	if h.options.DevUser != nil {
		user := *h.options.DevUser
		user.Admin = h.options.GateClient.HasAdminRole(user.Groups)
		user.AdminRole = user.Admin
		user.Spaces = h.options.GateClient.HasSpacesRole(user.Groups)
		user.Delegate = h.options.GateClient.HasDelegateRole(user.Groups)
		user.AuthKind = account.AuthSession
		if user.RemoteID == "" {
			return user, nil
		}
		return h.bindGate(ctx, user)
	}
	// The reason is kept for the answer and the log (B-41).
	return account.User{}, fmt.Errorf("%w: %w", errNotSignedIn, err)
}

// bindGate turns a person of the gate into the account of the tenant bound to their lasting ID (ADR-35), made at first
// contact. The account is written at most every few minutes; in between, what was bound is kept in memory, unless the
// gate says something else of the person than when it was bound: then it is written at once, so that a group the gate
// takes away reads nothing from the next request on, not after minutes (T-39 review). An account marked as an
// administrator (the emergency access) administers like one with the role.
func (h *handler) bindGate(ctx context.Context, user account.User) (account.User, error) {
	if h.options.DB == nil {
		return user, nil
	}
	t, _ := tenant.From(ctx)
	key := t + "\x00" + user.RemoteID
	h.boundMu.Lock()
	b, ok := h.bound[key]
	h.boundMu.Unlock()
	person, groups := boundPrint(user)
	session := user.AuthKind == account.AuthSession
	if !ok || time.Since(b.at) >= 5*time.Minute || b.person != person || session && b.groups != groups {
		// The groups are written from a session alone (BindGate): what a key or an agent says of them is not compared.
		kept := b.groups
		if session {
			kept = groups
		}
		a, err := h.options.DB.BindGate(ctx, user)
		if err != nil {
			if !errors.Is(err, db.ErrQuota) {
				h.log.Error("account not bound", slog.String("error", err.Error()))
			}
			return account.User{}, err
		}
		b = boundAccount{id: a.ID, admin: a.Admin, locked: a.Locked, at: time.Now(), person: person, groups: kept}
		// An account whose sign-in beside a change of rights is still to be settled is bound again at its next request,
		// which settles it once the lock of the rights is free (T-85).
		if !a.Unsettled {
			h.boundMu.Lock()
			h.bound[key] = b
			h.boundMu.Unlock()
		}
	}
	// An account UnderDoc locked comes in through no way: the workspace, the API and MCP alike (T-33).
	if b.locked {
		return account.User{}, errLocked
	}
	user.ID = b.id
	user.Admin = user.Admin || b.admin
	return user, nil
}

// forget drops what was kept of the account bound to a lasting ID, so that a lock or an unlock holds from the next
// request on, not after minutes.
func (h *handler) forget(remoteID string) {
	h.boundMu.Lock()
	defer h.boundMu.Unlock()
	for key := range h.bound {
		if strings.HasSuffix(key, "\x00"+remoteID) {
			delete(h.bound, key)
		}
	}
}

// boundAccount is the account a lasting ID of the gate was bound to, when that was read, and what the gate said of the
// person then (boundPrint).
type boundAccount struct {
	id     string
	admin  bool
	locked bool
	at     time.Time
	person string
	groups string
}

// boundPrint is what BindGate writes of a person, in two parts: what every request says, and the groups and levels a
// session says. A difference to what was bound writes the account again.
func boundPrint(user account.User) (person, groups string) {
	person = strings.Join([]string{user.Login, user.Name, user.Email, user.GateKind, user.Kind}, "\x00")
	sorted := slices.Clone(user.Groups)
	slices.Sort(sorted)
	groups = fmt.Sprintf("%v\x00%v\x00%v\x00%v\x00%s", user.Admin, user.AdminRole, user.Delegate, user.Auditor, strings.Join(sorted, "\x00"))
	return person, groups
}

// public tells the paths that answer without anyone signed in: those of share links, which carry a token of their own.
func public(r *http.Request) bool { return isShare(r) }

// notSignedIn answers a request without anyone signed in: UnderDoc is reached through its gate, which signs people in.
func (h *handler) notSignedIn(w http.ResponseWriter, r *http.Request) {
	h.message(w, r, http.StatusUnauthorized, message{
		Title: "Not signed in",
		Text:  "UnderDoc is reached through its sign-in gate, which tells it who you are. This request came without it.",
		Link:  "Try again",
	})
}

// refused answers a request the gate passed on but UnderDoc does not take (B-3).
func (h *handler) refused(w http.ResponseWriter, r *http.Request, err error) {
	text := "The sign-in gate passed this request on in a way UnderDoc does not take. Whoever runs the gate can tell why."
	switch {
	case errors.Is(err, account.ErrService):
		text = "This service account may not use UnderDoc. An administrator allows it by its ID in the gate."
	case errors.Is(err, errLocked):
		h.message(w, r, http.StatusForbidden, message{Title: "Locked", Text: "This account is locked in UnderDoc. Nothing of it is lost. Ask a group admin or an administrator.", Link: "Try again"})
		return
	}
	h.message(w, r, http.StatusForbidden, message{Title: "Refused", Text: text, Link: "Try again"})
}

// quotaText says that a tenant has as many accounts as its hoster allows.
const quotaText = "This workspace has as many accounts as its hoster allows. Ask its administrator."

func (h *handler) page(w http.ResponseWriter, r *http.Request, status int, name string, view any) {
	var out bytes.Buffer
	if err := h.pages[h.language(r)].ExecuteTemplate(&out, name, view); err != nil {
		h.log.Error("template failed", slog.String("template", name), slog.String("error", err.Error()))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(out.Bytes())
}

func (h *handler) tenantName(ctx context.Context) string {
	if h.options.Tenants != tenant.ModeMany {
		return "UnderDoc"
	}
	t, _ := tenant.From(ctx)
	if found, err := h.options.DB.Tenant(ctx, t); err == nil {
		return found.Name
	}
	return "UnderDoc"
}

// formOK reads a form sent from a page of this application, and refuses one from anywhere else.
func (h *handler) formOK(w http.ResponseWriter, r *http.Request) bool {
	if !sameOrigin(r) {
		h.message(w, r, http.StatusForbidden, message{Title: "Not from here", Text: "This form came from another site.", Link: "To the start"})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, formLimit)
	if err := r.ParseForm(); err != nil {
		h.message(w, r, http.StatusBadRequest, message{Title: "Bad request", Text: "The form could not be read.", Link: "To the start"})
		return false
	}
	return true
}

// failedPage logs what failed and answers with an error that names nothing of it.
func (h *handler) failedPage(w http.ResponseWriter, err error, what string) {
	if requestGaveUp(w) {
		return
	}
	if gaveWay(w, err) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": db.ErrTryAgain.Error()})
		return
	}
	h.log.Error(what+" failed", slog.String("error", err.Error()))
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

// me returns who is signed in.
func (h *handler) me(r *http.Request) account.User {
	user, _ := account.From(r.Context())
	return user
}

// administers tells whether the user of a request administers the tenant: never an agent, a service account included
// (account.User.Agent), whatever a role or a mark says (ADR-36, B-4).
func administers(user account.User) bool {
	return user.Admin && !user.Agent()
}

// adminOnly lets an administrator of the tenant through, and answers anyone else that there is nothing.
func (h *handler) adminOnly(w http.ResponseWriter, r *http.Request) bool {
	if h.options.DB == nil || !administers(h.me(r)) {
		h.notFound(w, r)
		return false
	}
	return true
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// requestOrigin is the origin the browser sees: https, but http on the own machine.
func requestOrigin(r *http.Request) string {
	if host := tenant.Host(r.Host); host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return "http://" + r.Host
	}
	return "https://" + r.Host
}

// isAdmin tells whether the viewer administers the tenant.
func (h *handler) isAdmin(r *http.Request) bool { return h.me(r).Admin }
