// SPDX-License-Identifier: MIT

package netplan

import (
	"fmt"
	"strings"
)

// MaxNodes is the most boxes and networks a diagram draws; a larger plan shows its tables only.
const MaxNodes = 300

// Diagram writes the source of a Mermaid flowchart of compared tables (Compare, or Tables for one plan): each site a
// subgraph with its boxes and networks, a network joined to its router or firewall, the cables between boxes, and the
// tunnels between sites. What the target adds is marked "(new)" and joined by a thick line, what it removes "(removed)"
// and joined by a dotted line, so the difference shows without colour. ok is false when the plan is too large to draw.
func Diagram(tables []Table) (source string, ok bool) { return DiagramMarked(tables, "new", "removed") }

// DiagramMarked is Diagram with the words for what the target adds and removes in the language of its reader.
func DiagramMarked(tables []Table, added, removed string) (source string, ok bool) {
	byKey := map[string]Table{}
	for _, t := range tables {
		byKey[t.Key] = t
	}
	type node struct{ id, label string }
	sites := []string{}
	siteNodes := map[string][]node{}
	ids := map[string]string{}
	count := 0
	nodeOf := func(site, name, label string) string {
		k := site + "\x00" + name
		if id, ok := ids[k]; ok {
			return id
		}
		count++
		id := fmt.Sprintf("n%d", count)
		ids[k] = id
		if _, ok := siteNodes[site]; !ok {
			sites = append(sites, site)
		}
		siteNodes[site] = append(siteNodes[site], node{id, label})
		return id
	}
	mark := func(label, change string) string {
		switch change {
		case Added:
			return label + " (" + added + ")"
		case Removed:
			return label + " (" + removed + ")"
		}
		return label
	}
	siteName := map[string]string{}
	siteChange := map[string]string{}
	for _, r := range byKey[TableSites].Rows {
		siteName[r.Cells[0]] = r.Cells[1]
		siteChange[r.Cells[0]] = r.Change
		if _, ok := siteNodes[r.Cells[0]]; !ok {
			sites = append(sites, r.Cells[0])
			siteNodes[r.Cells[0]] = nil
		}
	}
	var edges []string
	edge := func(a, b, label, change string) {
		line := "---"
		switch change {
		case Added:
			line = "==="
		case Removed:
			line = "-.-"
		}
		if label != "" {
			edges = append(edges, fmt.Sprintf("%s %s|%s| %s", a, line, quote(label), b))
			return
		}
		edges = append(edges, fmt.Sprintf("%s %s %s", a, line, b))
	}
	for _, r := range byKey[TableBoxes].Rows {
		nodeOf(r.Cells[0], r.Cells[1], mark(r.Cells[1], r.Change))
	}
	for _, r := range byKey[TableNets].Rows {
		site, name, on := r.Cells[0], r.Cells[1], r.Cells[6]
		label := name
		if ip := r.Cells[3]; ip != "" {
			label += " " + ip
		}
		if vlan := r.Cells[2]; vlan != "" {
			label += " VLAN " + vlan
		}
		n := nodeOf(site, "\x00net "+name, mark(label, r.Change))
		if gateway := boxIn(byKey[TableBoxes], site, on); gateway != "" {
			edge(nodeOf(site, gateway, gateway), n, "", r.Change)
		}
	}
	for _, r := range byKey[TableCables].Rows {
		site := r.Cells[0]
		edge(nodeOf(site, r.Cells[1], r.Cells[1]), nodeOf(site, r.Cells[2], r.Cells[2]), r.Cells[3], r.Change)
	}
	if count > MaxNodes {
		return "", false
	}
	var tunnels []string
	for _, r := range byKey[TableTunnels].Rows {
		line := "<-->"
		switch r.Change {
		case Added:
			line = "<==>"
		case Removed:
			line = "<-.->"
		}
		tunnels = append(tunnels, fmt.Sprintf("%s %s|%s| %s", siteID(r.Cells[1]), line, quote(mark(r.Cells[0], r.Change)), siteID(r.Cells[2])))
		for _, s := range []string{r.Cells[1], r.Cells[2]} {
			if _, ok := siteNodes[s]; !ok {
				sites = append(sites, s)
				siteNodes[s] = nil
			}
		}
	}
	if len(sites) == 0 {
		return "", false
	}
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	for _, s := range sites {
		title := s
		if siteName[s] != "" {
			title = siteName[s] + " (" + s + ")"
		}
		fmt.Fprintf(&b, "  subgraph %s[%s]\n", siteID(s), quote(mark(title, siteChange[s])))
		for _, n := range siteNodes[s] {
			fmt.Fprintf(&b, "    %s[%s]\n", n.id, quote(n.label))
		}
		if len(siteNodes[s]) == 0 {
			fmt.Fprintf(&b, "    %s_empty[%s]\n", siteID(s), quote(" "))
		}
		b.WriteString("  end\n")
	}
	for _, e := range edges {
		b.WriteString("  " + e + "\n")
	}
	for _, t := range tunnels {
		b.WriteString("  " + t + "\n")
	}
	return b.String(), true
}

// boxIn names the box a network hangs on: the site's router for "router", its firewall for none, else the box of that
// name, if the site has it.
func boxIn(boxes Table, site, on string) string {
	for _, r := range boxes.Rows {
		if r.Cells[0] != site {
			continue
		}
		if (on == "router" || on == "firewall") && r.Cells[2] == on || r.Cells[1] == on {
			return r.Cells[1]
		}
	}
	return ""
}

// siteID is the ID of the subgraph of a site: only letters and digits, so no text of the plan reaches Mermaid's syntax.
func siteID(site string) string {
	var b strings.Builder
	b.WriteString("site_")
	for _, r := range site {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "_%x", r)
		}
	}
	return b.String()
}

// quote writes a label in double quotes as Mermaid reads it: quotes and the characters Mermaid takes for syntax or
// entities as its entity codes, line breaks as spaces.
func quote(label string) string {
	r := strings.NewReplacer(`"`, "#quot;", "#", "#35;", "\n", " ", "\r", " ", "<", "#lt;", ">", "#gt;", "`", "#96;")
	return `"` + r.Replace(label) + `"`
}
