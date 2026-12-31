// SPDX-License-Identifier: MIT

//go:build gate

package account_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/gateapi"
)

// An invitation at the real gate (T-33, T-158, T-173). The roles of an invitation are asked of the gate before each one.
// The first test runs while the role of UnderDoc's allowlist carries nothing of the administrators: the invitation
// makes the account. scripts/check-gate.sh then gives that role the permission of administrators, as an operator could
// in the panel, and runs TestRefusedInvitationAtTheBuiltInGate against the same UnderDoc, which was not started again.

// send posts JSON to UnderDoc's API as the person of the browser, as the pages of the app do.
func (s *stack) send(b *http.Client, path, body string) (int, map[string]any) {
	s.t.Helper()
	req, err := http.NewRequest(http.MethodPost, "https://"+wikiHost+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := b.Do(req)
	if err != nil {
		s.t.Fatalf("POST %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		s.t.Fatalf("POST %s: %d, not an answer of the API: %.300s", path, resp.StatusCode, raw)
	}
	return resp.StatusCode, out
}

// inviteInto makes a group as boss and invites the login into it.
func (s *stack) inviteInto(group, login string) (int, map[string]any) {
	s.t.Helper()
	boss := s.withSession("boss")
	// The first visit goes through the gate's redirects to UnderDoc's host, which would turn a POST into a GET.
	s.state(boss, nil)
	code, made := s.send(boss, "/api/groups", `{"name":"`+group+`"}`)
	id, _ := made["id"].(string)
	if code != http.StatusCreated || id == "" {
		s.t.Fatalf("boss makes the group %s: %d %v", group, code, made)
	}
	return s.send(boss, "/api/groups/"+id+"/invite", `{"login":"`+login+`","name":"Invited Person"}`)
}

// accountsOfUnderDoc are the logins of the accounts UnderDoc's service account manages in the gate.
func (s *stack) accountsOfUnderDoc() []string {
	s.t.Helper()
	b := s.browser()
	b.Jar = nil
	b.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	keyFile := filepath.Join(s.t.TempDir(), "service.key")
	if err := os.WriteFile(keyFile, []byte(s.facts.Key+"\n"), 0o600); err != nil {
		s.t.Fatal(err)
	}
	client, err := gateapi.New(gateapi.Config{URL: "https://" + authHost, KeyFile: keyFile, HTTP: b})
	if err != nil {
		s.t.Fatal(err)
	}
	var logins []string
	for after := ""; ; {
		accounts, next, err := client.List(context.Background(), after)
		if err != nil {
			s.t.Fatalf("the gate's account API: %v", err)
		}
		for _, a := range accounts {
			logins = append(logins, a.Username)
		}
		if next == "" {
			return logins
		}
		after = next
	}
}

func TestTheBuiltInGateInvites(t *testing.T) {
	s := builtInGate(t)
	code, out := s.inviteInto("Invited before", "invited-before")
	if link, _ := out["link"].(string); code != http.StatusOK || !strings.HasPrefix(link, "https://"+authHost+"/") {
		t.Fatalf("an invitation with a role that carries nothing of the administrators: %d %v", code, out)
	}
	if got := s.accountsOfUnderDoc(); !slices.Contains(got, "invited-before") {
		t.Errorf("the gate has no account invited-before, only %v", got)
	}
}

func TestRefusedInvitationAtTheBuiltInGate(t *testing.T) {
	s := builtInGate(t)
	code, out := s.inviteInto("Invited after", "invited-after")
	message, _ := out["error"].(string)
	if code != http.StatusConflict || !strings.Contains(message, "underdoc-user carries a permission of administrators") {
		t.Fatalf("an invitation with a role that makes administrators: %d %v", code, out)
	}
	got := s.accountsOfUnderDoc()
	// The account of the first test is there, so an empty list would not prove anything.
	if !slices.Contains(got, "invited-before") {
		t.Fatalf("the gate does not list the account invited before: %v", got)
	}
	if slices.Contains(got, "invited-after") {
		t.Errorf("the refused invitation made the account in the gate: %v", got)
	}
}
