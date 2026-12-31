// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/account/gatetest"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/folder"
	"github.com/Ollornog/UnderDoc/internal/library"
)

// A refused identity token (B-41).

// refusalSite is a site in signed mode that expects the audience given, and what it logs.
func refusalSite(t *testing.T, audience string) (http.Handler, *bytes.Buffer) {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	lines := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(lines, nil))
	handler, err := New(library.NewStore(folder.New(t.TempDir()), log), log, Options{DB: database,
		GateClient: gateOf(t, account.GateConfig{Mode: account.GateSigned, Issuer: gatetest.Issuer, Audience: audience,
			Keys: []string{gatetest.PublicKey()}})})
	if err != nil {
		t.Fatal(err)
	}
	return handler, lines
}

// signedAgent is anna's agent as the gate's proxy passes it on in signed mode, with its identity token.
func signedAgent() (map[string]string, string) {
	token := gatetest.Identity("1007", map[string]any{"ts_user": "anna", "ts_name": "Anna Berg",
		"ts_email": "anna@example.com", "ts_groups": annasAgent["Remote-Groups"], "ts_auth": "oauth"})
	headers := merged2(annasAgent, map[string]string{tinysesam.DefaultIdentityHeader: token})
	delete(headers, "Sec-Fetch-Site")
	return headers, token
}

func TestARefusedTokenTellsAProgram(t *testing.T) {
	expected := gatetest.Audience + "|roles=x"
	handler, lines := refusalSite(t, expected)
	headers, token := signedAgent()
	const challenge = `Bearer resource_metadata="https://example.com/.well-known/oauth-protected-resource/mcp", error="invalid_token"`
	check := func(what string, got *httptest.ResponseRecorder) {
		t.Helper()
		if got.Code != http.StatusUnauthorized || got.Header().Get("WWW-Authenticate") != challenge ||
			!strings.HasPrefix(got.Header().Get("Content-Type"), "application/json") ||
			got.Body.String() != "{\"error\":\"not signed in\"}\n" {
			t.Errorf("%s = %d %q %q %s", what, got.Code, got.Header().Get("WWW-Authenticate"), got.Header().Get("Content-Type"), got.Body.String())
		}
	}
	get := func(target string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		for name, value := range headers {
			request.Header.Set(name, value)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	check("/mcp", rawMCP(handler, headers, listTools))
	check("/mcp again", rawMCP(handler, headers, listTools))
	check("/api/state", get("/api/state"))
	page := get("/")
	if page.Code != http.StatusUnauthorized || page.Header().Get("WWW-Authenticate") != "" ||
		!strings.Contains(page.Body.String(), "Not signed in") || strings.Contains(page.Body.String(), "roles=x") {
		t.Errorf("a browser = %d %s", page.Code, page.Body.String())
	}
	got := lines.String()
	if n := strings.Count(got, `"msg":"identity token refused"`); n != 1 {
		t.Errorf("%d lines of the refusal: %s", n, got)
	}
	if !strings.Contains(got, `"reason":"audience does not match","expected_audience":"`+expected+`"`) {
		t.Errorf("the reason: %s", got)
	}
	for _, part := range strings.Split(token, ".") {
		if strings.Contains(got, part) {
			t.Errorf("the log has the token: %s", got)
		}
	}
}

// TestARefusedGateTokenTellsAProgram: token mode answers the same way.
func TestARefusedGateTokenTellsAProgram(t *testing.T) {
	s := newSite(t, Options{GateClient: gateOf(t, tokenConfig())}, sample)
	got := s.raw(http.MethodGet, "/api/state", "", "", gatetest.Token("1007", map[string]any{"aud": "other.example.com"}), nil)
	if got.Code != http.StatusUnauthorized || !strings.Contains(got.Header().Get("WWW-Authenticate"), `error="invalid_token"`) ||
		strings.Contains(got.Body.String(), "other.example.com") {
		t.Errorf("another audience = %d %q %s", got.Code, got.Header().Get("WWW-Authenticate"), got.Body.String())
	}
}

// TestWithoutATokenNothingChanges: no token, no challenge of a refused one and no line in the log.
func TestWithoutATokenNothingChanges(t *testing.T) {
	handler, lines := refusalSite(t, gatetest.Audience)
	got := rawMCP(handler, map[string]string{}, listTools)
	if got.Code != http.StatusUnauthorized || got.Header().Get("WWW-Authenticate") != "" || !strings.Contains(got.Body.String(), "Not signed in") {
		t.Errorf("without a token = %d %q %s", got.Code, got.Header().Get("WWW-Authenticate"), got.Body.String())
	}
	if strings.Contains(lines.String(), "token refused") {
		t.Errorf("logged: %s", lines.String())
	}
	headers, _ := signedAgent()
	if got := rawMCP(handler, headers, listTools); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"name":"read"`) {
		t.Errorf("the right token = %d %s", got.Code, got.Body.String())
	}
}
