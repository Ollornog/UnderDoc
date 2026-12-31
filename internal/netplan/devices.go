// SPDX-License-Identifier: MIT

// A device export (T-78, docs/network-plans.md#device-export) is a JSON file of firewalls with their interfaces, ports,
// tunnels and forwarded ports, written by a tool outside UnderDoc. A plan names the file (device_export) and the devices
// it wants from it (devices); Expand makes a site of each, and what the plan writes itself about a site of the same ID
// goes over it.

package netplan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// ExportFormat is the format a device export names; MaxExportSize the largest file one is read from.
const (
	ExportFormat  = "underdoc-devices/1"
	MaxExportSize = 8 << 20
)

// Export is a device export.
type Export struct {
	Format  string         `json:"format"`
	AsOf    string         `json:"as_of"`
	Devices []ExportDevice `json:"devices"`
}

// ExportDevice is a firewall of an export.
type ExportDevice struct {
	Name       string            `json:"name"`
	Group      string            `json:"group"`
	Model      string            `json:"model"`
	Firmware   string            `json:"firmware"`
	Serial     string            `json:"serial"`
	Source     string            `json:"source"`
	Groups     []string          `json:"groups"`
	Errors     []string          `json:"errors"`
	Interfaces []ExportInterface `json:"interfaces"`
	Ports      []ExportPort      `json:"ports"`
	SDWAN      ExportSDWAN       `json:"sdwan"`
	DDNS       []ExportDDNS      `json:"ddns"`
	VPN        []ExportTunnel    `json:"vpn"`
	Forwards   []ExportForward   `json:"forwards"`
}

// ExportInterface is an interface of a device with the hosts seen in its network.
type ExportInterface struct {
	Name         string       `json:"name"`
	Alias        string       `json:"alias"`
	Parent       string       `json:"parent"`
	IP           string       `json:"ip"`
	Mode         string       `json:"mode"`
	Role         string       `json:"role"`
	Status       string       `json:"status"`
	Type         string       `json:"type"`
	VLAN         int          `json:"vlan"`
	Public       bool         `json:"public"`
	Members      []string     `json:"members"`
	SecondaryIPs []string     `json:"secondary_ips"`
	Hosts        []ExportHost `json:"hosts"`
}

// ExportHost is a device seen in a network.
type ExportHost struct {
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	MAC      string `json:"mac"`
	Source   string `json:"source"`
	Vendor   string `json:"vendor"`
	OS       string `json:"os"`
}

// ExportPort is a physical port and what is heard on it.
type ExportPort struct {
	Name      string           `json:"name"`
	Alias     string           `json:"alias"`
	Interface string           `json:"interface"`
	Switch    string           `json:"switch"`
	Link      string           `json:"link"`
	Duplex    string           `json:"duplex"`
	Medium    string           `json:"medium"`
	MAC       string           `json:"mac"`
	Speed     int              `json:"speed"`
	Neighbors []ExportNeighbor `json:"neighbors"`
}

// ExportNeighbor is a neighbour a port hears (LLDP).
type ExportNeighbor struct {
	System          string `json:"system"`
	ChassisID       string `json:"chassis_id"`
	ManagementIP    string `json:"management_ip"`
	Port            string `json:"port"`
	PortDescription string `json:"port_description"`
	Description     string `json:"description"`
}

// ExportSDWAN is the choice between the uplinks of a device.
type ExportSDWAN struct {
	Active  bool `json:"active"`
	Members []struct {
		Interface string `json:"interface"`
		Zone      string `json:"zone"`
		Priority  int    `json:"priority"`
	} `json:"members"`
}

// ExportDDNS is a name that follows the address of an interface.
type ExportDDNS struct {
	Interface string `json:"interface"`
	Name      string `json:"name"`
	Service   string `json:"service"`
	Kind      string `json:"kind"`
}

// ExportTunnel is a VPN tunnel as one end knows it.
type ExportTunnel struct {
	Name          string `json:"name"`
	Interface     string `json:"interface"`
	Type          string `json:"type"`
	Peer          string `json:"peer"`
	PeerIP        string `json:"peer_ip"`
	State         string `json:"state"`
	AutoNegotiate bool   `json:"auto_negotiate"`
	Passive       bool   `json:"passive"`
	Selectors     []struct {
		Name   string   `json:"name"`
		Local  []string `json:"local"`
		Remote []string `json:"remote"`
	} `json:"selectors"`
}

// ExportForward is a port forwarded to a target inside.
type ExportForward struct {
	Name         string `json:"name"`
	Interface    string `json:"interface"`
	ExternalIP   string `json:"external_ip"`
	ExternalPort string `json:"external_port"`
	TargetIP     string `json:"target_ip"`
	TargetPort   string `json:"target_port"`
	Protocol     string `json:"protocol"`
}

// ParseExport reads a device export strictly: one JSON value of ExportFormat with no key the format does not know.
func ParseExport(data []byte) (*Export, error) {
	if len(data) > MaxExportSize {
		return nil, &Error{Text: fmt.Sprintf("the file is larger than %d MiB", MaxExportSize>>20)}
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var head struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, &Error{Line: jsonLine(data, err), Text: "it is not a JSON object"}
	}
	if head.Format != ExportFormat {
		return nil, &Error{Text: fmt.Sprintf("its format is not %q", ExportFormat)}
	}
	var out Export
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&out); err != nil {
		return nil, &Error{Line: jsonLine(data, err), Text: strings.TrimPrefix(err.Error(), "json: ")}
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, &Error{Text: "more follows the JSON object"}
	}
	return &out, nil
}

// jsonLine is the line an error of the JSON decoder names by its offset, 0 where it names none.
func jsonLine(data []byte, err error) int {
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	var at int64
	switch {
	case errors.As(err, &syntax):
		at = syntax.Offset
	case errors.As(err, &kind):
		at = kind.Offset
	default:
		return 0
	}
	return 1 + bytes.Count(data[:min(int(at), len(data))], []byte("\n"))
}

// Layer lays written plans over what was generated, one after the other (Merge). A written plan goes on unmerged, so
// what it takes out with entfaellt is taken out of everything below it.
func Layer(generated *Plan, written ...*Plan) *Plan {
	out := generated
	for _, p := range written {
		out = Merge(out, p)
	}
	return out
}

// Resolve makes the plans the section shows from the written ones: each with the sites of its devices below what it
// writes itself. based tells that the target holds changes on the actual plan; then it is the generated sites of the
// devices of both, the actual plan over them and the target over that. An export that could not be read is nil. A plan
// that stays nil was not there.
func Resolve(actual, target *Plan, actualExport, targetExport *Export, based bool) (a, t *Plan) {
	a, t = actual, target
	if actual != nil && actualExport != nil {
		from, _, _ := Generate(actual.Devices, actualExport)
		a = Layer(from, actual)
	}
	switch {
	case target == nil:
	case based && actual != nil:
		export := targetExport
		if export == nil {
			export = actualExport
		}
		if export == nil {
			return a, Merge(actual, target)
		}
		from, _, _ := Generate(append(slices.Clone(actual.Devices), target.Devices...), export)
		t = Layer(from, actual, target)
	case targetExport != nil:
		from, _, _ := Generate(target.Devices, targetExport)
		t = Layer(from, target)
	}
	return a, t
}

// Generate makes a site for each device named, taken from the export: the site's ID and name are the name of the
// device, its box is the firewall. missing are the names the export has no device for, twice those it has more than one
// for: neither becomes a site.
func Generate(devices []string, export *Export) (from *Plan, missing, twice []string) {
	byName := map[string][]*ExportDevice{}
	for i := range export.Devices {
		d := &export.Devices[i]
		byName[d.Name] = append(byName[d.Name], d)
	}
	var chosen []*ExportDevice
	seen := map[string]bool{}
	for _, name := range devices {
		if seen[name] {
			continue
		}
		seen[name] = true
		switch found := byName[name]; {
		case name == "" || len(found) == 0:
			missing = append(missing, name)
		case len(found) > 1:
			twice = append(twice, name)
		default:
			chosen = append(chosen, found[0])
		}
	}
	from = &Plan{}
	for _, d := range chosen {
		from.Sites = append(from.Sites, siteOf(d, chosen))
	}
	if tunnels := tunnelsOf(chosen); len(tunnels) > 0 {
		from.VPN = &VPN{Type: "ipsec", Tunnels: tunnels}
	}
	return from, missing, twice
}

// names hands out names that are there once, as the form asks: a second "lan" becomes "lan (port2)".
type names map[string]bool

func (n names) take(name, other string) string {
	name = or(name, or(other, "unnamed"))
	out := name
	if n[out] && other != "" && other != name {
		out = name + " (" + other + ")"
	}
	for i := 2; n[out]; i++ {
		out = name + " " + strconv.Itoa(i)
	}
	n[out] = true
	return out
}

// address reads an interface address: its network and itself where it is written with a prefix length, else as it is.
func address(ip string) (network, own string) {
	if p, err := netip.ParsePrefix(ip); err == nil && p.Bits() < p.Addr().BitLen() {
		return p.Masked().String(), p.Addr().String()
	}
	return ip, ""
}

func set(ip string) bool { return ip != "" && !strings.HasPrefix(ip, "0.0.0.0") }

func siteOf(d *ExportDevice, chosen []*ExportDevice) Site {
	var notes []string
	if d.Firmware != "" {
		notes = append(notes, "firmware "+d.Firmware)
	}
	for _, e := range d.Errors {
		notes = append(notes, "export: "+e)
	}
	box := &Box{Name: d.Name, Model: d.Model, Note: strings.Join(notes, "; ")}
	for _, p := range d.Ports {
		box.Ports.Names = append(box.Ports.Names, p.Name)
	}
	s := Site{ID: d.Name, Name: d.Name, Role: d.Group, Firewall: box, Physical: &Physical{}}

	wans, nets := names{}, names{}
	netOf := map[string]string{} // the network of an interface, by the interface
	for _, i := range d.Interfaces {
		if strings.EqualFold(i.Role, "wan") {
			w := WAN{Name: wans.take(i.Name, ""), Line: i.Alias, IP: i.IP, Note: down(i.Status)}
			switch {
			case i.Mode != "" && !strings.EqualFold(i.Mode, "static"):
				w.IP = strings.TrimSpace(i.Mode + " " + i.IP)
			case set(i.IP):
				w.IP = "fix " + i.IP
			}
			var dyn []string
			for _, x := range d.DDNS {
				if x.Interface == i.Name {
					dyn = append(dyn, x.Name)
				}
			}
			w.DynDNS = strings.Join(dyn, ", ")
			for _, m := range d.SDWAN.Members {
				if d.SDWAN.Active && m.Interface == i.Name {
					w.Role = strings.Join(strings.Fields("sd-wan "+m.Zone+" priority "+strconv.Itoa(m.Priority)), " ")
				}
			}
			s.WANs = append(s.WANs, w)
			continue
		}
		if !set(i.IP) && len(i.Hosts) == 0 || strings.EqualFold(i.Type, "tunnel") {
			continue
		}
		n := Net{Name: nets.take(i.Alias, i.Name)}
		netOf[i.Name] = n.Name
		if set(i.IP) {
			n.IP, n.GW = address(i.IP)
		}
		if i.VLAN > 0 {
			n.VLAN = &i.VLAN
		}
		note := []string{down(i.Status)}
		if len(i.SecondaryIPs) > 0 {
			note = append(note, "also "+strings.Join(i.SecondaryIPs, ", "))
		}
		n.Note = strings.Join(slices.DeleteFunc(note, func(s string) bool { return s == "" }), "; ")
		hosts := names{}
		for _, h := range i.Hosts {
			n.Devices = append(n.Devices, Device{Name: hosts.take(or(h.Hostname, or(h.IP, h.MAC)), or(h.IP, h.MAC)), IP: h.IP})
		}
		s.Nets = append(s.Nets, n)
	}

	for _, p := range d.Ports {
		var nets []string
		if n := netOf[p.Interface]; n != "" {
			nets = []string{n}
		}
		cable := func(to, port, note string) {
			// A cable between two of the chosen devices that both hear is told once, by the one whose name comes first.
			if to == "" || to < d.Name && hears(chosen, to, d.Name) {
				return
			}
			ends := p.Name
			if port != "" {
				ends += " <> " + port
			}
			s.Physical.Cables = append(s.Physical.Cables, Cable{A: d.Name, B: to, Ports: Ports{Names: []string{ends}}, Nets: nets, Note: note})
		}
		for _, x := range p.Neighbors {
			cable(or(x.System, x.ChassisID), x.Port, x.Description)
		}
		if len(p.Neighbors) == 0 {
			cable(p.Switch, "", "")
		}
	}

	for _, f := range d.Forwards {
		target := f.TargetIP
		if f.TargetPort != "" {
			target += " port " + f.TargetPort
		}
		s.Forwards = append(s.Forwards, Forward{Name: f.Name, WAN: f.Interface, Router: d.Name, Target: target,
			Port: Text(strings.TrimSpace(f.ExternalPort + " " + f.Protocol))})
	}
	return s
}

func down(status string) string {
	if strings.EqualFold(status, "down") {
		return "down"
	}
	return ""
}

func isChosen(chosen []*ExportDevice, name string) bool {
	return slices.ContainsFunc(chosen, func(d *ExportDevice) bool { return d.Name == name })
}

// hears tells whether a chosen device of that name has the other one as a neighbour or switch on a port.
func hears(chosen []*ExportDevice, name, other string) bool {
	for _, d := range chosen {
		if d.Name != name {
			continue
		}
		for _, p := range d.Ports {
			if len(p.Neighbors) == 0 && p.Switch == other {
				return true
			}
			for _, x := range p.Neighbors {
				if or(x.System, x.ChassisID) == other {
					return true
				}
			}
		}
	}
	return false
}

// peerOf is the other end of a tunnel: the chosen device of its peer's name or of an interface with its address, else
// what the export says of it.
func peerOf(t ExportTunnel, chosen []*ExportDevice) (string, bool) {
	if isChosen(chosen, t.Peer) {
		return t.Peer, true
	}
	if set(t.PeerIP) {
		for _, d := range chosen {
			for _, i := range d.Interfaces {
				if _, own := address(i.IP); own == t.PeerIP || i.IP == t.PeerIP {
					return d.Name, true
				}
			}
		}
	}
	return or(t.Peer, or(t.PeerIP, "unknown peer")), false
}

// tunnelsOf lists the tunnels of the chosen devices. A tunnel both ends know is there once: the one the first of them
// by name tells takes the place of one the other end tells back. A tunnel is named with the device that tells it, so the
// same tunnel has the same name in the actual and the target plan, whatever else they list.
func tunnelsOf(chosen []*ExportDevice) []Tunnel {
	var out []Tunnel
	used := names{}
	open := map[[2]string]int{} // tunnels told by one end only, by who told and whom
	ordered := slices.Clone(chosen)
	slices.SortStableFunc(ordered, func(a, b *ExportDevice) int { return strings.Compare(a.Name, b.Name) })
	for _, d := range ordered {
		for _, t := range d.VPN {
			peer, known := peerOf(t, chosen)
			if known && open[[2]string{peer, d.Name}] > 0 {
				open[[2]string{peer, d.Name}]--
				continue
			}
			if known {
				open[[2]string{d.Name, peer}]++
			}
			var nets []string
			for _, s := range t.Selectors {
				if len(s.Local) > 0 || len(s.Remote) > 0 {
					nets = append(nets, strings.Join(s.Local, " ")+" <> "+strings.Join(s.Remote, " "))
				}
			}
			out = append(out, Tunnel{Name: used.take(or(t.Name, "tunnel")+" ("+d.Name+")", ""), A: d.Name, B: peer, Nets: nets})
		}
	}
	return out
}
