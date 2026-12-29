// SPDX-License-Identifier: MIT

package connector

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"sync/atomic"
	"testing"
)

func targetsOf(t *testing.T, list string) Targets {
	t.Helper()
	parsed, err := ParseTargets(list)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// The list takes host names, addresses and networks, and refuses what it would not compare as meant.
func TestTheTargetsAreRead(t *testing.T) {
	list := targetsOf(t, "CRM.Example.com. , 127.0.0.1\n[::1] 198.51.100.0/24,2001:db8::/32")
	if !slices.Equal(list.names["crm.example.com"], []uint16{webPorts}) || len(list.names) != 1 || len(list.nets) != 4 {
		t.Errorf("read: %v %v", list.names, list.nets)
	}
	with := targetsOf(t, "crm.example.com:8443, CRM.example.com 192.0.2.7:5432 [fd00::1]:8080 10.0.0.0/8:3000 [fd00::]/8:3001")
	ports := []uint16{}
	for _, n := range with.nets {
		ports = append(ports, n.port)
	}
	if !slices.Equal(with.names["crm.example.com"], []uint16{8443, webPorts}) || !slices.Equal(ports, []uint16{5432, 8080, 3000, 3001}) {
		t.Errorf("read with ports: %v %v", with.names, with.nets)
	}
	for _, bad := range []string{"https://example.com", "example.com:0", "example.com:65536", "example.com:", "example.com:https",
		"127.0.0.1:0", "10.0.0.0/8:0", "10.0.0.0/8:", "10.0.0.0/8:x", "[fe80::1%eth0]:80", "*.example.com", "example.com/underdoc",
		"127.0.0.0/33", "::ffff:127.0.0.0/104", "fe80::1%eth0", "bücher.example"} {
		if _, err := ParseTargets(bad); err == nil {
			t.Errorf("%q is taken", bad)
		}
	}
	if empty := targetsOf(t, " , "); len(empty.names)+len(empty.nets) != 0 {
		t.Errorf("an empty list names something: %v %v", empty.names, empty.nets)
	}
}

// A name that is named reaches the public addresses it resolves to and no other; a network reaches its addresses under
// any name; nothing is reached without either.
func TestWhereAConnectionMayGo(t *testing.T) {
	named := targetsOf(t, "crm.example.com")
	notOfTheInternet := []string{
		"0.0.0.0", "0.1.2.3", "127.0.0.1", "127.9.9.9", "169.254.169.254", "224.0.0.1", "255.255.255.255",
		"::", "::1", "::ffff:127.0.0.1", "::ffff:169.254.169.254", "fe80::1", "fc00::1", "fd12::1", "fec0::1", "ff02::1",
		"64:ff9b::7f00:1", "64:ff9b:1::1", "2002:7f00:1::1", "2001::1", "2001:db8::1", "3fff::1", "100::1", "::7f00:1",
	}
	// Private and shared ranges, written as the first address of a network of one.
	for _, p := range []string{"10.0.0.1/32", "172.16.0.1/32", "172.31.255.1/32", "192.168.1.1/32", "100.64.0.1/32",
		"192.0.0.1/32", "192.0.2.1/32", "192.88.99.1/32", "198.18.0.1/32", "198.51.100.1/32", "203.0.113.1/32"} {
		notOfTheInternet = append(notOfTheInternet, netip.MustParsePrefix(p).Addr().String())
	}
	for _, a := range notOfTheInternet {
		if named.allows("crm.example.com", netip.MustParseAddr(a), 443) {
			t.Errorf("a named host reaches %s", a)
		}
	}
	for _, a := range []string{"93.184.216.34", "::ffff:93.184.216.34", "2606:4700::1111"} {
		to := netip.MustParseAddr(a)
		if !named.allows("crm.example.com", to, 443) || !named.allows("CRM.example.com.", to, 80) {
			t.Errorf("the named host does not reach %s", a)
		}
		for _, other := range []string{"other.example.com", "crm.example.com.example.net", "sub.crm.example.com", a} {
			if named.allows(other, to, 443) {
				t.Errorf("%s reaches %s without being named", other, a)
			}
		}
		if (Targets{}).allows("crm.example.com", to, 443) {
			t.Errorf("an empty list lets %s be reached", a)
		}
	}
	net := targetsOf(t, "127.0.0.0/8, fd00::/8")
	for _, a := range []string{"127.0.0.1", "::ffff:127.0.0.1", "fd12::1"} {
		if !net.allows("anything.example.com", netip.MustParseAddr(a), 443) {
			t.Errorf("the network does not reach %s", a)
		}
	}
	if net.allows("anything.example.com", netip.MustParseAddr("::1"), 443) {
		t.Error("a network of one family opens the other")
	}
}

// An entry without a port is for 443 and 80 only, one with a port for that port only, for a name and for a network.
func TestAnEntryIsForItsPorts(t *testing.T) {
	public, private := netip.MustParseAddr("93.184.216.34"), netip.MustParsePrefix("10.0.0.5/32").Addr()
	list := targetsOf(t, "web.example.com, db.example.com:5432, 10.0.0.0/8, 192.168.0.0/16:8443")
	for _, c := range []struct {
		host    string
		to      netip.Addr
		allowed []uint16
	}{
		{"web.example.com", public, []uint16{80, 443}},
		{"db.example.com", public, []uint16{5432}},
		{"any.example.com", private, []uint16{80, 443}},
		{"any.example.com", netip.MustParsePrefix("192.168.1.9/32").Addr(), []uint16{8443}},
	} {
		for _, port := range []uint16{0, 22, 80, 443, 5432, 6379, 8080, 8443} {
			if want := slices.Contains(c.allowed, port); list.allows(c.host, c.to, port) != want {
				t.Errorf("%s at %s port %d: %v", c.host, c.to, port, !want)
			}
		}
	}
	// A name not listed is refused at setup on a port no network is for.
	for port, ok := range map[uint16]bool{22: false, 443: true, 5432: false, 8443: true} {
		if err := list.CheckHost("other.example.com", port); ok != (err == nil) {
			t.Errorf("other.example.com:%d: %v", port, err)
		}
	}
	// A network with a port opens it to a name it holds, whatever ports the name itself is listed for.
	both := targetsOf(t, "crm.example.com, 93.184.216.0/24:5432")
	if !both.allows("crm.example.com", public, 5432) || !both.allows("crm.example.com", public, 443) {
		t.Error("the name and its network do not add up")
	}
}

// An address of a source is checked with its port, or that of its scheme.
func TestTheAddressOfASourceIsCheckedWithItsPort(t *testing.T) {
	use(t, "web.example.com, db.example.com:5432")
	for address, ok := range map[string]bool{
		"https://web.example.com": true, "http://web.example.com/x": true, "https://web.example.com:443": true,
		"https://web.example.com:5432": false, "https://web.example.com:8443": false, "https://web.example.com:99999": false,
		"https://db.example.com:5432": true, "https://db.example.com": false, "ftp://web.example.com": false,
	} {
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckTarget(u); ok != (err == nil) {
			t.Errorf("%s: %v", address, err)
		}
	}
	// The port of an address that names none is that of its scheme.
	for list, scheme := range map[string]string{"web.example.com:443": "https", "web.example.com:80": "http"} {
		use(t, list)
		for _, s := range []string{"https", "http"} {
			if err := CheckTarget(&url.URL{Scheme: s, Host: "web.example.com"}); (s == scheme) != (err == nil) {
				t.Errorf("%s, %s: %v", list, s, err)
			}
		}
	}
}

// A host that could never be reached is refused when a source is set up, without asking the name service.
func TestAHostIsCheckedWithoutResolving(t *testing.T) {
	cases := []struct {
		list, host string
		ok         bool
	}{
		{"", "crm.example.com", false},
		{"", "127.0.0.1", false},
		{"crm.example.com", "crm.example.com", true},
		{"crm.example.com", "other.example.com", false},
		{"crm.example.com", "127.0.0.1", false},
		{"127.0.0.0/8", "127.0.0.1", true},
		{"127.0.0.0/8", "::1", false},
		// A name may resolve into the network; the connection tells.
		{"127.0.0.0/8", "other.example.com", true},
	}
	for _, c := range cases {
		err := targetsOf(t, c.list).CheckHost(c.host, 443)
		if c.ok != (err == nil) || (err != nil && !errors.Is(err, ErrTarget)) {
			t.Errorf("%q, %s: %v", c.list, c.host, err)
		}
	}
}

// hits serves on a loopback address and counts what reaches it.
func hits(t *testing.T, address string, handle http.HandlerFunc) (string, *atomic.Int32) {
	t.Helper()
	l, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	var n atomic.Int32
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		if handle != nil {
			handle(w, r)
		}
	}))
	_ = s.Listener.Close()
	s.Listener = l
	s.Start()
	t.Cleanup(s.Close)
	return l.Addr().String(), &n
}

func get(url string) error {
	r, err := HTTPClient().Get(url)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, r.Body)
	return r.Body.Close()
}

func use(t *testing.T, list string) {
	t.Helper()
	SetTargets(targetsOf(t, list))
	t.Cleanup(func() { SetTargets(Targets{}) })
}

// The client connects only where the list allows: by address, after a name is resolved, after a redirect, and on both
// families. Nothing reaches a server that is refused.
func TestTheClientConnectsOnlyToTargets(t *testing.T) {
	address, n := hits(t, "127.0.0.1:0", nil)
	_, port, _ := net.SplitHostPort(address)
	six, n6 := hits(t, "[::1]:0", nil)
	refused := func(why, url string, count *atomic.Int32) {
		t.Helper()
		before := count.Load()
		if err := get(url); !errors.Is(err, ErrTarget) || count.Load() != before {
			t.Errorf("%s: %s: %v, %d requests arrived", why, url, err, count.Load()-before)
		}
	}
	refused("nothing named", "http://"+address, n)
	refused("nothing named", "http://"+six, n6)

	_, port6, _ := net.SplitHostPort(six)
	use(t, "localhost:"+port)
	refused("a name that resolves to loopback", "http://localhost:"+port, n)

	// The address without the port of its service: only 443 and 80.
	use(t, "127.0.0.1, ::1")
	refused("a port not named", "http://"+address, n)
	refused("a port not named, IPv6", "http://"+six, n6)
	refused("the port of a database", "http://127.0.0.1:5432", n)

	use(t, "127.0.0.1:"+port+", 127.0.0.1:"+port6)
	if err := get("http://" + address); err != nil {
		t.Errorf("the address named: %v", err)
	}
	if err := get("http://[::ffff:127.0.0.1]:" + port); err != nil {
		t.Errorf("the address named, written as IPv6: %v", err)
	}
	refused("another address", "http://"+six, n6)
	refused("the unspecified address, which reaches this machine", "http://0.0.0.0:"+port, n)
	refused("another port of the address", "http://127.0.0.1:5432", n)

	use(t, "[::1]:"+port6+", [::1]:"+port)
	if err := get("http://" + six); err != nil {
		t.Errorf("the IPv6 address named: %v", err)
	}
	refused("the other family", "http://"+address, n)
}

// A redirect of a target leads to targets only: the client of a kind of one's own, which follows redirects, checks every
// connection anew, the port included.
func TestARedirectStaysWithinTheTargets(t *testing.T) {
	elsewhere, reached := hits(t, "127.0.0.2:0", nil)
	other, sidewards := hits(t, "127.0.0.1:0", nil)
	to := "http://" + elsewhere + "/"
	address, _ := hits(t, "127.0.0.1:0", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, to, http.StatusFound)
	})
	_, port, _ := net.SplitHostPort(address)
	_, elsewherePort, _ := net.SplitHostPort(elsewhere)
	use(t, "127.0.0.1:"+port+", 127.0.0.1:"+elsewherePort)
	if err := get("http://" + address); !errors.Is(err, ErrTarget) || reached.Load() != 0 {
		t.Errorf("the redirect: %v, %d requests arrived", err, reached.Load())
	}
	// Another port of the very host that is allowed.
	for _, port5 := range []string{"http://" + other + "/", "http://127.0.0.1:5432/"} {
		to = port5
		if err := get("http://" + address); !errors.Is(err, ErrTarget) || sidewards.Load() != 0 {
			t.Errorf("a redirect to %s: %v, %d requests arrived", to, err, sidewards.Load())
		}
	}
	to = "http://" + elsewhere + "/"
	use(t, "127.0.0.1:"+port+", 127.0.0.2:"+elsewherePort)
	if err := get("http://" + address); err != nil || reached.Load() != 1 {
		t.Errorf("a redirect to a target: %v, %d requests arrived", err, reached.Load())
	}
}

// A proxy of the environment would resolve and connect on its own, past the check.
func TestSourcesUseNoProxy(t *testing.T) {
	if (Targets{}).transport().Proxy != nil {
		t.Error("the transport of sources takes a proxy")
	}
}
