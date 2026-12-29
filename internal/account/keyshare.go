// SPDX-License-Identifier: MIT

package account

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"
)

// The freshness of a key set as the gate's client reads it from Cache-Control (TinySesam's spec, section 5): max-age,
// 300 s without one, never below 60 s nor above an hour.
const (
	keysDefaultFresh = 300 * time.Second
	keysMinFresh     = 60 * time.Second
	keysMaxFresh     = time.Hour
)

var keysMaxAge = regexp.MustCompile(`(?i)(?:^|,)\s*max-age\s*=\s*([0-9]+)\s*(?:,|$)`)

// errKeysShared is the answer to a host that waited for the fetch of another one, which brought no key set: the client
// keeps what it has and asks again by its own rules, as after any failed fetch.
var errKeysShared = errors.New("the shared fetch of the gate's key set brought none")

// keyShare is the one cache of the gate's identity key set for every host and tenant of signed mode (T-159). With many
// tenants UnderDoc keeps a client of the gate for each host, whose separation by issuer, audience and ts_tenant stays
// exactly as it is; each of those would fetch the key set on its own, N fetches per freshness window and N for each
// unknown kid. All of them fetch through keyShare instead, which holds the last key set of the address of
// UNDERDOC_GATE_JWKS_URL: one address, one cache.
//
// A host is given the cached set while it is fresh and newer than the one it had (generation): its first fetch and a
// refresh after its own freshness. A host that asks again with the newest set in hand has met a kid it does not know,
// so that request goes to the gate (one at a time, the others wait for it). A host that took a set from the cache made
// just before the gate rotated a key in meets the new kid with the set it just fetched; its client asks again after its
// own pause of ten seconds, and then the gate: a rotated key counts for it at that fetch, never later. A failed fetch is passed on as it is and never answered with the old set, so the client's rule for
// a stale set (used at most an hour past its freshness) holds.
type keyShare struct {
	url  string
	base http.RoundTripper
	now  func() time.Time

	mu      sync.Mutex
	gen     uint64
	body    []byte
	until   time.Time     // the end of the set's freshness
	running chan struct{} // closed when the fetch that runs has ended; nil when none runs
}

// newKeyShare is the cache of the key set at address, as the client's request will name it.
func newKeyShare(address string) (*keyShare, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	return &keyShare{url: u.String(), base: http.DefaultTransport, now: time.Now}, nil
}

// client is the HTTP client of one host's client of the gate: its own generation, the shared cache.
func (s *keyShare) client() *http.Client {
	return &http.Client{Transport: &keyShareHost{share: s}}
}

// keyShareHost is the transport of one host: the generation of the set it was given last.
type keyShareHost struct {
	share *keyShare
	seen  uint64 // guarded by share.mu
}

func (h *keyShareHost) RoundTrip(r *http.Request) (*http.Response, error) {
	s := h.share
	if r.Method != http.MethodGet || r.URL.String() != s.url {
		// A redirect of the gate or anything else: straight through, under the client's own rules.
		return s.base.RoundTrip(r)
	}
	s.mu.Lock()
	for s.running != nil {
		done := s.running
		s.mu.Unlock()
		select {
		case <-done:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		s.mu.Lock()
		if s.gen <= h.seen {
			// The fetch this host waited for brought nothing newer than what it holds.
			s.mu.Unlock()
			return nil, errKeysShared
		}
	}
	if now := s.now(); s.body != nil && s.gen > h.seen && now.Before(s.until) {
		h.seen = s.gen
		resp := s.answer(r, now)
		s.mu.Unlock()
		return resp, nil
	}
	done := make(chan struct{})
	s.running = done
	s.mu.Unlock()
	// Whatever the fetch does, a panic too, the fetch is over for those who wait for it.
	locked := false
	defer func() {
		if !locked {
			s.mu.Lock()
		}
		s.running = nil
		close(done)
		s.mu.Unlock()
	}()
	resp, body, err := s.fetch(r)
	s.mu.Lock()
	locked = true
	if err != nil || body == nil {
		return resp, err
	}
	now := s.now()
	s.gen++
	s.body, s.until, h.seen = body, now.Add(keysFreshness(resp.Header.Values("Cache-Control"))), s.gen
	return s.answer(r, now), nil
}

// fetch asks the gate for the key set. body is the document where it is one to keep: a 200 that the client could read
// as a key set with at least one key, no larger than it takes one. Anything else comes back as the gate answered.
func (s *keyShare) fetch(r *http.Request) (*http.Response, []byte, error) {
	resp, err := s.base.RoundTrip(r)
	if err != nil || resp.StatusCode != http.StatusOK {
		return resp, nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, tinysesam.MaxJWKSBytes+1))
	_ = resp.Body.Close()
	if err != nil {
		return nil, nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if len(body) > tinysesam.MaxJWKSBytes {
		return resp, nil, nil
	}
	if keys, err := tinysesam.ParseJWKS(body); err != nil || len(keys.Kids()) == 0 {
		return resp, nil, nil
	}
	return resp, body, nil
}

// answer is the cached set with what is left of its freshness as max-age (held under s.mu), so a host's freshness ends
// with the cache's. The client raises a max-age below 60 s to 60 s: a host keeps a set at most that much past the cache.
func (s *keyShare) answer(r *http.Request, now time.Time) *http.Response {
	left := int64(s.until.Sub(now) / time.Second)
	header := http.Header{}
	header.Set("Content-Type", "application/json")
	header.Set("Cache-Control", "max-age="+strconv.FormatInt(max(left, 0), 10))
	return &http.Response{Status: "200 OK", StatusCode: http.StatusOK, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: header, Body: io.NopCloser(bytes.NewReader(s.body)), ContentLength: int64(len(s.body)), Request: r}
}

// keysFreshness reads the freshness of a key set from its Cache-Control as the gate's client does.
func keysFreshness(cacheControl []string) time.Duration {
	fresh := keysDefaultFresh
	if m := keysMaxAge.FindStringSubmatch(strings.Join(cacheControl, ", ")); m != nil {
		if v, err := strconv.ParseInt(m[1], 10, 64); err != nil || v > int64(keysMaxFresh/time.Second) {
			fresh = keysMaxFresh
		} else {
			fresh = time.Duration(v) * time.Second
		}
	}
	return min(max(fresh, keysMinFresh), keysMaxFresh)
}
