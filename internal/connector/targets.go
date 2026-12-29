// SPDX-License-Identifier: MIT

package connector

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// TargetsEnv names the variable in which whoever runs the instance lists what sources may reach.
const TargetsEnv = "UNDERDOC_SOURCE_TARGETS"

// ErrTarget is a host or an address the operator does not let sources reach.
var ErrTarget = errors.New("the operator does not let sources reach this target (" + TargetsEnv + ")")

// FeedTargetsEnv names the variable in which whoever runs the instance lists what the server may fetch feeds from
// (ADR-40). It is read like TargetsEnv and may also say `public`.
const FeedTargetsEnv = "UNDERDOC_FEED_TARGETS"

// Public is the entry of a list of feed targets that lets any host name reach the public addresses it resolves to, on
// the ports of the web.
const Public = "public"

// Targets are the hosts and networks the operator lets sources reach (T-99, docs/connectors.md#allowed-targets), or
// feeds (ADR-40), each on the ports of the web, 443 and 80, or on the one port its entry names. The zero value lets
// them reach nothing. A network lets any host reach its addresses; a host name named lets that name reach the public
// addresses it resolves to, and no other: a private or loopback address needs its network. `public`, only in a list of
// feed targets, lets every host name reach the public addresses it resolves to, as if it were named.
type Targets struct {
	names  map[string][]uint16
	nets   []network
	public bool
	// resolver resolves names at each connection; nil is the resolver of the system. Tests set one of their own.
	resolver *net.Resolver
}

type network struct {
	prefix netip.Prefix
	port   uint16
}

// webPorts stands for the ports of an entry that names none.
const webPorts uint16 = 0

func reaches(entry, port uint16) bool {
	return port != 0 && (entry == port || entry == webPorts && (port == 443 || port == 80))
}

var hostName = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)*$`)

// ParseTargets reads a list of host names, addresses and networks, apart by commas or spaces, each with :port behind it
// where it is not on the ports of the web; an IPv6 address with a port stands in brackets. `public` is refused there:
// a source carries credentials, and none may go to any host of the Internet.
func ParseTargets(list string) (Targets, error) { return parseTargets(TargetsEnv, list, false) }

// ParseFeedTargets reads the list of what feeds may be fetched from (FeedTargetsEnv): as ParseTargets, and `public`.
func ParseFeedTargets(list string) (Targets, error) { return parseTargets(FeedTargetsEnv, list, true) }

func parseTargets(env, list string, publicAllowed bool) (Targets, error) {
	t := Targets{names: map[string][]uint16{}}
	for _, entry := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		if strings.EqualFold(entry, Public) {
			if !publicAllowed {
				return Targets{}, fmt.Errorf("%s: %q is only for %s: a source never reaches every host", env, entry, FeedTargetsEnv)
			}
			t.public = true
			continue
		}
		if address, rest, ok := strings.Cut(entry, "/"); ok {
			bits, port, err := cutPort(rest)
			p, perr := netip.ParsePrefix(unbracket(address) + "/" + bits)
			if err != nil || perr != nil || p.Addr().Is4In6() {
				return Targets{}, fmt.Errorf("%s: %q is not a network or network:port", env, entry)
			}
			t.nets = append(t.nets, network{p.Masked(), port})
			continue
		}
		a, err := netip.ParseAddr(unbracket(entry))
		port := webPorts
		if err != nil {
			var both netip.AddrPort
			if both, err = netip.ParseAddrPort(entry); err == nil {
				a, port = both.Addr(), both.Port()
				if port == 0 {
					return Targets{}, fmt.Errorf("%s: %q: no port 0", env, entry)
				}
			}
		}
		if err == nil {
			if a.Zone() != "" {
				return Targets{}, fmt.Errorf("%s: %q: an address without a zone", env, entry)
			}
			a = a.Unmap()
			t.nets = append(t.nets, network{netip.PrefixFrom(a, a.BitLen()), port})
			continue
		}
		name, port, err := cutPort(entry)
		name = normalHost(name)
		if err != nil || !hostName.MatchString(name) {
			return Targets{}, fmt.Errorf("%s: %q is not a host name, address or network (without scheme or *, a port as :port, an international name in its xn-- form)", env, entry)
		}
		t.names[name] = append(t.names[name], port)
	}
	return t, nil
}

func unbracket(s string) string { return strings.TrimSuffix(strings.TrimPrefix(s, "["), "]") }

// cutPort splits a port off the end of an entry; without one the entry is for the ports of the web.
func cutPort(s string) (string, uint16, error) {
	rest, port, ok := strings.Cut(s, ":")
	if !ok {
		return s, webPorts, nil
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return "", 0, errors.New("not a port")
	}
	return rest, uint16(n), nil
}

// normalHost is a host name as it is compared: lower case, without the dot of the root.
func normalHost(h string) string { return strings.TrimSuffix(strings.ToLower(h), ".") }

// CheckHost refuses a host and port no address of which could be reached, without asking the name service: an address
// outside the networks, or a name that is not named where no network is. What a name resolves to is checked at each
// connection.
func (t Targets) CheckHost(host string, port uint16) error {
	if a, err := netip.ParseAddr(host); err == nil {
		if t.inNets(a, port) || (t.public && reaches(webPorts, port) && public(a)) {
			return nil
		}
		return ErrTarget
	}
	if t.named(host, port) || slices.ContainsFunc(t.nets, func(n network) bool { return reaches(n.port, port) }) {
		return nil
	}
	return ErrTarget
}

// named tells whether a host name is named for the port, or `public` stands for every name on the ports of the web.
func (t Targets) named(host string, port uint16) bool {
	return (t.public && reaches(webPorts, port)) || slices.ContainsFunc(t.names[normalHost(host)], func(entry uint16) bool { return reaches(entry, port) })
}

func (t Targets) inNets(a netip.Addr, port uint16) bool {
	a = a.Unmap()
	return slices.ContainsFunc(t.nets, func(n network) bool { return reaches(n.port, port) && n.prefix.Contains(a) })
}

// allows tells whether a connection asked for host may go to the address and port it resolved to.
func (t Targets) allows(host string, a netip.Addr, port uint16) bool {
	return t.inNets(a, port) || (t.named(host, port) && public(a))
}

// The IPv6 addresses given out for the public Internet, and the ranges within them and within IPv4 that are not of it.
var (
	globalV6  = netip.MustParsePrefix("2000::/3")
	notPublic = prefixes(
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "224.0.0.0/3",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	)
)

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, p := range list {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

// public tells whether an address is one of the public Internet. Of IPv6 only what is given out for it counts, so
// loopback, link-local, private and translated IPv4 addresses are not.
func public(a netip.Addr) bool {
	if a.Zone() != "" {
		return false
	}
	a = a.Unmap()
	if !a.IsValid() || (a.Is6() && !globalV6.Contains(a)) {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// dial connects to the address of a request only where the targets allow it. The check runs on the address the socket
// connects to, after the name was resolved, so a name that resolves elsewhere the next time does not get around it.
func (t Targets) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Resolver: t.resolver,
		ControlContext: func(_ context.Context, _, resolved string, _ syscall.RawConn) error {
			to, err := netip.ParseAddrPort(resolved)
			if err != nil || !t.allows(host, to.Addr(), to.Port()) {
				return ErrTarget
			}
			return nil
		}}
	return d.DialContext(ctx, network, address)
}

// transport is a transport of its own that connects directly, never through a proxy of the environment, which would
// resolve the name itself.
func (t Targets) transport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.DialContext = t.dial
	return tr
}

var (
	targetsMu sync.RWMutex
	targets   Targets
	transport = Targets{}.transport()
)

// SetTargets sets what sources may reach, for the whole program; until then they reach nothing.
func SetTargets(t Targets) {
	targetsMu.Lock()
	defer targetsMu.Unlock()
	targets, transport = t, t.transport()
}

// CheckTarget refuses an address sources cannot reach (Targets.CheckHost): its host, and the port it names or that of
// its scheme.
func CheckTarget(u *url.URL) error {
	var port uint64
	switch p := u.Port(); {
	case p != "":
		port, _ = strconv.ParseUint(p, 10, 16) // one that does not read stays 0, which nothing reaches
	case u.Scheme == "https":
		port = 443
	case u.Scheme == "http":
		port = 80
	}
	targetsMu.RLock()
	defer targetsMu.RUnlock()
	return targets.CheckHost(u.Hostname(), uint16(port))
}

// Client is a client that connects only to these targets, also after a redirect, never through a proxy: the one way
// the feeds of the server go out (ADR-40), as HTTPClient is for sources.
func (t Targets) Client() *http.Client { return &http.Client{Transport: t.transport()} }

// Empty tells whether the targets let nothing be reached.
func (t Targets) Empty() bool { return !t.public && len(t.names) == 0 && len(t.nets) == 0 }

// HTTPClient is the client every kind reaches its outside system with: it connects only to the targets the operator
// allows, also after a redirect, which each kind may refuse altogether.
func HTTPClient() *http.Client {
	targetsMu.RLock()
	defer targetsMu.RUnlock()
	return &http.Client{Transport: transport}
}
