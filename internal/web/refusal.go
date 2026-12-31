// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// A token of the gate that UnderDoc refuses (B-41): the gate passed the request on, so signing in at the gate again does
// not tell a program what is wrong, and the settings of UnderDoc are the usual cause. A program gets an answer it can
// read, and the log of the server names the reason.

// refusalLogEvery is the brake of the log: each reason of each tenant once in this time.
const refusalLogEvery = 10 * time.Minute

// tokenRefusal tells why a token was refused. reason is empty for a request without a token, and for everything that is
// no refusal of one; invalid says that the token was checked and does not hold, which a missing key set cannot say.
func tokenRefusal(mode string, err error) (reason string, invalid bool) {
	if mode == account.GateHeader {
		return "", false
	}
	if errors.Is(err, account.ErrNoID) {
		return "no lasting ID of the account (ts_id)", true
	}
	var refused *tinysesam.Error
	if !errors.As(err, &refused) {
		return "", false
	}
	switch refused.Class {
	case tinysesam.ClassUnauthenticated, tinysesam.ClassUntrustedPeer:
		return "", false
	case tinysesam.ClassKeyUnavailable, tinysesam.ClassJWKSInvalid:
		return "the identity keys of the gate could not be read", false
	case tinysesam.ClassAudience:
		return "audience does not match", true
	case tinysesam.ClassIssuer:
		return "issuer does not match", true
	case tinysesam.ClassExpired:
		return "expired", true
	case tinysesam.ClassNotYetValid:
		return "not valid yet (are the clocks right?)", true
	case tinysesam.ClassSignature:
		return "signature does not verify", true
	case tinysesam.ClassKid:
		return "signed with a key that is not in the key set", true
	}
	return string(refused.Class), true
}

// refusedToken logs a refused token and answers a program that sent one: JSON and the challenge of a protected resource
// (RFC 9728), as the gate answers a request without one. It tells nothing of the settings. It reports false for every
// request it did not answer: a browser gets the page as before.
func (h *handler) refusedToken(w http.ResponseWriter, r *http.Request, err error) bool {
	mode := h.options.GateClient.Mode()
	reason, invalid := tokenRefusal(mode, err)
	if reason == "" {
		return false
	}
	h.logRefusal(r, mode, reason, err)
	if !speaksJSON(r.URL.Path) {
		return false
	}
	challenge := `Bearer resource_metadata="` + requestOrigin(r) + "/.well-known/oauth-protected-resource" + MCPPath + `"`
	if invalid {
		challenge += `, error="invalid_token"`
	}
	w.Header().Set("WWW-Authenticate", challenge)
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
	return true
}

// logRefusal names the reason and what UnderDoc expected, never the token nor anything it says.
func (h *handler) logRefusal(r *http.Request, mode, reason string, err error) {
	t, _ := tenant.From(r.Context())
	if ok, _ := h.refusals.Take(t + "\x00" + reason); !ok {
		return
	}
	what := "identity token refused"
	if mode == account.GateToken {
		what = "gate token refused"
	}
	attrs := []any{slog.String("reason", reason)}
	issuer, audience := h.options.GateClient.Expected(r.Host, t)
	switch {
	case errors.Is(err, tinysesam.ErrAudience):
		attrs = append(attrs, slog.String("expected_audience", audience))
	case errors.Is(err, tinysesam.ErrIssuer):
		attrs = append(attrs, slog.String("expected_issuer", issuer))
	}
	h.log.Warn(what, attrs...)
}

// speaksJSON tells the paths whose callers read JSON: the API and the MCP server.
func speaksJSON(path string) bool {
	return path == MCPPath || strings.HasPrefix(path, MCPPath+"/") || strings.HasPrefix(path, "/api/")
}
