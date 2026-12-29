// SPDX-License-Identifier: MIT

package connector

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// TargetsEnv names the variable in which whoever runs the instance lists what sources may reach.
const TargetsEnv = "UNDERDOC_SOURCE_TARGETS"

// ErrTarget is a host or an address the operator does not let sources reach.
var ErrTarget = errors.New("the operator does not let sources reach this target (" + TargetsEnv + ")")

// Targets are the hosts and networks the operator lets sources reach (T-99, docs/connectors.md#allowed-targets).
// The zero value lets them reach nothing. A network lets any host reach its addresses; a host name named lets that name
// reach the public addresses it resolves to, and no other: a private or loopback address needs its network.
type Targets struct {
	names map[string]bool
	nets  []netip.Prefix
}

var hostName = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)*$`)

// ParseTargets reads a list of host names, addresses and networks, apart by commas or spaces.
func ParseTargets(list string) (Targets, error) {
	t := Targets{names: map[string]bool{}}
	for _, entry := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		if strings.Contains(entry, "/") {
			p, err := netip.ParsePrefix(entry)
			if err != nil || p.Addr().Is4In6() {
				return Targets{}, fmt.Errorf("%s: %q is not a network", TargetsEnv, entry)
			}
			t.nets = append(t.nets, p.Masked())
			continue
		}
		if a, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(entry, "["), "]")); err == nil {
			if a.Zone() != "" {
				return Targets{}, fmt.Errorf("%s: %q: an address without a zone", TargetsEnv, entry)
			}
			a = a.Unmap()
			t.nets = append(t.nets, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		name := normalHost(entry)
		if !hostName.MatchString(name) {
			return Targets{}, fmt.Errorf("%s: %q is not a host name, address or network (a name without scheme, port or *, an international one in its xn-- form)", TargetsEnv, entry)
		}
		t.names[name] = true
	}
	return t, nil
}

// normalHost is a host name as it is compared: lower case, without the dot of the root.
func normalHost(h string) string { return strings.TrimSuffix(strings.ToLower(h), ".") }

// CheckHost refuses a host no address of which could be reached, without asking the name service: an address outside the
// networks, or a name that is not named where no network is. What a name resolves to is checked at each connection.
func (t Targets) CheckHost(host string) error {
	if a, err := netip.ParseAddr(host); err == nil {
		if t.inNets(a) {
			return nil
		}
		return ErrTarget
	}
	if t.names[normalHost(host)] || len(t.nets) > 0 {
		return nil
	}
	return ErrTarget
}

func (t Targets) inNets(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range t.nets {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// allows tells whether a connection asked for host may go to the address it resolved to.
func (t Targets) allows(host string, a netip.Addr) bool {
	return t.inNets(a) || (t.names[normalHost(host)] && public(a))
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
	d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second,
		ControlContext: func(_ context.Context, _, resolved string, _ syscall.RawConn) error {
			to, err := netip.ParseAddrPort(resolved)
			if err != nil || !t.allows(host, to.Addr()) {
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

// CheckTarget refuses a host sources cannot reach (Targets.CheckHost).
func CheckTarget(host string) error {
	targetsMu.RLock()
	defer targetsMu.RUnlock()
	return targets.CheckHost(host)
}

// HTTPClient is the client every kind reaches its outside system with: it connects only to the targets the operator
// allows, also after a redirect, which each kind may refuse altogether.
func HTTPClient() *http.Client {
	targetsMu.RLock()
	defer targetsMu.RUnlock()
	return &http.Client{Transport: transport}
}
