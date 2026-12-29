// SPDX-License-Identifier: MIT

package account

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/account/gatetest"
)

// jwks is the key set document of the public keys.
func jwks(keys ...ed25519.PublicKey) []byte {
	var entries []map[string]string
	for _, pub := range keys {
		entries = append(entries, map[string]string{"kty": "OKP", "crv": "Ed25519", "use": "sig", "alg": "EdDSA",
			"x": base64.RawURLEncoding.EncodeToString(pub), "kid": tinysesam.KeyID(pub)})
	}
	doc, _ := json.Marshal(map[string]any{"keys": entries})
	return doc
}

func gatetestPublic(t *testing.T) ed25519.PublicKey {
	raw, err := base64.StdEncoding.DecodeString(gatetest.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// keySetServer serves the gate's identity key set and counts the fetches.
func keySetServer(t *testing.T, keys ...ed25519.PublicKey) (string, *atomic.Int64) {
	var fetches atomic.Int64
	doc := jwks(keys...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		w.Header().Set("Cache-Control", "max-age=300")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(doc)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/auth/identity/jwks.json", &fetches
}

// With many tenants every host's client fetches the gate's key set through one cache (T-159): twenty tenants, at once,
// make one fetch, not twenty. The separation of the tenants is the same as with a cache for each: a token the gate
// signed for acme, or for main, fails at globex's host by its issuer, audience or tenant, with the cache warm.
func TestOneKeySetForAllTenants(t *testing.T) {
	address, fetches := keySetServer(t, gatetestPublic(t))
	g := newGate(t, GateConfig{Mode: GateSigned, Tenants: true, Issuer: "https://auth.example.com",
		TenantIssuer: "https://{tenant}.auth.example.com", JWKSURL: address})
	at := func(tenantID, header string, claims map[string]any) *http.Request {
		r := signed(person(map[string]string{"Remote-Tenant": header}), claims)
		r.Host = tenantID + ".docs.example"
		return r
	}
	own := func(tenantID string) map[string]any {
		return map[string]any{"iss": "https://" + tenantID + ".auth.example.com", "aud": tenantID + ".docs.example", "ts_tenant": tenantID}
	}
	var wg sync.WaitGroup
	failed := make(chan error, 40)
	for round := range 2 {
		for i := range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				id := fmt.Sprintf("t%d", i)
				if _, err := g.IdentifyTenant(at(id, id, own(id)), id); err != nil {
					failed <- fmt.Errorf("round %d, %s's own token: %w", round, id, err)
				}
			}()
		}
		wg.Wait()
	}
	close(failed)
	for err := range failed {
		t.Error(err)
	}
	if n := fetches.Load(); n != 1 {
		t.Errorf("twenty tenants fetched the key set %d times, want once", n)
	}
	// globex's own token passes, acme's and main's do not, whatever cache holds the key.
	for _, id := range []string{"acme", "globex"} {
		if _, err := g.IdentifyTenant(at(id, id, own(id)), id); err != nil {
			t.Errorf("%s's own token: %v", id, err)
		}
	}
	for name, c := range map[string]struct {
		claims map[string]any
		want   error
	}{
		"acme's token":                       {own("acme"), tinysesam.ErrIssuer},
		"main's issuer for globex's host":    {map[string]any{"iss": "https://auth.example.com", "aud": "globex.docs.example", "ts_tenant": "globex"}, tinysesam.ErrIssuer},
		"globex's issuer for acme's host":    {map[string]any{"iss": "https://globex.auth.example.com", "aud": "acme.docs.example", "ts_tenant": "globex"}, tinysesam.ErrAudience},
		"globex's issuer and host, for acme": {map[string]any{"iss": "https://globex.auth.example.com", "aud": "globex.docs.example", "ts_tenant": "acme"}, tinysesam.ErrHeaderMismatch},
	} {
		if _, err := g.IdentifyTenant(at("globex", "globex", c.claims), "globex"); !errors.Is(err, c.want) {
			t.Errorf("%s at globex: %v, want %v", name, err, c.want)
		}
	}
	if n := fetches.Load(); n != 1 {
		t.Errorf("the key set was fetched %d times, want once", n)
	}
}

// A host of the shared cache that asks again with the newest set in hand met a kid it does not know: that goes to the
// gate, and the others take the new set from the cache. A stale set is fetched again, a failure never answered with
// the old set, and a set from the cache ends its freshness with the cache's (T-159).
func TestTheKeyShareFollowsTheGate(t *testing.T) {
	first, second := gatetestPublic(t), ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	var mu sync.Mutex
	doc, status, fetches := jwks(first), http.StatusOK, 0
	now := time.Unix(1_800_000_000, 0)
	s, err := newKeyShare("https://auth.example.com/auth/identity/jwks.json")
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	s.base = roundTrip(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		fetches++
		return &http.Response{StatusCode: status, Header: http.Header{"Cache-Control": {"max-age=300"}},
			Body: io.NopCloser(strings.NewReader(string(doc))), Request: r}, nil
	})
	get := func(c *http.Client) (int, string, string) {
		t.Helper()
		resp, err := c.Get("https://auth.example.com/auth/identity/jwks.json")
		if err != nil {
			return 0, "", err.Error()
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Cache-Control"), string(body)
	}
	count := func() int { mu.Lock(); defer mu.Unlock(); return fetches }
	set := func(d []byte, st int) { mu.Lock(); defer mu.Unlock(); doc, status = d, st }
	later := func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
	one, two := s.client(), s.client()
	if st, _, body := get(one); st != 200 || !strings.Contains(body, tinysesam.KeyID(first)) || count() != 1 {
		t.Fatalf("the first fetch: %d %q, %d fetches", st, body, count())
	}
	later(100 * time.Second)
	if st, cc, _ := get(two); st != 200 || cc != "max-age=200" || count() != 1 {
		t.Errorf("another host takes the cached set with what is left of its freshness: %d %q, %d fetches", st, cc, count())
	}
	// The gate rotates a key in: the host that does not know the kid fetches, the other takes the new set.
	set(jwks(first, second), http.StatusOK)
	if _, cc, body := get(one); !strings.Contains(body, tinysesam.KeyID(second)) || cc != "max-age=300" || count() != 2 {
		t.Errorf("an unknown kid with the newest set in hand goes to the gate: %q %q, %d fetches", cc, body, count())
	}
	if _, _, body := get(two); !strings.Contains(body, tinysesam.KeyID(second)) || count() != 2 {
		t.Errorf("the other host takes the new set from the cache: %q, %d fetches", body, count())
	}
	if get(two); count() != 3 {
		t.Errorf("an unknown kid at the other host goes to the gate as well: %d fetches", count())
	}
	// Stale, it is fetched again, for a new host as for one that had it.
	later(301 * time.Second)
	if get(s.client()); count() != 4 {
		t.Errorf("a stale set comes from the gate: %d fetches", count())
	}
	// A failure after the freshness is passed on, never the old set: the client's own rule for a stale set decides.
	later(301 * time.Second)
	set([]byte(`{"error":"boom"}`), http.StatusInternalServerError)
	for _, c := range []*http.Client{one, two, s.client()} {
		if st, _, body := get(c); st != http.StatusInternalServerError || strings.Contains(body, "keys") {
			t.Errorf("a failed fetch after the freshness is answered with %d %q", st, body)
		}
	}
	// Something that is no key set is passed on and never kept.
	set([]byte(`{"keys":[]}`), http.StatusOK)
	get(one)
	if get(two); count() != 9 {
		t.Errorf("a key set without a key was kept: %d fetches", count())
	}
	// Many hosts at once with a stale cache: one fetch, the others wait for it.
	set(jwks(first), http.StatusOK)
	before := count()
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if st, _, _ := get(s.client()); st != 200 {
				t.Errorf("a host at once with others: %d", st)
			}
		}()
	}
	wg.Wait()
	if n := count() - before; n != 1 {
		t.Errorf("ten hosts at once fetched %d times, want once", n)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
