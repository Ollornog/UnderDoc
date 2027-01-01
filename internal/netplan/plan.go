// SPDX-License-Identifier: MIT

// Package netplan reads the network plans of a team wiki (T-65, docs/network-plans.md): a YAML file of sites, their
// networks, devices, cables and VPN tunnels, the actual plan and, optionally, a target plan that holds only what changes
// on top of a base. The keys are the German keys of the files as the team wiki writes them; the code names them in
// English. Decoding is strict: a key the form does not know is an error with its line, never dropped silently.
package netplan

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// MaxSize is the largest file a plan is read from.
const MaxSize = 1 << 20

// Plan is a network plan.
type Plan struct {
	Title string `yaml:"titel"`
	// DeviceExport names the file of a device export, beside the plan; Devices the devices of it that each make a site
	// (devices.go).
	DeviceExport string   `yaml:"device_export"`
	Devices      []string `yaml:"devices"`
	// Base is, in a target plan, the file of the actual plan its changes go on.
	Base  string `yaml:"basis"`
	VPN   *VPN   `yaml:"vpn"`
	Sites []Site `yaml:"standorte"`
}

// VPN is the kind of the tunnels and the tunnels between sites.
type VPN struct {
	Type    string   `yaml:"typ"`
	Tunnels []Tunnel `yaml:"tunnel"`
}

// Tunnel joins two sites, A and B by their IDs; Nets are "X" or "X <> Y".
type Tunnel struct {
	Name string   `yaml:"name"`
	A    string   `yaml:"a"`
	B    string   `yaml:"b"`
	Nets []string `yaml:"netze"`
	Gone bool     `yaml:"entfaellt"`
}

// Site is a place with its line to the internet, its boxes, networks and cables.
type Site struct {
	ID       string    `yaml:"id"`
	Name     string    `yaml:"name"`
	Role     string    `yaml:"rolle"`
	Note     string    `yaml:"hinweis"`
	External bool      `yaml:"extern"`
	VPNDNS   string    `yaml:"vpn_dns"`
	Internet *Internet `yaml:"internet"`
	Router   *Box      `yaml:"router"`
	Firewall *Box      `yaml:"firewall"`
	WANs     []WAN     `yaml:"wan"`
	Nets     []Net     `yaml:"netze"`
	Forwards []Forward `yaml:"weiterleitungen"`
	Accesses []Access  `yaml:"zugriffe"`
	Physical *Physical `yaml:"physisch"`
	Gone     bool      `yaml:"entfaellt"`
}

// Internet names the line and the WAN port a site reaches the internet by.
type Internet struct {
	Line string `yaml:"leitung"`
	WAN  string `yaml:"wan"`
}

// WAN is an uplink: a port (wan1), its line, its address ("fix 203.0.113.10" or "dynamisch") and gateway.
type WAN struct {
	Name   string `yaml:"name"`
	Line   string `yaml:"leitung"`
	IP     string `yaml:"ip"`
	GW     string `yaml:"gw"`
	DynDNS string `yaml:"dyndns"`
	Role   string `yaml:"rolle"`
	Net    string `yaml:"netz"`
	Bridge bool   `yaml:"bridge"`
	Note   string `yaml:"hinweis"`
	Router *Box   `yaml:"router"`
	Via    []Box  `yaml:"ueber"`
	Gone   bool   `yaml:"entfaellt"`
}

// Net is a network of a site: its VLAN, its address and gateway, and the devices in it. On is "router", or empty for the
// firewall.
type Net struct {
	Name       string   `yaml:"name"`
	On         string   `yaml:"an"`
	VLAN       *int     `yaml:"vlan"`
	IP         string   `yaml:"ip"`
	GW         string   `yaml:"gw"`
	DNS        []string `yaml:"dns"`
	Customer   bool     `yaml:"kunde"`
	SecondIPOn string   `yaml:"zweite_ip_auf"`
	Note       string   `yaml:"hinweis"`
	Devices    []Device `yaml:"geraete"`
	Gone       bool     `yaml:"entfaellt"`
}

// Forward is a port forwarded from a WAN to a target inside.
type Forward struct {
	Name   string `yaml:"name"`
	WAN    string `yaml:"wan"`
	Router string `yaml:"router"`
	Target string `yaml:"ziel"`
	Port   Text   `yaml:"port"`
}

// Access is a way in from somewhere to a target: by "route" or "nat".
type Access struct {
	Name    string `yaml:"name"`
	From    string `yaml:"von"`
	Target  string `yaml:"ziel"`
	Port    Text   `yaml:"port"`
	Way     string `yaml:"weg"`
	Outside Text   `yaml:"aussen"`
}

// Physical holds the boxes of a site and the cables between them.
type Physical struct {
	Boxes  []Box   `yaml:"geraete"`
	Cables []Cable `yaml:"kabel"`
}

// Cable joins A and B, on its Ports, carrying Nets (Untagged the one without a tag), with the Devices behind it.
type Cable struct {
	A        string   `yaml:"a"`
	B        string   `yaml:"b"`
	Ports    Ports    `yaml:"ports"`
	Nets     []string `yaml:"netze"`
	Untagged string   `yaml:"untagged"`
	Devices  []string `yaml:"geraete"`
	Note     string   `yaml:"hinweis"`
}

// Box is a router, firewall, switch or other device with ports.
type Box struct {
	Name           string   `yaml:"name"`
	Role           string   `yaml:"rolle"`
	Model          string   `yaml:"modell"`
	Note           string   `yaml:"hinweis"`
	Customer       bool     `yaml:"kunde"`
	DNS            []string `yaml:"dns"`
	Ports          Ports    `yaml:"ports"`
	PortForwarding Forwards `yaml:"portforwarding"`
}

// Device is a device in a network: a name, or a name with an address and a note. Gone takes it out in a target plan.
type Device struct {
	Name string `yaml:"name"`
	IP   string `yaml:"ip"`
	Note string `yaml:"hinweis"`
	Gone bool   `yaml:"entfaellt"`
}

// UnmarshalYAML reads a device as its name alone or as a mapping.
func (d *Device) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*d = Device{Name: node.Value}
		return nil
	}
	type plain Device
	var p plain
	if err := strict(node, &p); err != nil {
		return err
	}
	*d = Device(p)
	return nil
}

// Ports are the ports of a box or a cable: a number n (ports 1 to n), a list of names, or one name.
type Ports struct {
	Count int
	Names []string
}

// UnmarshalYAML reads a number, a list or one name.
func (p *Ports) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!int" {
			n, err := strconv.Atoi(node.Value)
			if err != nil || n < 0 || n > 10000 {
				return lineError(node, "ports is a number from 0 to 10000, a list or a name")
			}
			*p = Ports{Count: n}
			return nil
		}
		*p = Ports{Names: []string{node.Value}}
		return nil
	case yaml.SequenceNode:
		var names []string
		if err := strict(node, &names); err != nil {
			return err
		}
		*p = Ports{Names: names}
		return nil
	}
	return lineError(node, "ports is a number, a list or a name")
}

// String writes the ports as the plan holds them.
func (p Ports) String() string {
	if p.Count > 0 {
		return strconv.Itoa(p.Count)
	}
	return strings.Join(p.Names, ", ")
}

// Forwards are the port forwardings of a box: "keine" (none), one, or a list.
type Forwards struct {
	None  bool
	Items []string
}

// none is how a plan says that a box forwards no port.
const none = "keine"

// UnmarshalYAML reads "keine", one forwarding or a list.
func (f *Forwards) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if strings.EqualFold(strings.TrimSpace(node.Value), none) {
			*f = Forwards{None: true}
			return nil
		}
		*f = Forwards{Items: []string{node.Value}}
		return nil
	case yaml.SequenceNode:
		var items []string
		if err := strict(node, &items); err != nil {
			return err
		}
		*f = Forwards{Items: items}
		return nil
	}
	return lineError(node, `portforwarding is "keine", one forwarding or a list`)
}

// String writes the forwardings: "none", or them apart by commas.
func (f Forwards) String() string {
	if f.None {
		return "none"
	}
	return strings.Join(f.Items, ", ")
}

// Text is a scalar of any kind kept as written: a port may be 443 or "443-445", a way out yes or a word.
type Text string

// UnmarshalYAML takes any scalar as its text.
func (t *Text) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return lineError(node, "expected one value, not a list or mapping")
	}
	*t = Text(node.Value)
	return nil
}

// Error is what is wrong in a plan, with the line where a line is known.
type Error struct {
	Line int
	Text string
	// format and args are the sentence Text was made of, so In can say it in another language; "" where Text is it.
	format string
	args   []any
}

// Word is an argument of a message that is a word of the form, such as "network", not a name from the plan: In says it
// in the language of the message.
type Word string

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Text)
	}
	return e.Text
}

// In is the message as say puts it: say takes an English format and its arguments. What the decoder of a file said
// stays as it is when say has no words for it.
func (e *Error) In(say func(string, ...any) string) string {
	format, args := e.format, make([]any, len(e.args))
	for i, a := range e.args {
		if w, ok := a.(Word); ok {
			a = say(string(w))
		}
		args[i] = a
	}
	if format == "" {
		format = e.Text
	}
	text := say(format, args...)
	if e.Line > 0 {
		return say("line %d: %s", e.Line, text)
	}
	return text
}

func errorf(format string, args ...any) *Error {
	return &Error{Text: fmt.Sprintf(format, args...), format: format, args: args}
}

func lineError(node *yaml.Node, text string) error { return &Error{Line: node.Line, Text: text} }

// strict decodes a node with unknown keys as errors, as Parse does for the whole plan: a decoder a type calls for a part
// would else drop them.
func strict(node *yaml.Node, v any) error { return node.Load(v, yaml.WithKnownFields()) }

// Parse reads a plan strictly: one document, every key known, no larger than MaxSize.
func Parse(data []byte) (*Plan, error) {
	if len(data) > MaxSize {
		return nil, errorf("the file is larger than %d KiB", MaxSize>>10)
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var p Plan
	if err := yaml.Load(data, &p, yaml.WithKnownFields()); err != nil {
		return nil, cleanError(err)
	}
	return &p, p.check()
}

// cleanError gives the first error of the decoder as one sentence with its line.
func cleanError(err error) error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	text := strings.TrimSpace(err.Error())
	if first, _, ok := strings.Cut(text, "\n"); ok {
		text = first
	}
	line := 0
	for {
		m := linePrefix.FindStringSubmatchIndex(text)
		if m == nil {
			break
		}
		line, _ = strconv.Atoi(text[m[2]:m[3]])
		text = text[m[1]:]
	}
	text = strings.TrimSpace(text)
	if m := unknownField.FindStringSubmatch(text); m != nil {
		e := errorf(`the key "%s" is not part of the form`, m[1])
		e.Line = line
		return e
	}
	return &Error{Line: line, Text: text}
}

var (
	// linePrefix finds the line the decoder names, after its own words before it.
	linePrefix = regexp.MustCompile(`^(?:[a-z ]+:\s*)*line (\d+):\s*`)
	// unknownField is how the decoder names a key the form does not know.
	unknownField = regexp.MustCompile(`^field (.+) not found in type \S+$`)
)

// check finds what the form needs beyond its keys: a name or ID where the comparison of actual and target matches by
// it, each once.
func (p *Plan) check() error {
	sites := map[string]bool{}
	for i, s := range p.Sites {
		if s.ID == "" {
			return errorf("site %d has no id", i+1)
		}
		if sites[s.ID] {
			return errorf("the site id %q is there twice", s.ID)
		}
		sites[s.ID] = true
		if err := unique("WAN", s.ID, len(s.WANs), func(i int) string { return s.WANs[i].Name }); err != nil {
			return err
		}
		if err := unique("network", s.ID, len(s.Nets), func(i int) string { return s.Nets[i].Name }); err != nil {
			return err
		}
		for _, n := range s.Nets {
			if err := unique("device", s.ID+" "+n.Name, len(n.Devices), func(i int) string { return n.Devices[i].Name }); err != nil {
				return err
			}
		}
	}
	if p.VPN != nil {
		return unique("tunnel", "the VPN", len(p.VPN.Tunnels), func(i int) string { return p.VPN.Tunnels[i].Name })
	}
	return nil
}

func unique(what, where string, n int, name func(int) string) error {
	seen := map[string]bool{}
	for i := range n {
		k := name(i)
		if k == "" {
			return errorf("a %s of %s has no name", Word(what), where)
		}
		if seen[k] {
			return errorf("the %s %q of %s is there twice", Word(what), k, where)
		}
		seen[k] = true
	}
	return nil
}
