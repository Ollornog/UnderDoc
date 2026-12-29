// SPDX-License-Identifier: MIT

//go:build gate

package account_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// identityFacts are what scripts/gate/mint_identity.py signed with the gate's identity key for the administrator boss:
// the Remote headers of the gate's answer, the token the gate issues for UnderDoc's host with them, and two it never
// hands out.
type identityFacts struct {
	Headers   map[string]string `json:"headers"`
	Valid     string            `json:"valid"`
	OtherHost string            `json:"other_host"`
	Expired   string            `json:"expired"`
}

// TestSignedIdentityOfTheBuiltInGate (T-117): UnderDoc in signed mode believes the gate's headers only together with
// the identity token the gate signed for them and for its host. scripts/check-gate.sh starts it here without the
// address of Caddy (UNDERDOC_GATE_PROXIES empty), so that nothing but the signature stands between this machine and an
// administrator: the attacks of the review of T-39 come straight at UnderDoc, beside Caddy. Through Caddy, a token the
// browser sends goes, and the gate's own takes its place.
func TestSignedIdentityOfTheBuiltInGate(t *testing.T) {
	s := builtInGate(t)
	direct := os.Getenv("UNDERDOC_TEST_DIRECT")
	raw, err := os.ReadFile(os.Getenv("UNDERDOC_TEST_GATE_IDENTITY"))
	if direct == "" || err != nil {
		t.Fatalf("scripts/check-gate.sh names UnderDoc's address (UNDERDOC_TEST_DIRECT) and the tokens (UNDERDOC_TEST_GATE_IDENTITY): %v", err)
	}
	var id identityFacts
	if err := json.Unmarshal(raw, &id); err != nil || id.Valid == "" || id.Headers["Remote-User"] != "boss" {
		t.Fatalf("the tokens of the gate: %v %+v", err, id.Headers)
	}
	send := func(token string, change map[string]string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, direct+"/api/state", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = wikiHost
		for k, v := range id.Headers {
			req.Header.Set(k, v)
		}
		for k, v := range change {
			req.Header.Set(k, v)
		}
		if token != "" {
			req.Header.Set("X-TinySesam-Identity", token)
		}
		resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("UnderDoc is not reached beside Caddy: %v", err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, string(body)
	}
	// The control: what the gate signed, as the gate said it, is the administrator. Without it every refusal below
	// would prove nothing.
	if status, body := send(id.Valid, nil); status != http.StatusOK || !strings.Contains(body, `"login":"boss"`) || !strings.Contains(body, `"admin":true`) {
		t.Fatalf("the gate's token with its headers: %d %.300s", status, body)
	}
	for name, c := range map[string]struct {
		token  string
		change map[string]string
		want   int
	}{
		// A header from this machine without the gate's token: as the review of T-39 forged it.
		"Remote headers without a token": {"", nil, http.StatusForbidden},
		// A valid token beside a header that says something else: another person, the role of administrators.
		"another person beside the token": {id.Valid, map[string]string{"Remote-User": "lead"}, http.StatusForbidden},
		"another role beside the token":   {id.Valid, map[string]string{"Remote-Groups": "underdoc-user,underdoc-admin,admin"}, http.StatusForbidden},
		// What the gate signed for another host, and what has expired.
		"a token of another host": {id.OtherHost, nil, http.StatusUnauthorized},
		"an expired token":        {id.Expired, nil, http.StatusUnauthorized},
		// A token made up by anyone: signed by no key of the gate.
		"a forged token": {"eyJhbGciOiJFZERTQSIsInR5cCI6InRpbnlzZXNhbS1pZGVudGl0eStqd3QiLCJraWQiOiIwMDAwMDAwMDAwMDAwMDAwIn0.e30.AAAA", nil, http.StatusUnauthorized},
	} {
		if status, body := send(c.token, c.change); status != c.want || strings.Contains(body, `"admin":true`) {
			t.Errorf("%s: %d %.200s, want %d", name, status, body, c.want)
		}
	}
	// Through Caddy: the administrator's token and headers from the browser of lead count for nothing, the gate signs
	// lead.
	forged := map[string]string{"X-TinySesam-Identity": id.Valid}
	for k, v := range id.Headers {
		forged[k] = v
	}
	if who := s.state(s.withSession("lead"), forged); who.Login != "lead" || who.Admin {
		t.Errorf("a browser's token through Caddy: %+v", who)
	}
	a := call(t, s.browser(), http.MethodGet, "https://"+wikiHost+"/api/state", nil, forged)
	if a.url.Host != authHost || !strings.HasPrefix(a.url.Path, "/auth/login") {
		t.Errorf("a browser without a session but with the administrator's token through Caddy: %d at %s", a.status, a.url)
	}
}
