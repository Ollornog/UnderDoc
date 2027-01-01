// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
)

// Plans for the tests: made-up names, addresses from RFC 5737.
const (
	webActualPlan = "titel: Test\nstandorte:\n  - id: hq\n    name: Head <b>office</b>\n    firewall: {name: fw-hq}\n" +
		"    netze:\n      - {name: office, vlan: 10, ip: 192.0.2.0/24, gw: 192.0.2.1, geraete: [printer-1, {name: nas-1, ip: 192.0.2.20, hinweis: in the <i>cupboard</i>}]}\n      - {name: guests, ip: 198.51.100.0/24}\n" +
		"    physisch:\n      geraete: [{name: sw-hq, ports: 8}]\n      kabel: [{a: fw-hq, b: sw-hq, ports: lan1}]\n"
	webTargetPlan = "basis: ist.yaml\nstandorte:\n  - id: hq\n    netze:\n      - {name: office, gw: 192.0.2.2}\n      - {name: guests, entfaellt: true}\n" +
		"  - id: lab\n    name: Lab\n"
)

// TestNetworkPlan: the fields netplan and netplan_target name YAML files of the files; the page shows them as an
// automatic section, the target against the actual plan in words (added, removed, changed with the old value) and as
// a Mermaid diagram, every text escaped; MCP counts it and shows it with automatic. A plan that breaks the form says the
// line. Attack: bob, who may not read anna's file, sees nothing of it and the same words as for a file that is not
// there; bob may not set the fields of a page he only reads.
func TestNetworkPlan(t *testing.T) {
	s := withFiles(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	files := s.root(nil, "tenant")
	actual := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "ist.yaml", []byte(webActualPlan), 1<<16)).ID
	target := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "soll.yaml", []byte(webTargetPlan), 1<<16)).ID
	broken := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "kaputt.yaml", []byte("titel: x\nstandorte:\n  - id: a\n    farbe: rot\n"), 1<<16)).ID
	mine := s.root(nil, "user")
	secret := decode[finished](t, s.put(nil, `"parent":"`+mine.ID+`"`, "geheim.yaml", []byte("standorte:\n  - id: vault\n    name: Hidden vault\n"), 1<<16)).ID

	page := dataPage(t, s, team.ID, "Netz", "Unser Netz.")
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/fields", `{"netplan":"underdoc:`+actual+`","netplan_target":"/o/`+target+`","status":"aktiv"}`, sameSite); got.Code != http.StatusOK ||
		!strings.Contains(got.Body.String(), `"netplan_target":"underdoc:`+target+`"`) {
		t.Fatalf("set the fields: %d %s", got.Code, got.Body)
	}
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/fields", `{"netplan":"https://elsewhere.example/x.yaml"}`, sameSite); got.Code != http.StatusBadRequest {
		t.Errorf("a plan by no address: %d", got.Code)
	}
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/fields", `{"status":"`+strings.Repeat("x", 81)+`"}`, sameSite); got.Code != http.StatusBadRequest {
		t.Errorf("a status too long: %d", got.Code)
	}
	section := func(headers map[string]string, id string) (string, *apiDocument) {
		doc := decode[apiDocument](t, s.getWith("/api/doc/"+id, merged(headers)))
		for _, a := range doc.Auto {
			if a.Key == autoNetPlan {
				return a.HTML, &doc
			}
		}
		return "", &doc
	}
	html, doc := section(nil, page)
	for _, want := range []string{"<figure data-mermaid data-netdiagram", "flowchart LR", "Head &lt;b&gt;office&lt;/b&gt;", "The target plan holds the changes on ist.yaml.",
		"Target against actual: 1 added, 1 removed, 1 changed.", `<tr data-change="changed"><td>~ changed</td><td>hq</td><td>office</td><td>10</td><td>192.0.2.0/24</td><td><s>192.0.2.1</s> → 192.0.2.2</td>`,
		`<tr data-change="removed"><td>− removed</td><td>hq</td><td>guests</td>`, `<tr data-change="added"><td>+ added</td><td>lab</td><td>Lab</td>`,
		"<td>fw-hq</td><td>sw-hq</td><td>lan1</td>",
		// The note of a device shows in its row as the note of a network does (B-50).
		`<th>Device</th><th>Address</th><th>Note</th>`, "<td>nas-1</td><td>192.0.2.20</td><td>in the &lt;i&gt;cupboard&lt;/i&gt;</td>"} {
		if !strings.Contains(html, want) {
			t.Errorf("the section lacks %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<b>office") {
		t.Error("a name of the plan is not escaped")
	}
	if doc.Fields == nil || doc.Fields.Status != "aktiv" || doc.Fields.NetPlan != "underdoc:"+actual {
		t.Errorf("the fields of the page: %+v", doc.Fields)
	}

	// Through MCP: counted, and with automatic the tables.
	session := mcpSession(t, s.http, annasAgent)
	got, _ := call(t, session, "read", map[string]any{"pages": []string{page}})
	if !strings.Contains(got, "network plan (") {
		t.Errorf("read counts the plan:\n%s", got)
	}
	got, _ = call(t, session, "read", map[string]any{"pages": []string{page}, "automatic": true})
	if !strings.Contains(got, "### Network plan (automatic)") || !strings.Contains(got, "| ~ changed | hq | office | 10 | 192.0.2.0/24 | 192.0.2.1 → 192.0.2.2 |") ||
		!strings.Contains(got, "| hq | office | nas-1 | 192.0.2.20 | in the <i>cupboard</i> |") {
		t.Errorf("read with the plan:\n%s", got)
	}

	// A plan that breaks the form names the line; the actual plan alone shows without a comparison.
	one := dataPage(t, s, team.ID, "Kaputt", "Text.")
	s.send(http.MethodPut, "/api/pages/"+one+"/fields", `{"netplan":"underdoc:`+broken+`"}`, sameSite)
	if html, _ := section(nil, one); !strings.Contains(html, "The actual plan kaputt.yaml cannot be read: line 4: the key &#34;farbe&#34; is not part of the form") {
		t.Errorf("the broken plan:\n%s", html)
	}
	s.send(http.MethodPut, "/api/pages/"+one+"/fields", `{"netplan":"underdoc:`+actual+`"}`, sameSite)
	if html, _ := section(nil, one); strings.Contains(html, "data-change") || strings.Contains(html, "<th>Change</th>") || !strings.Contains(html, "<td>printer-1</td>") {
		t.Errorf("one plan alone:\n%s", html)
	}

	// Bob: anna's private plan and a plan that is not there read the same, and nothing of the file shows.
	spy := dataPage(t, s, team.ID, "Spion", "Text.")
	s.send(http.MethodPut, "/api/pages/"+spy+"/fields", `{"netplan":"underdoc:`+secret+`","netplan_target":"underdoc:zzzzzzzzzz"}`, sameSite)
	bobs, _ := section(plain, spy)
	if strings.Contains(bobs, "vault") || strings.Contains(bobs, "geheim") || strings.Count(bobs, "is not to be found, or you may not read it") != 2 {
		t.Errorf("bob sees anna's plan:\n%s", bobs)
	}
	if annas, _ := section(nil, spy); !strings.Contains(annas, "Hidden vault") {
		t.Errorf("anna reads her own plan:\n%s", annas)
	}
	if got, _ := call(t, mcpSession(t, s.http, bobsAgent), "read", map[string]any{"pages": []string{spy}, "automatic": true}); strings.Contains(got, "vault") {
		t.Errorf("bob's agent reads anna's plan:\n%s", got)
	}
	readOnly := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Lesen"}`, sameSite))
	s.send(http.MethodPut, "/api/objects/"+readOnly.ID+"/grants", `{"kind":"tenant","role":"read"}`, sameSite)
	read := dataPage(t, s, readOnly.ID, "Nur lesen", "Text.")
	if got := s.send(http.MethodPut, "/api/pages/"+read+"/fields", `{"status":"bob war hier"}`, merged2(sameSite, plain)); got.Code != http.StatusForbidden {
		t.Errorf("bob sets the fields of a page he only reads: %d", got.Code)
	}
	if got := s.send(http.MethodPut, "/api/pages/"+spy+"/fields", `{"status":"bob war hier"}`, merged2(sameSite, plain)); got.Code != http.StatusOK {
		t.Errorf("bob sets the fields of a page he may edit: %d", got.Code)
	}
	notes := decode[apiState](t, s.get("/api/state")).Collections[0]
	private := dataPage(t, s, notes.ID, "Privat", "Text.")
	if got := s.send(http.MethodPut, "/api/pages/"+private+"/fields", `{"status":"x"}`, merged2(sameSite, plain)); got.Code != http.StatusNotFound {
		t.Errorf("bob sets the fields of anna's private page: %d", got.Code)
	}

	// An agent sets the fields through set_front_matter.
	if got, _ := call(t, session, "set_front_matter", map[string]any{"page": one, "fields": map[string]any{"category": "netz", "plus": []string{"AB", "ab", "CD"}}}); !strings.Contains(got, "Set fields") {
		t.Errorf("set_front_matter with fields:\n%s", got)
	}
	if _, doc := section(nil, one); doc.Fields == nil || doc.Fields.Category != "netz" || doc.Fields.Plus.String() != "AB, CD" || doc.Fields.NetPlan != "" {
		t.Errorf("the fields an agent set: %+v", doc.Fields)
	}

	// Who does what (T-194): an agent sets owner, progress and a next step longer than a short field, and reads them back.
	step := "Ask: the #2 switch, " + strings.Repeat("then wait ", 20)
	if got, _ := call(t, session, "set_front_matter", map[string]any{"page": one, "fields": map[string]any{"owner": "CD", "progress": "half", "next_step": step}}); !strings.Contains(got, "Set fields") {
		t.Errorf("set_front_matter with who does what:\n%s", got)
	}
	if _, doc := section(nil, one); doc.Fields == nil || doc.Fields.Owner != "CD" || doc.Fields.Progress != "half" || doc.Fields.NextStep != strings.TrimSpace(step) {
		t.Errorf("who does what as an agent set it: %+v", doc.Fields)
	}
	if got, _ := call(t, session, "read", map[string]any{"pages": []string{one}}); !strings.Contains(got, "owner: CD") || !strings.Contains(got, "progress: half") ||
		!strings.Contains(got, "next_step: ") || !strings.Contains(got, "#2 switch, then wait") {
		t.Errorf("read shows who does what:\n%s", got)
	}
	if got, _ := call(t, session, "set_front_matter", map[string]any{"page": one, "fields": map[string]any{"next_step": strings.Repeat("x", 501)}}); strings.Contains(got, "Set fields") {
		t.Errorf("a next step of 501 characters:\n%s", got)
	}
}
