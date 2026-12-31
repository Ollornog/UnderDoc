// SPDX-License-Identifier: MIT

package web

import (
	"html"
	"io"
	"net/http"
	"slices"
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
	Name, Actual, Target, Change, Diagram, TooLarge, Missing, NotFound, NotRead, Base, BaseMissing, Same, Counts string
	Added, Removed, Changed, Views, Overview                                                                     string
	NoExport, ExportMissing, ExportNotRead, NoDevice, DeviceTwice                                                string
	Tables                                                                                                       map[string]string
}{
	Name:     "Network plan",
	Actual:   "Actual",
	Target:   "Target",
	Change:   "Change",
	Diagram:  "Diagram of the network plan",
	Views:    "Views of the network plan",
	Overview: "Overview",
	TooLarge: "The diagram has too many boxes and networks to be drawn; the tables show it all.",
	NoExport: "The %s plan names devices but no device export (device_export).",
	// A file the reader may not read is the same as one that is not there.
	ExportMissing: "The device export %q of the %s plan is not to be found beside it, or you may not read it.",
	ExportNotRead: "The device export %s of the %s plan cannot be read: %s",
	NoDevice:      "The device export %s holds no device %s.",
	DeviceTwice:   "The device export %s holds more than one device %s.",
	Missing:       "The file of the %s plan is not to be found, or you may not read it.",
	NotFound:      "The file %q of the %s plan was not found when this page was imported; choose the file in the fields of the page.",
	NotRead:       "The %s plan %s cannot be read: %s",
	Base:          "The target plan holds the changes on %s.",
	BaseMissing:   "The target plan holds changes on %s, which is not the actual plan of this page; it shows as written.",
	Same:          "Actual and target are the same.",
	Counts:        "Target against actual: %d added, %d removed, %d changed.",
	Added:         "+ added",
	Removed:       "− removed",
	Changed:       "~ changed",
	Tables: map[string]string{
		netplan.TableSites: "Sites", netplan.TableNets: "Networks", netplan.TableDevices: "Devices in the networks",
		netplan.TableBoxes: "Boxes", netplan.TableCables: "Cables", netplan.TableTunnels: "VPN tunnels",
		netplan.TableWANs: "WAN uplinks", netplan.TableForwards: "Port forwardings", netplan.TableAccesses: "Accesses",
	},
}

// autoNetPlan is the key of the section.
const autoNetPlan = "netplan"

// planFile is a plan read for the reader: the file it came from and the folder it lies in, or the sentence why there
// is none.
type planFile struct {
	id, name, parent string
	plan             *netplan.Plan
	note             string
}

// readPlan reads the plan a field names, for the reader of the request.
func (h *handler) readPlan(r *http.Request, source, which string, say func(string, ...any) string) planFile {
	which = say(which)
	if name, ok := strings.CutPrefix(source, "file:"); ok {
		return planFile{note: say(netPlanText.NotFound, name, which)}
	}
	missing := planFile{note: say(netPlanText.Missing, which)}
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
	out := planFile{id: f.ID, name: f.Title, parent: f.Parent}
	if f.Size > netplan.MaxSize {
		out.note = say(netPlanText.NotRead, which, f.Title, say("it is larger than %d KiB", netplan.MaxSize>>10))
		return out
	}
	data, ok := h.planData(r, f, netplan.MaxSize)
	if !ok {
		out.note = say(netPlanText.NotRead, which, f.Title, say("the file cannot be opened now"))
		return out
	}
	if out.plan, err = netplan.Parse(data); err != nil {
		out.note = say(netPlanText.NotRead, which, f.Title, planError(say, err))
	}
	return out
}

// planData reads the current version of a file the reader was found to see, at most limit bytes and one more.
func (h *handler) planData(r *http.Request, f db.FileInfo, limit int64) ([]byte, bool) {
	file, err := h.options.Store.Open(h.tenant(r), f.Blob)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	return data, err == nil
}

// deviceExport is the export a plan reads its devices from: nil where it names none or it could not be read.
type deviceExport struct {
	export   *netplan.Export
	id, name string
}

// readExport reads the device export a plan names, from beside its file, as far as the reader of the request may read
// it (T-78), with the note of what did not work.
func (h *handler) readExport(r *http.Request, p planFile, which string, say func(string, ...any) string) (deviceExport, string) {
	if p.plan == nil || p.plan.DeviceExport == "" {
		return deviceExport{}, ""
	}
	which = say(which)
	name := p.plan.DeviceExport
	missing := say(netPlanText.ExportMissing, name, which)
	user, _ := account.From(r.Context())
	// FilesIn holds only what the reader sees.
	beside, err := h.options.DB.FilesIn(r.Context(), p.parent, user.ID)
	if err != nil {
		return deviceExport{}, missing
	}
	var found []db.FileInfo
	for _, f := range beside {
		if f.Kind == "file" && f.Title == name {
			found = append(found, f)
		}
	}
	if len(found) != 1 {
		return deviceExport{}, missing
	}
	f := found[0]
	notRead := func(why string) (deviceExport, string) {
		return deviceExport{id: f.ID}, say(netPlanText.ExportNotRead, f.Title, which, why)
	}
	if f.Size > netplan.MaxExportSize {
		return notRead(say("it is larger than %d MiB", netplan.MaxExportSize>>20))
	}
	data, ok := h.planData(r, f, netplan.MaxExportSize)
	if !ok {
		return notRead(say("the file cannot be opened now"))
	}
	export, err := netplan.ParseExport(data)
	if err != nil {
		return notRead(planError(say, err))
	}
	return deviceExport{export: export, id: f.ID, name: f.Title}, ""
}

// deviceNotes says which devices a plan names that its export does not hold once.
func deviceNotes(p *netplan.Plan, from deviceExport, say func(string, ...any) string) []string {
	if p == nil || from.export == nil {
		return nil
	}
	var notes []string
	_, unknown, twice := netplan.Generate(p.Devices, from.export)
	if len(unknown) > 0 {
		notes = append(notes, say(netPlanText.NoDevice, from.name, strings.Join(unknown, ", ")))
	}
	if len(twice) > 0 {
		notes = append(notes, say(netPlanText.DeviceTwice, from.name, strings.Join(twice, ", ")))
	}
	return notes
}

// netPlan is the network plan of a page as its section shows it.
type netPlan struct {
	notes   []string
	tables  []netplan.Table
	compare bool
	files   []string
	// lang is the language of the notes and of the section as HTML; the Markdown of an agent is read with "en".
	lang string
}

// netPlanOf reads and compares the plans the fields of a page name; ok is false when the page names none.
func (h *handler) netPlanOf(r *http.Request, f db.Fields, lang string) (netPlan, bool) {
	if f.NetPlan == "" && f.NetPlanTarget == "" {
		return netPlan{}, false
	}
	out := netPlan{lang: lang}
	say := planSay(lang)
	var actual, target planFile
	if f.NetPlan != "" {
		actual = h.readPlan(r, f.NetPlan, "actual", say)
	}
	if f.NetPlanTarget != "" {
		target = h.readPlan(r, f.NetPlanTarget, "target", say)
	}
	for _, p := range []planFile{actual, target} {
		if p.note != "" {
			out.notes = append(out.notes, p.note)
		}
		if p.id != "" {
			out.files = append(out.files, p.id)
		}
	}
	based := false
	if target.plan != nil && target.plan.Base != "" {
		if based = actual.plan != nil && sameFile(target.plan.Base, actual.name); based {
			out.notes = append(out.notes, say(netPlanText.Base, actual.name))
		} else {
			out.notes = append(out.notes, say(netPlanText.BaseMissing, target.plan.Base))
		}
	}
	// The devices of the plans come from their exports; a target on a base may use the one of the actual plan.
	exports := map[string]deviceExport{}
	for _, p := range []struct {
		file  planFile
		which string
	}{{actual, "actual"}, {target, "target"}} {
		from, note := h.readExport(r, p.file, p.which, say)
		if note != "" {
			out.notes = append(out.notes, note)
		}
		if from.id != "" && !slices.Contains(out.files, from.id) {
			out.files = append(out.files, from.id)
		}
		exports[p.which] = from
	}
	for which, p := range map[string]planFile{"actual": actual, "target": target} {
		inherits := which == "target" && based && actual.plan.DeviceExport != ""
		if p.plan != nil && p.plan.DeviceExport == "" && len(p.plan.Devices) > 0 && !inherits {
			out.notes = append(out.notes, say(netPlanText.NoExport, say(which)))
		}
	}
	own := exports["target"]
	if own.export == nil && based && target.plan.DeviceExport == "" {
		own = exports["actual"]
	}
	out.notes = append(out.notes, deviceNotes(actual.plan, exports["actual"], say)...)
	for _, note := range deviceNotes(target.plan, own, say) {
		if !slices.Contains(out.notes, note) {
			out.notes = append(out.notes, note)
		}
	}
	var targetPlan *netplan.Plan
	actual.plan, targetPlan = netplan.Resolve(actual.plan, target.plan, exports["actual"].export, exports["target"].export, based)
	switch {
	case actual.plan != nil && targetPlan != nil:
		out.compare = true
		out.tables = netplan.Compare(actual.plan, targetPlan)
		if a, rm, c := netplan.Counts(out.tables); a+rm+c == 0 {
			out.notes = append(out.notes, say(netPlanText.Same))
		} else {
			out.notes = append(out.notes, say(netPlanText.Counts, a, rm, c))
		}
	case actual.plan != nil:
		out.tables = netplan.Tables(actual.plan)
	case targetPlan != nil:
		out.tables = netplan.Tables(targetPlan)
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

// netPlanHTML writes the section: what it says, then the views of the plan, every text escaped. A plan of one site has
// one view; one of several an overview of the sites and their tunnels and a view per site, one of them shown at a time
// (assets/app/diagrams.js).
func netPlanHTML(p netPlan) string {
	var b strings.Builder
	for _, note := range p.notes {
		b.WriteString(`<p class="text-sm text-muted-foreground" data-netnote>` + html.EscapeString(note) + `</p>`)
	}
	say := planSay(p.lang)
	sites := netplan.Sites(p.tables)
	if len(sites) < 2 {
		p.view(&b, "", p.tables)
		return b.String()
	}
	b.WriteString(`<div class="grid gap-4" data-netviews="` + html.EscapeString(strings.Join(p.files, " ")) + `"><div class="flex flex-wrap gap-2" role="group" aria-label="` +
		html.EscapeString(say(netPlanText.Views)) + `">`)
	for i, name := range append([]string{say(netPlanText.Overview)}, sites...) {
		variant, pressed := "outline", "false"
		if i == 0 {
			variant, pressed = "default", "true"
		}
		b.WriteString(`<button type="button" class="btn" data-size="sm" data-variant="` + variant + `" aria-pressed="` + pressed + `" data-netpick="` +
			strconv.Itoa(i) + `">` + html.EscapeString(name) + `</button>`)
	}
	b.WriteString(`</div><div class="grid gap-4" data-netpanel="0">`)
	p.view(&b, "", netplan.Overview(p.tables))
	b.WriteString(`</div>`)
	for i, site := range sites {
		b.WriteString(`<div class="grid gap-4" data-netpanel="` + strconv.Itoa(i+1) + `" hidden>`)
		p.view(&b, site, netplan.Only(p.tables, site))
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

// view writes one view: its diagram and its tables. The diagram is a figure the diagrams of the workspace draw in their
// sandboxed frame (T-3).
func (p netPlan) view(b *strings.Builder, site string, tables []netplan.Table) {
	if len(tables) == 0 {
		return
	}
	say := planSay(p.lang)
	if diagram, ok := netplan.DiagramMarked(tables, say("new"), say("removed")); ok {
		name := "network-plan"
		if site != "" {
			name += "-" + site
		}
		b.WriteString(`<figure data-mermaid data-netdiagram="` + html.EscapeString(name) + `" aria-label="` + html.EscapeString(say(netPlanText.Diagram)) +
			`"><pre class="code-block w-full"><code>` + html.EscapeString(diagram) + `</code></pre></figure>`)
	} else {
		b.WriteString(`<p class="text-sm text-muted-foreground" data-netnote>` + html.EscapeString(say(netPlanText.TooLarge)) + `</p>`)
	}
	for _, t := range tables {
		b.WriteString(`<figure data-nettable="` + t.Key + `"><figcaption class="font-semibold">` + html.EscapeString(say(netPlanText.Tables[t.Key])) + `</figcaption>`)
		b.WriteString(`<div class="table-container"><table class="table"><thead><tr>`)
		if p.compare {
			b.WriteString(`<th>` + html.EscapeString(say(netPlanText.Change)) + `</th>`)
		}
		for _, h := range t.Head {
			b.WriteString(`<th>` + html.EscapeString(say(h)) + `</th>`)
		}
		shown := func(i int, c string) string {
			if c == "yes" && i < len(t.Head) && planYes[t.Head[i]] {
				c = say(c)
			}
			return html.EscapeString(c)
		}
		b.WriteString(`</tr></thead><tbody>`)
		for _, row := range t.Rows {
			attr := ""
			if row.Change != "" {
				attr = ` data-change="` + row.Change + `"`
			}
			b.WriteString(`<tr` + attr + `>`)
			if p.compare {
				b.WriteString(`<td>` + html.EscapeString(say(changeWord(row.Change))) + `</td>`)
			}
			for i, c := range row.Cells {
				if row.Old != nil && row.Old[i] != c {
					b.WriteString(`<td><s>` + shown(i, row.Old[i]) + `</s> → ` + shown(i, c) + `</td>`)
					continue
				}
				b.WriteString(`<td>` + shown(i, c) + `</td>`)
			}
			b.WriteString(`</tr>`)
		}
		b.WriteString(`</tbody></table></div></figure>`)
	}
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
