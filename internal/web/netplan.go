// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/netplan"
)

// The network plan of a page (T-65, docs/network-plans.md): the fields netplan and netplan_target name YAML files of the
// files, the actual plan and the target; an automatic section shows them as tables and a Mermaid diagram, the target
// compared with the actual plan. Computed when the page shows, for its reader: a file the reader may not read is the
// same as one that is not there.

// netPlanText holds the words of the section, in one place for the translation (T-32).
var netPlanText = struct {
	Name, Actual, Target, Change, Diagram, TooLarge, Missing, NotFound, NotRead, Base, BaseMissing, FMG, Same, Counts string
	Added, Removed, Changed                                                                                           string
	Tables                                                                                                            map[string]string
}{
	Name:        "Network plan",
	Actual:      "Actual",
	Target:      "Target",
	Change:      "Change",
	Diagram:     "Diagram of the network plan",
	TooLarge:    "The plan has too many boxes and networks for a diagram; the tables show it all.",
	Missing:     "The file of the %s plan is not to be found, or you may not read it.",
	NotFound:    "The file %q of the %s plan was not found when this page was imported; choose the file in the fields of the page.",
	NotRead:     "The %s plan %s cannot be read: %s",
	Base:        "The target plan holds the changes on %s.",
	BaseMissing: "The target plan holds changes on %s, which is not the actual plan of this page; it shows as written.",
	FMG:         "Sites from FortiManager exports are not read: %s.",
	Same:        "Actual and target are the same.",
	Counts:      "Target against actual: %d added, %d removed, %d changed.",
	Added:       "+ added",
	Removed:     "− removed",
	Changed:     "~ changed",
	Tables: map[string]string{
		netplan.TableSites: "Sites", netplan.TableNets: "Networks", netplan.TableDevices: "Devices in the networks",
		netplan.TableBoxes: "Boxes", netplan.TableCables: "Cables", netplan.TableTunnels: "VPN tunnels",
		netplan.TableWANs: "WAN uplinks", netplan.TableForwards: "Port forwardings", netplan.TableAccesses: "Accesses",
	},
}

// autoNetPlan is the key of the section.
const autoNetPlan = "netplan"

// planFile is a plan read for the reader: the file it came from, or the sentence why there is none.
type planFile struct {
	id, name string
	plan     *netplan.Plan
	note     string
}

// readPlan reads the plan a field names, for the reader of the request.
func (h *handler) readPlan(r *http.Request, source, which string) planFile {
	if name, ok := strings.CutPrefix(source, "file:"); ok {
		return planFile{note: fmt.Sprintf(netPlanText.NotFound, name, which)}
	}
	missing := planFile{note: fmt.Sprintf(netPlanText.Missing, which)}
	ref, err := parseRef(source)
	if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" || h.options.DB == nil || h.options.Store == nil {
		return missing
	}
	ctx := r.Context()
	user, _ := account.From(ctx)
	f, err := h.options.DB.File(ctx, ref.Address.Object, user.ID)
	if err != nil {
		return missing
	}
	out := planFile{id: f.ID, name: f.Title}
	if f.Size > netplan.MaxSize {
		out.note = fmt.Sprintf(netPlanText.NotRead, which, f.Title, fmt.Sprintf("it is larger than %d KiB", netplan.MaxSize>>10))
		return out
	}
	file, err := h.options.Store.Open(h.tenant(r), f.Blob)
	if err != nil {
		out.note = fmt.Sprintf(netPlanText.NotRead, which, f.Title, "the file cannot be opened now")
		return out
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, netplan.MaxSize+1))
	if err != nil {
		out.note = fmt.Sprintf(netPlanText.NotRead, which, f.Title, "the file cannot be opened now")
		return out
	}
	if out.plan, err = netplan.Parse(data); err != nil {
		out.note = fmt.Sprintf(netPlanText.NotRead, which, f.Title, err.Error())
	}
	return out
}

// netPlan is the network plan of a page as its section shows it.
type netPlan struct {
	notes   []string
	tables  []netplan.Table
	diagram string
	drawn   bool
	compare bool
	files   []string
}

// netPlanOf reads and compares the plans the fields of a page name; ok is false when the page names none.
func (h *handler) netPlanOf(r *http.Request, f db.Fields) (netPlan, bool) {
	if f.NetPlan == "" && f.NetPlanTarget == "" {
		return netPlan{}, false
	}
	var out netPlan
	var actual, target planFile
	if f.NetPlan != "" {
		actual = h.readPlan(r, f.NetPlan, "actual")
	}
	if f.NetPlanTarget != "" {
		target = h.readPlan(r, f.NetPlanTarget, "target")
	}
	for _, p := range []planFile{actual, target} {
		if p.note != "" {
			out.notes = append(out.notes, p.note)
		}
		if p.id != "" {
			out.files = append(out.files, p.id)
		}
	}
	targetPlan := target.plan
	if targetPlan != nil && targetPlan.Base != "" {
		if actual.plan != nil && sameFile(targetPlan.Base, actual.name) {
			out.notes = append(out.notes, fmt.Sprintf(netPlanText.Base, actual.name))
			targetPlan = netplan.Merge(actual.plan, targetPlan)
		} else {
			out.notes = append(out.notes, fmt.Sprintf(netPlanText.BaseMissing, targetPlan.Base))
		}
	}
	switch {
	case actual.plan != nil && targetPlan != nil:
		out.compare = true
		out.tables = netplan.Compare(actual.plan, targetPlan)
		if a, rm, c := netplan.Counts(out.tables); a+rm+c == 0 {
			out.notes = append(out.notes, netPlanText.Same)
		} else {
			out.notes = append(out.notes, fmt.Sprintf(netPlanText.Counts, a, rm, c))
		}
	case actual.plan != nil:
		out.tables = netplan.Tables(actual.plan)
	case targetPlan != nil:
		out.tables = netplan.Tables(targetPlan)
	}
	var fmg []string
	for _, p := range []*netplan.Plan{actual.plan, target.plan} {
		if p != nil {
			fmg = append(fmg, p.FMG...)
		}
	}
	if len(fmg) > 0 {
		out.notes = append(out.notes, fmt.Sprintf(netPlanText.FMG, strings.Join(fmg, ", ")))
	}
	if len(out.tables) > 0 {
		out.diagram, out.drawn = netplan.Diagram(out.tables)
		if !out.drawn {
			out.notes = append(out.notes, netPlanText.TooLarge)
		}
	}
	return out, true
}

// sameFile tells whether the base a target plan names is the file of the actual plan: by its name, without a folder in
// front and without regard to case.
func sameFile(base, name string) bool {
	base = strings.TrimPrefix(strings.TrimSpace(base), "datei:")
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	return strings.EqualFold(base, strings.TrimSpace(name))
}

// changeWord says how a row compares, in words, never by colour alone.
func changeWord(change string) string {
	switch change {
	case netplan.Added:
		return netPlanText.Added
	case netplan.Removed:
		return netPlanText.Removed
	case netplan.Changed:
		return netPlanText.Changed
	}
	return ""
}

// netPlanHTML writes the section: what it says, the diagram, and the tables, every text escaped. The diagram is a
// figure the diagrams of the workspace draw in their sandboxed frame (T-3).
func netPlanHTML(p netPlan) string {
	var b strings.Builder
	for _, note := range p.notes {
		b.WriteString(`<p class="text-sm text-muted-foreground" data-netnote>` + html.EscapeString(note) + `</p>`)
	}
	if p.drawn {
		b.WriteString(`<figure data-mermaid data-netdiagram aria-label="` + html.EscapeString(netPlanText.Diagram) + `"><pre class="code-block w-full"><code>` +
			html.EscapeString(p.diagram) + `</code></pre></figure>`)
	}
	for _, t := range p.tables {
		b.WriteString(`<figure data-nettable="` + t.Key + `"><figcaption class="font-semibold">` + html.EscapeString(netPlanText.Tables[t.Key]) + `</figcaption>`)
		b.WriteString(`<div class="table-container"><table class="table"><thead><tr>`)
		if p.compare {
			b.WriteString(`<th>` + html.EscapeString(netPlanText.Change) + `</th>`)
		}
		for _, h := range t.Head {
			b.WriteString(`<th>` + html.EscapeString(h) + `</th>`)
		}
		b.WriteString(`</tr></thead><tbody>`)
		for _, row := range t.Rows {
			attr := ""
			if row.Change != "" {
				attr = ` data-change="` + row.Change + `"`
			}
			b.WriteString(`<tr` + attr + `>`)
			if p.compare {
				b.WriteString(`<td>` + html.EscapeString(changeWord(row.Change)) + `</td>`)
			}
			for i, c := range row.Cells {
				if row.Old != nil && row.Old[i] != c {
					b.WriteString(`<td><s>` + html.EscapeString(row.Old[i]) + `</s> → ` + html.EscapeString(c) + `</td>`)
					continue
				}
				b.WriteString(`<td>` + html.EscapeString(c) + `</td>`)
			}
			b.WriteString(`</tr>`)
		}
		b.WriteString(`</tbody></table></div></figure>`)
	}
	return b.String()
}

// netPlanMarkdown writes the section for an agent: what it says and each table, at most mcpMaxRows rows each, with the
// total.
func netPlanMarkdown(p netPlan) string {
	var b strings.Builder
	for _, note := range p.notes {
		b.WriteString("Note: " + note + "\n")
	}
	cell := func(s string) string { return strings.ReplaceAll(oneLine(s, 200), "|", `\|`) }
	for _, t := range p.tables {
		b.WriteString("\n" + netPlanText.Tables[t.Key] + "\n\n")
		head := t.Head
		if p.compare {
			head = append([]string{netPlanText.Change}, head...)
		}
		var hs, rule []string
		for _, h := range head {
			hs, rule = append(hs, cell(h)), append(rule, "---")
		}
		b.WriteString("| " + strings.Join(hs, " | ") + " |\n| " + strings.Join(rule, " | ") + " |\n")
		for i, row := range t.Rows {
			if i == mcpMaxRows {
				b.WriteString(strconv.Itoa(len(t.Rows)) + " rows in all.\n")
				break
			}
			var cells []string
			if p.compare {
				cells = append(cells, changeWord(row.Change))
			}
			for k, c := range row.Cells {
				if row.Old != nil && row.Old[k] != c {
					c = row.Old[k] + " → " + c
				}
				cells = append(cells, cell(c))
			}
			b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		}
	}
	return b.String()
}

// rows counts the rows of the tables of a plan.
func (p netPlan) rows() int {
	n := 0
	for _, t := range p.tables {
		n += len(t.Rows)
	}
	return n
}
