// SPDX-License-Identifier: MIT

package netplan

// Merge lays a target plan that holds only changes over its base, the actual plan (`basis`). Sites match by their id,
// WANs and networks by their name within a site, the devices of a network by their name, tunnels by their name; what
// the target names with `entfaellt: true` goes, what it names anew comes in after the rest. A value the change sets
// replaces the one of the base; a value it leaves empty keeps it. Lists without a key (forwardings, accesses, the boxes
// and cables of a site, DNS servers, the nets of a tunnel) are replaced as a whole where the change has them.
func Merge(base, change *Plan) *Plan {
	out := &Plan{Title: or(change.Title, base.Title), FMG: orList(change.FMG, base.FMG)}
	out.Sites = mergeKeyed(base.Sites, change.Sites, func(s Site) string { return s.ID }, func(s Site) bool { return s.Gone }, mergeSite)
	switch {
	case change.VPN == nil:
		out.VPN = base.VPN
	case base.VPN == nil:
		out.VPN = &VPN{Type: change.VPN.Type, Tunnels: dropGone(change.VPN.Tunnels, func(t Tunnel) bool { return t.Gone })}
	default:
		out.VPN = &VPN{Type: or(change.VPN.Type, base.VPN.Type)}
		out.VPN.Tunnels = mergeKeyed(base.VPN.Tunnels, change.VPN.Tunnels, func(t Tunnel) string { return t.Name },
			func(t Tunnel) bool { return t.Gone }, func(b, c Tunnel) Tunnel {
				return Tunnel{Name: b.Name, A: or(c.A, b.A), B: or(c.B, b.B), Nets: orList(c.Nets, b.Nets)}
			})
	}
	return out
}

func mergeSite(b, c Site) Site {
	s := Site{ID: b.ID, Name: or(c.Name, b.Name), Role: or(c.Role, b.Role), Note: or(c.Note, b.Note),
		External: b.External || c.External, VPNDNS: or(c.VPNDNS, b.VPNDNS),
		Internet: orPtr(c.Internet, b.Internet), Router: orPtr(c.Router, b.Router), Firewall: orPtr(c.Firewall, b.Firewall),
		Forwards: orList(c.Forwards, b.Forwards), Accesses: orList(c.Accesses, b.Accesses), Physical: orPtr(c.Physical, b.Physical)}
	s.WANs = mergeKeyed(b.WANs, c.WANs, func(w WAN) string { return w.Name }, func(w WAN) bool { return w.Gone }, func(b, c WAN) WAN {
		return WAN{Name: b.Name, Line: or(c.Line, b.Line), IP: or(c.IP, b.IP), GW: or(c.GW, b.GW), DynDNS: or(c.DynDNS, b.DynDNS),
			Role: or(c.Role, b.Role), Net: or(c.Net, b.Net), Bridge: b.Bridge || c.Bridge, Note: or(c.Note, b.Note),
			Router: orPtr(c.Router, b.Router), Via: orList(c.Via, b.Via)}
	})
	s.Nets = mergeKeyed(b.Nets, c.Nets, func(n Net) string { return n.Name }, func(n Net) bool { return n.Gone }, func(b, c Net) Net {
		n := Net{Name: b.Name, On: or(c.On, b.On), VLAN: orPtr(c.VLAN, b.VLAN), IP: or(c.IP, b.IP), GW: or(c.GW, b.GW),
			DNS: orList(c.DNS, b.DNS), Customer: b.Customer || c.Customer, SecondIPOn: or(c.SecondIPOn, b.SecondIPOn), Note: or(c.Note, b.Note)}
		n.Devices = mergeKeyed(b.Devices, c.Devices, func(d Device) string { return d.Name }, func(d Device) bool { return d.Gone },
			func(b, c Device) Device { return Device{Name: b.Name, IP: or(c.IP, b.IP)} })
		return n
	})
	return s
}

// mergeKeyed merges two lists by a key: the base in its order with the changes on its entries, those the change takes
// out left out, then what the change adds in its order. Entries marked gone never stay.
func mergeKeyed[T any](base, change []T, key func(T) string, gone func(T) bool, merge func(b, c T) T) []T {
	changes := map[string]T{}
	for _, c := range change {
		changes[key(c)] = c
	}
	var out []T
	seen := map[string]bool{}
	for _, b := range base {
		k := key(b)
		seen[k] = true
		c, ok := changes[k]
		switch {
		case !ok:
			if !gone(b) {
				out = append(out, b)
			}
		case !gone(c):
			out = append(out, merge(b, c))
		}
	}
	for _, c := range change {
		if !seen[key(c)] && !gone(c) {
			out = append(out, c)
		}
	}
	return out
}

func dropGone[T any](list []T, gone func(T) bool) []T {
	var out []T
	for _, x := range list {
		if !gone(x) {
			out = append(out, x)
		}
	}
	return out
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func orList[T any](a, b []T) []T {
	if a != nil {
		return a
	}
	return b
}

func orPtr[T any](a, b *T) *T {
	if a != nil {
		return a
	}
	return b
}
