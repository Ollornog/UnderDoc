// SPDX-License-Identifier: MIT

package netplan

import (
	"slices"
	"strings"
	"testing"
)

// Two made-up firewalls that know each other: names and addresses from the ranges for documentation.
const testExport = `{"format": "underdoc-devices/1", "as_of": "2026-01-01", "devices": [
  {"name": "fw-north", "group": "lab", "model": "M1", "firmware": "1.2", "errors": ["ports not read"],
   "interfaces": [
    {"name": "wan1", "alias": "fibre", "role": "wan", "ip": "203.0.113.10/29", "mode": "static"},
    {"name": "wan2", "role": "wan", "mode": "dhcp"},
    {"name": "lan1", "alias": "office", "ip": "192.0.2.1/24", "vlan": 10, "secondary_ips": ["192.0.2.2/24"],
     "hosts": [{"hostname": "printer", "ip": "192.0.2.20"}, {"hostname": "printer", "ip": "192.0.2.21"}, {"mac": "02:00:00:00:00:01"}]},
    {"name": "lan2", "alias": "office", "ip": "198.51.100.1/24"},
    {"name": "unused"},
    {"name": "to-south", "type": "tunnel", "ip": "192.0.2.250/32"}],
   "ports": [{"name": "port1", "interface": "lan1", "neighbors": [{"system": "sw-north", "port": "24"}]},
             {"name": "port2", "neighbors": [{"system": "fw-south", "port": "port2"}]},
             {"name": "port3", "switch": "sw-attic"}],
   "sdwan": {"active": true, "members": [{"interface": "wan1", "zone": "out", "priority": 1}]},
   "ddns": [{"interface": "wan1", "name": "north.example.net"}],
   "vpn": [{"name": "south", "peer": "fw-south", "selectors": [{"local": ["192.0.2.0/24"], "remote": ["198.51.100.0/24"]}]},
           {"name": "partner", "peer_ip": "203.0.113.200"}],
   "forwards": [{"name": "web", "interface": "wan1", "external_port": "443", "protocol": "tcp", "target_ip": "192.0.2.30", "target_port": "8443"}]},
  {"name": "fw-south", "ports": [{"name": "port2", "neighbors": [{"system": "fw-north", "port": "port2"}]}],
   "interfaces": [{"name": "wan1", "role": "wan", "ip": "203.0.113.20/29"}],
   "vpn": [{"name": "south", "peer_ip": "203.0.113.10"}, {"name": "partner", "peer": "elsewhere"}]},
  {"name": "double"}, {"name": "double"}
]}`

func TestADeviceBecomesASite(t *testing.T) {
	export, err := ParseExport([]byte(testExport))
	if err != nil {
		t.Fatal(err)
	}
	plan := &Plan{Title: "Lab", Devices: []string{"fw-north", "fw-south", "fw-north", "fw-gone", "double"},
		Sites: []Site{{ID: "fw-south", Name: "South house"}, {ID: "cellar", Name: "Cellar"}}}
	out, missing, twice := expand(plan, export)
	if !slices.Equal(missing, []string{"fw-gone"}) || !slices.Equal(twice, []string{"double"}) {
		t.Errorf("missing %q, twice %q", missing, twice)
	}
	var sites []string
	for _, s := range out.Sites {
		sites = append(sites, s.ID+"="+s.Name)
	}
	if want := []string{"fw-north=fw-north", "fw-south=South house", "cellar=Cellar"}; !slices.Equal(sites, want) {
		t.Fatalf("sites %q, want %q", sites, want)
	}
	north := out.Sites[0]
	if north.Firewall.Model != "M1" || north.Firewall.Note != "firmware 1.2; export: ports not read" || len(north.Firewall.Ports.Names) != 3 {
		t.Errorf("the firewall: %+v", north.Firewall)
	}
	if w := north.WANs; len(w) != 2 || w[0].IP != "fix 203.0.113.10/29" || w[0].Line != "fibre" || w[0].DynDNS != "north.example.net" ||
		w[0].Role != "sd-wan out priority 1" || w[1].IP != "dhcp" {
		t.Errorf("the uplinks: %+v", north.WANs)
	}
	if len(north.Nets) != 2 {
		t.Fatalf("networks: %+v", north.Nets)
	}
	office, second := north.Nets[0], north.Nets[1]
	if office.Name != "office" || office.IP != "192.0.2.0/24" || office.GW != "192.0.2.1" || *office.VLAN != 10 || office.Note != "also 192.0.2.2/24" {
		t.Errorf("the network: %+v", office)
	}
	if second.Name != "office (lan2)" {
		t.Errorf("a second network of one name: %q", second.Name)
	}
	var hosts []string
	for _, d := range office.Devices {
		hosts = append(hosts, d.Name)
	}
	if want := []string{"printer", "printer (192.0.2.21)", "02:00:00:00:00:01"}; !slices.Equal(hosts, want) {
		t.Errorf("hosts %q, want %q", hosts, want)
	}
	var cables []string
	for _, s := range out.Sites[:2] {
		if s.Physical != nil {
			for _, c := range s.Physical.Cables {
				cables = append(cables, c.A+">"+c.B+" "+c.Ports.String()+" "+strings.Join(c.Nets, ","))
			}
		}
	}
	if want := []string{"fw-north>sw-north port1 <> 24 office", "fw-north>fw-south port2 <> port2 ", "fw-north>sw-attic port3 "}; !slices.Equal(cables, want) {
		t.Errorf("cables %q, want %q", cables, want)
	}
	if f := north.Forwards; len(f) != 1 || f[0].Target != "192.0.2.30 port 8443" || f[0].Port != "443 tcp" {
		t.Errorf("forwards: %+v", f)
	}
	var tunnels []string
	for _, x := range out.VPN.Tunnels {
		tunnels = append(tunnels, x.Name+" "+x.A+"-"+x.B+" "+strings.Join(x.Nets, ","))
	}
	// The tunnel both ends tell is there once; two of one name are told apart.
	want := []string{"south (fw-north) fw-north-fw-south 192.0.2.0/24 <> 198.51.100.0/24", "partner (fw-north) fw-north-203.0.113.200 ",
		"partner (fw-south) fw-south-elsewhere "}
	if !slices.Equal(tunnels, want) {
		t.Errorf("tunnels %q, want %q", tunnels, want)
	}
	// What comes of it has names that are each there once, as a written plan must.
	if err := out.check(); err != nil {
		t.Error(err)
	}
}

// expand is a single plan with the sites of its devices, as Resolve makes the actual one.
func expand(p *Plan, export *Export) (*Plan, []string, []string) {
	from, missing, twice := Generate(p.Devices, export)
	return Layer(from, p), missing, twice
}

// TestATargetTakesOutAndAddsDevices: a target on a plan of devices takes a site, a tunnel and a network out with
// entfaellt, also where it names devices of its own, and a tunnel of a new device does not take the place of another
// of the same name; a cable only one end hears stays.
func TestATargetTakesOutAndAddsDevices(t *testing.T) {
	export, err := ParseExport([]byte(`{"format": "underdoc-devices/1", "devices": [
		{"name": "fw-a", "vpn": [{"name": "line", "peer": "elsewhere"}], "interfaces": [{"name": "lan", "ip": "192.0.2.1/24"}]},
		{"name": "fw-old", "vpn": [{"name": "old", "peer": "elsewhere"}]},
		{"name": "fw-new", "vpn": [{"name": "line", "peer": "elsewhere"}], "ports": [{"name": "p1", "neighbors": [{"system": "fw-a"}]}]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	actual := &Plan{Devices: []string{"fw-a", "fw-old"}, Sites: []Site{{ID: "fw-a", Name: "House"}}}
	target := &Plan{Base: "ist.yaml", Devices: []string{"fw-new"}, Sites: []Site{{ID: "fw-old", Gone: true}, {ID: "fw-a", Nets: []Net{{Name: "lan", Gone: true}}}},
		VPN: &VPN{Tunnels: []Tunnel{{Name: "old (fw-old)", Gone: true}}}}
	for _, own := range []*Export{nil, export} {
		a, b := Resolve(actual, target, export, own, true)
		var sites, tunnels []string
		for _, s := range b.Sites {
			sites = append(sites, s.ID+"="+s.Name)
		}
		for _, x := range b.VPN.Tunnels {
			tunnels = append(tunnels, x.Name)
		}
		if !slices.Equal(sites, []string{"fw-a=House", "fw-new=fw-new"}) || !slices.Equal(tunnels, []string{"line (fw-a)", "line (fw-new)"}) {
			t.Errorf("target: sites %q, tunnels %q", sites, tunnels)
		}
		if len(b.Sites[0].Nets) != 0 {
			t.Errorf("the network stays: %+v", b.Sites[0].Nets)
		}
		if p := b.Sites[1].Physical; p == nil || len(p.Cables) != 1 || p.Cables[0].B != "fw-a" {
			t.Errorf("the cable only one end hears: %+v", p)
		}
		if len(a.Sites) != 2 || len(a.VPN.Tunnels) != 2 {
			t.Errorf("actual: %d sites, %+v", len(a.Sites), a.VPN.Tunnels)
		}
	}
}

func TestADeviceExportIsReadStrictly(t *testing.T) {
	for name, c := range map[string]struct{ data, want string }{
		"not json":       {"titel: x", "it is not a JSON object"},
		"another format": {`{"format": "other/1", "devices": []}`, `its format is not "underdoc-devices/1"`},
		"unknown key":    {`{"format": "underdoc-devices/1", "devices": [{"name": "a", "colour": "red"}]}`, `unknown field "colour"`},
		"wrong kind":     {"{\"format\": \"underdoc-devices/1\",\n \"devices\": 3}", "line 2: "},
		"two values":     {`{"format": "underdoc-devices/1"} {}`, "it is not a JSON object"},
		"too large":      {strings.Repeat(" ", MaxExportSize+1), "larger than 8 MiB"},
	} {
		if _, err := ParseExport([]byte(c.data)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestTheViewsOfAPlan(t *testing.T) {
	export, err := ParseExport([]byte(testExport))
	if err != nil {
		t.Fatal(err)
	}
	out, _, _ := expand(&Plan{Devices: []string{"fw-north", "fw-south"}}, export)
	tables := Tables(out)
	if got := Sites(tables); !slices.Equal(got, []string{"fw-north", "fw-south"}) {
		t.Fatalf("sites %q", got)
	}
	keys := func(ts []Table) (out []string) {
		for _, x := range ts {
			out = append(out, x.Key)
		}
		return out
	}
	if got := keys(Overview(tables)); !slices.Equal(got, []string{TableSites, TableTunnels}) {
		t.Errorf("the overview holds %q", got)
	}
	south := Only(tables, "fw-south")
	if got := keys(south); !slices.Equal(got, []string{TableSites, TableBoxes, TableTunnels, TableWANs}) {
		t.Errorf("the view of the south holds %q", got)
	}
	for _, x := range south {
		if x.Key == TableTunnels && len(x.Rows) != 2 {
			t.Errorf("the tunnels of the south: %+v", x.Rows)
		}
	}
}
