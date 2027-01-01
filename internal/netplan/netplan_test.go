// SPDX-License-Identifier: MIT

package netplan

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// actualPlan uses every key of the form, the short forms included (a device as a name, ports as a number and a list,
// portforwarding as "keine", one and a list). Names are made up, addresses from RFC 5737.
const actualPlan = `titel: Example network
device_export: export-a.json
devices: [fw-a]
vpn:
  typ: ipsec
  tunnel:
    - {name: hq-branch, a: hq, b: branch, netze: ["office <> shop"]}
    - {name: hq-old, a: hq, b: old}
standorte:
  - id: hq
    name: Head office
    rolle: main
    hinweis: rack in room 1
    extern: false
    vpn_dns: vpn.example.org
    internet: {leitung: fibre, wan: wan1}
    router: {name: rt-hq, rolle: modem, modell: M1, ports: 4, portforwarding: keine}
    firewall: {name: fw-hq, modell: F60, ports: [lan1, lan2, dmz], portforwarding: [443 to web, 25 to mail], dns: [192.0.2.53]}
    wan:
      - name: wan1
        leitung: fibre
        ip: fix 203.0.113.10
        gw: 203.0.113.1
        dyndns: hq.example.net
        rolle: main
        netz: transfer
        bridge: true
        hinweis: line 1
        router: {name: rt-hq}
        ueber: [{name: ont-1, portforwarding: 80 to web}]
    netze:
      - name: office
        vlan: 10
        ip: 192.0.2.0/25
        gw: 192.0.2.1
        dns: [192.0.2.53]
        geraete: [printer-1, {name: nas-1, ip: 192.0.2.20, hinweis: second shelf}]
      - name: guests
        an: router
        vlan: 20
        ip: 198.51.100.0/24
        gw: 198.51.100.1
        kunde: true
        zweite_ip_auf: fw-hq
        hinweis: only internet
    weiterleitungen: [{name: web, wan: wan1, router: rt-hq, ziel: 192.0.2.30, port: 443}]
    zugriffe: [{name: support, von: vendor, ziel: nas-1, port: "22", weg: nat, aussen: yes}]
    physisch:
      geraete: [{name: sw-hq, rolle: switch, ports: 24, kunde: false}]
      kabel:
        - {a: fw-hq, b: sw-hq, ports: lan1 <> 24, netze: [office, guests], untagged: office, geraete: [printer-1], hinweis: blue}
        - {a: sw-hq, b: printer-1, ports: 3}
  - id: branch
    name: Shop
    firewall: {name: fw-branch}
    netze: [{name: shop, vlan: 30, ip: 192.0.2.128/25, gw: 192.0.2.129}]
  - id: old
    name: Old store
`

// targetPlan holds only the changes on actualPlan.
const targetPlan = `basis: actual.yaml
vpn:
  tunnel:
    - {name: hq-old, entfaellt: true}
    - {name: hq-lab, a: hq, b: lab}
standorte:
  - id: hq
    netze:
      - name: office
        gw: 192.0.2.2
        geraete: [{name: printer-1, entfaellt: true}, {name: cam-1, ip: 192.0.2.40}]
      - {name: guests, entfaellt: true}
  - {id: old, entfaellt: true}
  - id: lab
    name: Lab
    firewall: {name: fw-lab}
    netze: [{name: lab, ip: 198.51.100.0/26}]
`

func mustParse(t *testing.T, text string) *Plan {
	t.Helper()
	p, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestTheWholeFormReads: every key of the form and every short form reads into its field.
func TestTheWholeFormReads(t *testing.T) {
	p := mustParse(t, actualPlan)
	hq := p.Sites[0]
	if p.Title != "Example network" || p.DeviceExport != "export-a.json" || !slices.Equal(p.Devices, []string{"fw-a"}) || p.VPN.Type != "ipsec" || len(p.VPN.Tunnels) != 2 ||
		!slices.Equal(p.VPN.Tunnels[0].Nets, []string{"office <> shop"}) {
		t.Errorf("plan: %+v", p)
	}
	if hq.Router.Ports.Count != 4 || !hq.Router.PortForwarding.None || !slices.Equal(hq.Firewall.Ports.Names, []string{"lan1", "lan2", "dmz"}) ||
		!slices.Equal(hq.Firewall.PortForwarding.Items, []string{"443 to web", "25 to mail"}) || hq.Internet.WAN != "wan1" || hq.VPNDNS == "" {
		t.Errorf("boxes: %+v %+v", hq.Router, hq.Firewall)
	}
	w := hq.WANs[0]
	if w.IP != "fix 203.0.113.10" || !w.Bridge || w.Router.Name != "rt-hq" || w.Via[0].PortForwarding.Items[0] != "80 to web" || w.DynDNS == "" {
		t.Errorf("wan: %+v", w)
	}
	office, guests := hq.Nets[0], hq.Nets[1]
	if *office.VLAN != 10 || office.Devices[0] != (Device{Name: "printer-1"}) || office.Devices[1] != (Device{Name: "nas-1", IP: "192.0.2.20", Note: "second shelf"}) ||
		guests.On != "router" || !guests.Customer || guests.SecondIPOn != "fw-hq" {
		t.Errorf("nets: %+v %+v", office, guests)
	}
	if hq.Forwards[0].Port != "443" || hq.Accesses[0].Outside != "yes" || hq.Accesses[0].Way != "nat" {
		t.Errorf("forwards and accesses: %+v %+v", hq.Forwards, hq.Accesses)
	}
	c := hq.Physical.Cables
	if c[0].Ports.String() != "lan1 <> 24" || c[1].Ports.Count != 3 || c[0].Untagged != "office" || hq.Physical.Boxes[0].Ports.Count != 24 {
		t.Errorf("physical: %+v", hq.Physical)
	}
}

// TestAnUnknownKeyIsAnErrorWithItsLine: strict at every depth, also inside the short forms that decode themselves.
func TestAnUnknownKeyIsAnErrorWithItsLine(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"titel: x\nfarbe: blau\n", "line 2:"},
		{"standorte:\n  - id: a\n    netze:\n      - name: n\n        geraete:\n          - {name: d, mac: x}\n", "line 6:"},
		{"standorte:\n  - id: a\n    router: {name: r, preis: 3}\n", "line 3:"},
		{"vpn:\n  typ: x\n  tunnel:\n    - {name: t, a: a, b: b, farbe: rot}\n", "line 4:"},
		{"standorte:\n  - id: a\n    router: {name: r, ports: {a: 1}}\n", "line 3:"},
		{"standorte:\n  - id: a\n    zugriffe: [{name: z, port: [1, 2]}]\n", "line 3:"},
		// A device takes a note (B-50), no other new key.
		{"standorte:\n  - id: a\n    netze:\n      - name: n\n        geraete: [{name: d, farbe: rot}]\n", "line 5: the key \"farbe\" is not part of the form"},
	} {
		_, err := Parse([]byte(c.text))
		var e *Error
		if !errors.As(err, &e) || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%q: %v", c.text, err)
		}
	}
	for _, c := range []string{"standorte:\n  - name: no id\n", "standorte:\n  - id: a\n  - id: a\n",
		"standorte:\n  - id: a\n    netze: [{name: n}, {name: n}]\n", "vpn: {tunnel: [{a: x}]}\n"} {
		if _, err := Parse([]byte(c)); err == nil {
			t.Errorf("%q reads without an error", c)
		}
	}
	if _, err := Parse([]byte(strings.Repeat("#", MaxSize+1))); err == nil {
		t.Error("a file over the limit reads")
	}
}

// TestTheTargetIsTheBaseWithTheChanges: matched by site id, network, device and tunnel name; entfaellt takes out; what
// the change leaves empty stays as the base has it.
func TestTheTargetIsTheBaseWithTheChanges(t *testing.T) {
	actual, change := mustParse(t, actualPlan), mustParse(t, targetPlan)
	target := Merge(actual, change)
	var ids []string
	for _, s := range target.Sites {
		ids = append(ids, s.ID)
	}
	if !slices.Equal(ids, []string{"hq", "branch", "lab"}) {
		t.Fatalf("sites: %v", ids)
	}
	hq := target.Sites[0]
	if len(hq.Nets) != 1 || hq.Nets[0].GW != "192.0.2.2" || hq.Nets[0].IP != "192.0.2.0/25" || *hq.Nets[0].VLAN != 10 || hq.Name != "Head office" {
		t.Errorf("hq: %+v", hq.Nets)
	}
	var devices []string
	for _, d := range hq.Nets[0].Devices {
		devices = append(devices, d.Name+" "+d.IP)
	}
	if !slices.Equal(devices, []string{"nas-1 192.0.2.20", "cam-1 192.0.2.40"}) {
		t.Errorf("devices: %v", devices)
	}
	var tunnels []string
	for _, tu := range target.VPN.Tunnels {
		tunnels = append(tunnels, tu.Name)
	}
	if !slices.Equal(tunnels, []string{"hq-branch", "hq-lab"}) || target.VPN.Type != "ipsec" {
		t.Errorf("tunnels: %v", tunnels)
	}
	// The base is not changed by the merge.
	if len(actual.Sites) != 3 || len(actual.Sites[0].Nets) != 2 || len(actual.Sites[0].Nets[0].Devices) != 2 {
		t.Error("the merge changed the base")
	}
}

func rowsOf(tables []Table, key string) map[string]Row {
	out := map[string]Row{}
	for _, t := range tables {
		if t.Key == key {
			for _, r := range t.Rows {
				out[strings.ReplaceAll(r.Key, "\x00", "/")] = r
			}
		}
	}
	return out
}

// TestADeviceKeepsItsNote: a device takes `hinweis` as a network does (B-50), the short form has none; the note is the
// last cell of its row, a target plan that changes the address keeps it, and one that changes the note marks the row.
func TestADeviceKeepsItsNote(t *testing.T) {
	const site = "standorte:\n  - id: a\n    netze:\n      - name: n\n        geraete: "
	actual := mustParse(t, site+`[{name: x, ip: 192.0.2.1, hinweis: "in the cupboard"}, y]`+"\n")
	if d := actual.Sites[0].Nets[0].Devices; d[0].Note != "in the cupboard" || d[1] != (Device{Name: "y"}) {
		t.Fatalf("devices: %+v", d)
	}
	rows := rowsOf(Tables(actual), TableDevices)
	if c := rows["a/n/x"].Cells; c[len(c)-1] != "in the cupboard" {
		t.Errorf("row of x: %v", c)
	}
	for _, c := range []struct{ change, ip, note string }{
		{`[{name: x, ip: 192.0.2.2}]`, "192.0.2.2", "in the cupboard"},
		{`[{name: x, hinweis: "on the desk"}]`, "192.0.2.1", "on the desk"},
	} {
		merged := Merge(actual, mustParse(t, site+c.change+"\n"))
		if d := merged.Sites[0].Nets[0].Devices[0]; d.IP != c.ip || d.Note != c.note {
			t.Errorf("%s: %+v", c.change, d)
		}
		if r := rowsOf(Compare(actual, merged), TableDevices)["a/n/x"]; r.Change != Changed {
			t.Errorf("%s: %q", c.change, r.Change)
		}
	}
}

// TestActualAndTargetCompare:each row is marked added, removed or changed, with the old cells beside a change.
func TestActualAndTargetCompare(t *testing.T) {
	actual := mustParse(t, actualPlan)
	tables := Compare(actual, Merge(actual, mustParse(t, targetPlan)))
	sites, nets, devices, tunnels := rowsOf(tables, TableSites), rowsOf(tables, TableNets), rowsOf(tables, TableDevices), rowsOf(tables, TableTunnels)
	for _, c := range []struct {
		row  Row
		want string
	}{
		{sites["hq"], Same}, {sites["old"], Removed}, {sites["lab"], Added},
		{nets["hq/office"], Changed}, {nets["hq/guests"], Removed}, {nets["branch/shop"], Same}, {nets["lab/lab"], Added},
		{devices["hq/office/printer-1"], Removed}, {devices["hq/office/cam-1"], Added}, {devices["hq/office/nas-1"], Same},
		{tunnels["hq-old"], Removed}, {tunnels["hq-lab"], Added}, {tunnels["hq-branch"], Same},
	} {
		if c.row.Change != c.want || c.row.Key == "" {
			t.Errorf("%q: %q, want %q", c.row.Key, c.row.Change, c.want)
		}
	}
	if o := nets["hq/office"]; o.Old[4] != "192.0.2.1" || o.Cells[4] != "192.0.2.2" {
		t.Errorf("the changed gateway: %v → %v", o.Old, o.Cells)
	}
	if a, r, c := Counts(tables); a != 5 || r != 4 || c != 1 {
		t.Errorf("counts: %d added, %d removed, %d changed", a, r, c)
	}
	// The removed network stays where it stood: after office.
	for _, tb := range tables {
		if tb.Key == TableNets && (tb.Rows[0].Cells[1] != "office" || tb.Rows[1].Cells[1] != "guests") {
			t.Errorf("order of the networks: %v %v", tb.Rows[0].Cells, tb.Rows[1].Cells)
		}
	}
	// One plan alone compares nothing.
	if a, r, c := Counts(Tables(actual)); a+r+c != 0 {
		t.Error("a plan alone has changes")
	}
}

// TestTheDiagramMarksTheChangesInWords: new and removed are said in the label and by the line, not by colour; no text
// of the plan reaches Mermaid's syntax unquoted.
func TestTheDiagramMarksTheChangesInWords(t *testing.T) {
	actual := mustParse(t, actualPlan)
	src, ok := Diagram(Compare(actual, Merge(actual, mustParse(t, targetPlan))))
	if !ok {
		t.Fatal("no diagram")
	}
	// A removed network hangs on its box by a dotted line, a new one by a thick line.
	if !regexp.MustCompile(`n\d+ -\.- n\d+\n`).MatchString(src) || !regexp.MustCompile(`n\d+ === n\d+\n`).MatchString(src) {
		t.Errorf("the lines of removed and new networks:\n%s", src)
	}
	for _, want := range []string{"flowchart LR", `"Lab (lab) (new)"`, `"Old store (old) (removed)"`, `"guests 198.51.100.0/24 VLAN 20 (removed)"`,
		`<-.->|"hq-old (removed)"|`, `<==>|"hq-lab (new)"|`, `|"lan1 #lt;#gt; 24"|`} {
		if !strings.Contains(src, want) {
			t.Errorf("the diagram lacks %q:\n%s", want, src)
		}
	}
	// A name with syntax of Mermaid in it stays a label.
	evil := mustParse(t, "standorte:\n  - id: \"x]; click\"\n    name: '\"]\n%%'\n    router: {name: \"a\\\"b#c\"}\n")
	src, _ = Diagram(Tables(evil))
	outside := regexp.MustCompile(`"[^"\n]*"`).ReplaceAllString(src, `""`)
	if strings.ContainsAny(outside, ";%") || strings.Contains(strings.ReplaceAll(outside, "site_x_5d_3b_20click", ""), "click") || strings.Count(src, "\n") != 4 || !strings.Contains(src, "site_x_5d_3b_20click") {
		t.Errorf("syntax leaks:\n%s", src)
	}
	var big strings.Builder
	big.WriteString("standorte:\n  - id: a\n    physisch:\n      geraete:\n")
	for i := range MaxNodes + 1 {
		big.WriteString("        - name: b" + strings.Repeat("x", i%3) + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + "\n")
	}
	if _, ok := Diagram(Tables(mustParse(t, big.String()))); ok {
		t.Error("a plan over the limit is drawn")
	}
}
