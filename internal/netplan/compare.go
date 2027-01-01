// SPDX-License-Identifier: MIT

package netplan

import (
	"slices"
	"strconv"
	"strings"
)

// The tables a plan shows, in their order: the core (sites, networks, devices, cables, tunnels) and the rest as it is
// read (WANs, forwardings, accesses).
const (
	TableSites    = "sites"
	TableNets     = "nets"
	TableDevices  = "devices"
	TableBoxes    = "boxes"
	TableCables   = "cables"
	TableTunnels  = "tunnels"
	TableWANs     = "wans"
	TableForwards = "forwards"
	TableAccesses = "accesses"
)

// Table is one table of a plan: its columns and rows.
type Table struct {
	Key  string
	Head []string
	Rows []Row
}

// Row is a row of a table: what matches it between actual and target, its cells, and how it compares. Old holds, for a
// changed row, the cells of the actual plan.
type Row struct {
	Key    string
	Cells  []string
	Old    []string
	Change string
}

// How a row compares between the actual and the target plan.
const (
	Same    = ""
	Added   = "added"
	Removed = "removed"
	Changed = "changed"
)

// Tables lays a plan out as tables, without a comparison.
func Tables(p *Plan) []Table {
	var out []Table
	add := func(key string, head []string, rows []Row) {
		if len(rows) > 0 {
			out = append(out, Table{Key: key, Head: head, Rows: rows})
		}
	}
	var sites, nets, devices, boxes, cables, wans, forwards, accesses, tunnels []Row
	row := func(key string, cells ...string) Row { return Row{Key: key, Cells: cells} }
	box := func(site string, b *Box, place string) {
		if b == nil {
			return
		}
		boxes = append(boxes, row(site+"\x00"+place+"\x00"+b.Name, site, b.Name, place, b.Role, b.Model, b.Ports.String(),
			b.PortForwarding.String(), strings.Join(b.DNS, ", "), yes(b.Customer), b.Note))
	}
	for _, s := range p.Sites {
		if s.Gone {
			continue
		}
		internet := ""
		if s.Internet != nil {
			internet = strings.Trim(s.Internet.Line+" "+s.Internet.WAN, " ")
		}
		sites = append(sites, row(s.ID, s.ID, s.Name, s.Role, yes(s.External), internet, s.VPNDNS, s.Note))
		box(s.ID, s.Router, "router")
		box(s.ID, s.Firewall, "firewall")
		for _, n := range s.Nets {
			if n.Gone {
				continue
			}
			vlan := ""
			if n.VLAN != nil {
				vlan = strconv.Itoa(*n.VLAN)
			}
			on := n.On
			if on == "" {
				on = "firewall"
			}
			nets = append(nets, row(s.ID+"\x00"+n.Name, s.ID, n.Name, vlan, n.IP, n.GW, strings.Join(n.DNS, ", "), on, yes(n.Customer), n.SecondIPOn, n.Note))
			for _, d := range n.Devices {
				if !d.Gone {
					devices = append(devices, row(s.ID+"\x00"+n.Name+"\x00"+d.Name, s.ID, n.Name, d.Name, d.IP, d.Note))
				}
			}
		}
		for _, w := range s.WANs {
			if w.Gone {
				continue
			}
			router := ""
			if w.Router != nil {
				router = w.Router.Name
			}
			var via []string
			for _, v := range w.Via {
				via = append(via, v.Name)
			}
			wans = append(wans, row(s.ID+"\x00"+w.Name, s.ID, w.Name, w.Line, w.IP, w.GW, w.DynDNS, w.Role, w.Net, yes(w.Bridge), router, strings.Join(via, ", "), w.Note))
			box(s.ID, w.Router, "WAN "+w.Name)
			for i := range w.Via {
				box(s.ID, &w.Via[i], "WAN "+w.Name)
			}
		}
		if s.Physical != nil {
			for i := range s.Physical.Boxes {
				box(s.ID, &s.Physical.Boxes[i], "")
			}
			for _, c := range s.Physical.Cables {
				cables = append(cables, row(s.ID+"\x00"+c.A+"\x00"+c.B+"\x00"+c.Ports.String(), s.ID, c.A, c.B, c.Ports.String(),
					strings.Join(c.Nets, ", "), c.Untagged, strings.Join(c.Devices, ", "), c.Note))
			}
		}
		for _, f := range s.Forwards {
			forwards = append(forwards, row(s.ID+"\x00"+f.Name+"\x00"+f.WAN+"\x00"+string(f.Port), s.ID, f.Name, f.WAN, f.Router, f.Target, string(f.Port)))
		}
		for _, a := range s.Accesses {
			accesses = append(accesses, row(s.ID+"\x00"+a.Name+"\x00"+a.From+"\x00"+a.Target, s.ID, a.Name, a.From, a.Target, string(a.Port), a.Way, string(a.Outside)))
		}
	}
	if p.VPN != nil {
		for _, t := range p.VPN.Tunnels {
			if !t.Gone {
				tunnels = append(tunnels, row(t.Name, t.Name, t.A, t.B, strings.Join(t.Nets, ", ")))
			}
		}
	}
	add(TableSites, []string{"Site", "Name", "Role", "External", "Internet", "VPN DNS", "Note"}, sites)
	add(TableNets, []string{"Site", "Network", "VLAN", "Address", "Gateway", "DNS", "On", "Customer", "Second address on", "Note"}, nets)
	add(TableDevices, []string{"Site", "Network", "Device", "Address", "Note"}, devices)
	add(TableBoxes, []string{"Site", "Box", "Place", "Role", "Model", "Ports", "Port forwarding", "DNS", "Customer", "Note"}, boxes)
	add(TableCables, []string{"Site", "A", "B", "Ports", "Networks", "Untagged", "Devices", "Note"}, cables)
	add(TableTunnels, []string{"Tunnel", "A", "B", "Networks"}, tunnels)
	add(TableWANs, []string{"Site", "WAN", "Line", "Address", "Gateway", "DynDNS", "Role", "Network", "Bridge", "Router", "Via", "Note"}, wans)
	add(TableForwards, []string{"Site", "Forwarding", "WAN", "Router", "Target", "Port"}, forwards)
	add(TableAccesses, []string{"Site", "Access", "From", "Target", "Port", "Way", "Outside"}, accesses)
	return out
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return ""
}

// Compare lays out the target plan with each row marked against the actual one: added, removed, changed (with the
// actual cells beside) or the same. Removed rows stay in the table where they stood.
func Compare(actual, target *Plan) []Table {
	was := map[string]Table{}
	for _, t := range Tables(actual) {
		was[t.Key] = t
	}
	var out []Table
	done := map[string]bool{}
	for _, t := range Tables(target) {
		done[t.Key] = true
		out = append(out, compareTable(was[t.Key], t))
	}
	for _, t := range Tables(actual) {
		if !done[t.Key] {
			out = append(out, compareTable(t, Table{Key: t.Key, Head: t.Head}))
		}
	}
	order := []string{TableSites, TableNets, TableDevices, TableBoxes, TableCables, TableTunnels, TableWANs, TableForwards, TableAccesses}
	slices.SortStableFunc(out, func(a, b Table) int { return slices.Index(order, a.Key) - slices.Index(order, b.Key) })
	return out
}

func compareTable(actual, target Table) Table {
	old := map[string]Row{}
	for _, r := range actual.Rows {
		old[r.Key] = r
	}
	out := Table{Key: target.Key, Head: target.Head}
	seen := map[string]bool{}
	for _, r := range target.Rows {
		seen[r.Key] = true
		o, ok := old[r.Key]
		switch {
		case !ok:
			r.Change = Added
		case !slices.Equal(o.Cells, r.Cells):
			r.Change, r.Old = Changed, o.Cells
		}
		out.Rows = append(out.Rows, r)
	}
	// What the target leaves out goes in where it stood in the actual plan: after the row before it that is still there.
	for i, r := range actual.Rows {
		if seen[r.Key] {
			continue
		}
		r.Change = Removed
		at := 0
		for j := i - 1; j >= 0; j-- {
			if k := slices.IndexFunc(out.Rows, func(x Row) bool { return x.Key == actual.Rows[j].Key }); k >= 0 {
				at = k + 1
				break
			}
		}
		out.Rows = slices.Insert(out.Rows, at, r)
	}
	return out
}

// Counts says how many rows of the tables were added, removed and changed.
func Counts(tables []Table) (added, removed, changed int) {
	for _, t := range tables {
		for _, r := range t.Rows {
			switch r.Change {
			case Added:
				added++
			case Removed:
				removed++
			case Changed:
				changed++
			}
		}
	}
	return
}
