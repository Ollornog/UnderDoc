// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/account/gatetest"
)

// A header of the gate with a name of its own is no header the proxy's `request_header -Remote-*` lines strip: the
// start says that the proxy must remove each of them, by name (T-98 review). The default names say nothing.
func TestTheStartNamesRenamedHeaders(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"the default names": {nil, nil},
		"permissions":       {map[string]string{"UNDERDOC_GATE_HEADER_PERMISSIONS": "X-Wiki-Perms"}, []string{"X-Wiki-Perms"}},
		"two":               {map[string]string{"UNDERDOC_GATE_HEADER_GROUPS": "X-Wiki-Roles", "UNDERDOC_GATE_HEADER_ID": "X-Wiki-Id"}, []string{"X-Wiki-Id, X-Wiki-Roles"}},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			var out bytes.Buffer
			if _, err := readGateConfig(slog.New(slog.NewTextHandler(&out, nil))); err != nil {
				t.Fatal(err)
			}
			warned := strings.Contains(out.String(), "the proxy must remove each of them")
			if warned != (len(c.want) > 0) {
				t.Fatalf("warned %v: %s", warned, out.String())
			}
			for _, h := range c.want {
				if !strings.Contains(out.String(), h) {
					t.Errorf("the warning does not name %s: %s", h, out.String())
				}
			}
		})
	}
}

// Signed mode is the default (T-117, review round 6): without UNDERDOC_GATE_MODE the start wants the gate's issuer,
// audience and keys, and stops with them named where they are missing; header mode is there by name alone, and only with
// the proxy's addresses.
func TestTheStartTakesSignedModeByDefault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UNDERDOC_ADDR", freeAddr(t))
	t.Setenv("UNDERDOC_HEALTH_ADDR", freeAddr(t))
	start := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return serve(ctx, dir, io.Discard)
	}
	if err := start(); err == nil || !strings.Contains(err.Error(), "signed mode, the default") || !strings.Contains(err.Error(), "UNDERDOC_GATE_ISSUER") {
		t.Errorf("no mode and nothing of the gate: %v", err)
	}
	// Header mode by name, without the proxy's addresses: the start stops, not a warning.
	t.Setenv("UNDERDOC_GATE_MODE", "header")
	if err := start(); err == nil || !strings.Contains(err.Error(), "UNDERDOC_GATE_PROXIES") {
		t.Errorf("header mode without proxies: %v", err)
	}
	t.Setenv("UNDERDOC_GATE_MODE", "")
	t.Setenv("UNDERDOC_GATE_ISSUER", gatetest.Issuer)
	t.Setenv("UNDERDOC_GATE_AUDIENCE", gatetest.Audience)
	t.Setenv("UNDERDOC_GATE_KEYS", gatetest.PublicKey())
	cfg, err := readGateConfig(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	gate, err := account.NewGate(cfg)
	if err != nil || gate.Mode() != account.GateSigned {
		t.Fatalf("no mode with the gate's keys: %v", err)
	}
	// Remote headers alone, from the proxy's own address, sign nobody in.
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:40000"
	r.Header.Set("Remote-User", "anna")
	r.Header.Set("Remote-Id", "7")
	r.Header.Set("Remote-Kind", "user")
	if _, err := gate.Identify(r); !errors.Is(err, tinysesam.ErrHeaderMismatch) {
		t.Errorf("the Remote headers without a token: %v", err)
	}
}

// In signed mode without the proxy's addresses a token copied from a request could be replayed from wherever UnderDoc
// can be reached (TinySesam's clients/go README): the start warns where it listens beyond loopback, and nowhere else.
func TestTheStartWarnsOfReplayBeyondLoopback(t *testing.T) {
	const warning = "could be replayed from any address"
	for name, c := range map[string]struct {
		mode, addr, proxies string
		warn                bool
	}{
		"signed, all addresses":        {"", ":8080", "", true},
		"signed, a LAN address":        {"signed", "192.0.2.10:8080", "", true},
		"signed, loopback":             {"", "127.0.0.1:8080", "", false},
		"signed, loopback v6":          {"signed", "[::1]:8080", "", false},
		"signed, localhost":            {"", "localhost:8080", "", false},
		"signed, the proxy named":      {"", ":8080", "10.0.0.2/32", false},
		"header, all, the proxy named": {"header", ":8080", "10.0.0.2/32", false},
		"token, all addresses":         {"token", ":8080", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("UNDERDOC_GATE_MODE", c.mode)
			t.Setenv("UNDERDOC_ADDR", c.addr)
			t.Setenv("UNDERDOC_GATE_PROXIES", c.proxies)
			var out bytes.Buffer
			if _, err := readGateConfig(slog.New(slog.NewTextHandler(&out, nil))); err != nil {
				t.Fatal(err)
			}
			if warned := strings.Contains(out.String(), warning); warned != c.warn {
				t.Errorf("warned %v: %s", warned, out.String())
			}
		})
	}
}
