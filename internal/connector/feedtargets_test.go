// SPDX-License-Identifier: MIT

package connector

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// `public` belongs to the list of feed targets only: in the list of sources it would let a source with credentials
// reach every host.
func TestPublicIsOnlyForFeeds(t *testing.T) {
	if _, err := ParseTargets("public"); err == nil || !strings.Contains(err.Error(), FeedTargetsEnv) {
		t.Fatalf("sources: %v", err)
	}
	if _, err := ParseTargets("crm.example.com, PUBLIC"); err == nil {
		t.Fatal("sources take public among other entries")
	}
	f, err := ParseFeedTargets("Public")
	if err != nil || !f.public || f.Empty() {
		t.Fatalf("feeds: %+v, %v", f, err)
	}
	if e, _ := ParseFeedTargets(""); !e.Empty() {
		t.Fatal("an empty list of feeds is not empty")
	}
	if _, err := ParseFeedTargets("public, 10.1.2.0/24, intranet.example.com"); err != nil {
		t.Fatal(err)
	}
}

// `public` reaches every name and every public address, and no address of a private, shared, loopback, link-local or
// translated range: those need their network, as in the list of sources.
func TestPublicReachesThePublicInternetOnly(t *testing.T) {
	f, err := ParseFeedTargets("public")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"93.184.216.34", "::ffff:93.184.216.34", "2606:4700::1111"} {
		if !f.allows("news.example.com", netip.MustParseAddr(a), 443) || f.CheckHost(a, 443) != nil {
			t.Errorf("public does not reach %s", a)
		}
	}
	notPublic := []string{"127.0.0.1", "169.254.169.254", "0.0.0.0", "::1", "::ffff:127.0.0.1",
		"fe80::1", "fd00::1", "64:ff9b::a00:1", "2002:a00:1::1", "198.18.0.1", "224.0.0.1"}
	// Private and shared ranges, written as the first address of a network of one (as in TestWhereAConnectionMayGo).
	for _, p := range []string{"10.0.0.1/32", "172.16.0.1/32", "192.168.0.1/32", "100.64.0.1/32", "100.127.255.9/32"} {
		a := netip.MustParsePrefix(p).Addr()
		notPublic = append(notPublic, a.String(), netip.AddrFrom16(a.As16()).String())
	}
	for _, a := range notPublic {
		to := netip.MustParseAddr(a)
		if f.allows("news.example.com", to, 443) || f.allows(a, to, 443) || f.CheckHost(a, 443) == nil {
			t.Errorf("public reaches %s", a)
		}
	}
	both, _ := ParseFeedTargets("public, 10.1.2.0/24")
	if !both.allows("intranet.example.com", one("10.1.2.3/32"), 443) || both.allows("x.example.com", one("10.1.3.1/32"), 443) {
		t.Error("a network named beside public")
	}
}

// dnsServer answers A queries for any name with the next address of answers, the last one again once they run out, and
// counts the queries.
func dnsServer(t *testing.T, answers ...string) (*net.Resolver, *atomic.Int32) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	var queries atomic.Int32
	go func() {
		buf := make([]byte, 512)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			q := buf[:n]
			if len(q) < 12 {
				continue
			}
			// The question ends after its name, type and class.
			i := 12
			for i < len(q) && q[i] != 0 {
				i += int(q[i]) + 1
			}
			if i+5 > len(q) {
				continue
			}
			qtype := binary.BigEndian.Uint16(q[i+1:])
			question := q[12 : i+5]
			out := append([]byte{}, q[0:2]...)
			out = append(out, 0x81, 0x80, 0, 1) // a response, recursion available, one question
			if qtype == 1 {                     // A
				k := int(queries.Add(1)) - 1
				a := netip.MustParseAddr(answers[min(k, len(answers)-1)]).As4()
				out = append(out, 0, 1, 0, 0, 0, 0)
				out = append(out, question...)
				out = append(out, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 0, 0, 4)
				out = append(out, a[:]...)
			} else { // AAAA and the rest: no answer
				out = append(out, 0, 0, 0, 0, 0, 0)
				out = append(out, question...)
			}
			_, _ = pc.WriteTo(out, from)
		}
	}()
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", pc.LocalAddr().String())
	}}
	return r, &queries
}

// DNS rebinding: a name answers with a public address when someone checks it and with a private one when the server
// connects. The check runs on the address the socket connects to, so the second answer is refused and nothing arrives.
// The name is listed with the port of the test server, so the port lets the connection through and the address alone
// stops it.
func TestRebindingToAPrivateAddressIsRefused(t *testing.T) {
	address, arrived := hits(t, "127.0.0.1:0", nil)
	_, port, _ := net.SplitHostPort(address)
	resolver, queries := dnsServer(t, "93.184.216.34", "127.0.0.1")
	f, err := ParseFeedTargets("public, feed.example.com:" + port)
	if err != nil {
		t.Fatal(err)
	}
	f.resolver = resolver
	first, err := resolver.LookupNetIP(context.Background(), "ip4", "feed.example.com")
	if err != nil || len(first) != 1 || !public(first[0]) || f.CheckHost("feed.example.com", 443) != nil ||
		f.CheckHost("feed.example.com", mustPort(t, port)) != nil {
		t.Fatalf("the first answer: %v, %v", first, err)
	}
	r, err := f.Client().Get("http://feed.example.com:" + port + "/feed.xml")
	if err == nil {
		_ = r.Body.Close()
	}
	if !errors.Is(err, ErrTarget) || arrived.Load() != 0 || queries.Load() < 2 {
		t.Fatalf("the second answer: %v, %d requests arrived, %d queries", err, arrived.Load(), queries.Load())
	}
}

// A feed on a public address that redirects to a private one (here: an address of loopback the list names, leading to
// another it does not) reaches nothing behind the redirect; neither does a name listed with the port behind the
// redirect that resolves to a private address there.
func TestARedirectOfAFeedToAPrivateAddressIsRefused(t *testing.T) {
	inner, reached := hits(t, "127.0.0.2:0", nil)
	_, port, _ := net.SplitHostPort(inner)
	outer, _ := hits(t, "127.0.0.1:0", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+inner+"/secret", http.StatusFound)
	})
	outer2, _ := hits(t, "127.0.0.1:0", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://inner.example.com:"+port+"/secret", http.StatusFound)
	})
	f, err := ParseFeedTargets("public, " + outer + ", " + outer2 + ", inner.example.com:" + port)
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.Client().Get("http://" + outer + "/feed.xml")
	if err == nil {
		_ = r.Body.Close()
	}
	if !errors.Is(err, ErrTarget) || reached.Load() != 0 {
		t.Fatalf("%v, %d requests arrived", err, reached.Load())
	}
	// And a name that resolves to the private address on the redirect.
	resolver, _ := dnsServer(t, "127.0.0.2")
	f.resolver = resolver
	r, err = f.Client().Get("http://" + outer2 + "/feed.xml")
	if err == nil {
		_ = r.Body.Close()
	}
	if !errors.Is(err, ErrTarget) || reached.Load() != 0 {
		t.Fatalf("by name: %v, %d requests arrived", err, reached.Load())
	}
}

// The client of feeds is its own: SetTargets of the sources does not open it, and it does not open the sources.
func TestFeedsAndSourcesKeepTheirLists(t *testing.T) {
	address, arrived := hits(t, "127.0.0.1:0", nil)
	use(t, address)
	f, _ := ParseFeedTargets("public")
	r, err := f.Client().Get("http://" + address)
	if err == nil {
		_ = r.Body.Close()
	}
	if !errors.Is(err, ErrTarget) || arrived.Load() != 0 {
		t.Fatalf("feeds through the list of sources: %v", err)
	}
	g, _ := ParseFeedTargets(address)
	SetTargets(Targets{})
	if r, err := g.Client().Get("http://" + address); err != nil {
		t.Fatalf("feeds of their own list: %v", err)
	} else {
		_ = r.Body.Close()
	}
	if err := get("http://" + address); !errors.Is(err, ErrTarget) {
		t.Fatalf("sources through the list of feeds: %v", err)
	}
}

// `public` reaches the ports of the web only; another port needs an entry that names it, as in the list of sources.
func TestPublicReachesOnlyThePortsOfTheWeb(t *testing.T) {
	f, _ := ParseFeedTargets("public, 10.0.0.0/8:6379")
	web := netip.MustParseAddr("93.184.216.34")
	for port, want := range map[uint16]bool{443: true, 80: true, 8080: false, 22: false, 0: false} {
		if f.allows("news.example.com", web, port) != want || (f.CheckHost("news.example.com", port) == nil) != want ||
			(f.CheckHost("93.184.216.34", port) == nil) != want {
			t.Errorf("port %d: want %v", port, want)
		}
	}
	if !f.allows("redis.example.com", one("10.1.1.1/32"), 6379) || f.allows("x.example.com", one("10.1.1.1/32"), 443) {
		t.Error("the network with its port")
	}
}

func mustPort(t *testing.T, s string) uint16 {
	t.Helper()
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	return uint16(n)
}

// one is the address of a network of one, the way private addresses are written in the tests.
func one(p string) netip.Addr { return netip.MustParsePrefix(p).Addr() }
