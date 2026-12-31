// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
)

// Made-up firewalls, addresses from RFC 5737.
const webExport = `{"format": "underdoc-devices/1", "as_of": "2026-01-01", "devices": [
 {"name": "fw-north", "model": "M1", "interfaces": [{"name": "lan", "alias": "office", "ip": "192.0.2.1/24", "hosts": [{"hostname": "Hidden <printer>", "ip": "192.0.2.20"}]}],
  "vpn": [{"name": "north-south", "peer": "fw-south"}]},
 {"name": "fw-south", "model": "M2"}]}`

const webDevicePlan = "titel: Lab\ndevice_export: devices.json\ndevices: [fw-north, fw-south, fw-gone]\nstandorte:\n  - id: fw-south\n    name: South house\n"

// TestNetworkPlanOfADeviceExport (T-78): a plan names devices and the export beside it; each becomes a site, shown as an
// overview and a view of its own. The export is read with the rights of the reader of the page. Attack: bob, who reads
// the page and the plan but not the export, sees the same words as for an export that is not there and nothing of it,
// in the page and through MCP.
func TestNetworkPlanOfADeviceExport(t *testing.T) {
	s := withFiles(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	files := s.root(nil, "tenant")
	plan := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "ist.yaml", []byte(webDevicePlan), 1<<16)).ID
	export := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "devices.json", []byte(webExport), 1<<16)).ID
	page := dataPage(t, s, team.ID, "Netz", "Unser Netz.")
	if got := s.send(http.MethodPut, "/api/pages/"+page+"/fields", `{"netplan":"underdoc:`+plan+`"}`, sameSite); got.Code != http.StatusOK {
		t.Fatalf("set the field: %d %s", got.Code, got.Body)
	}
	section := func(headers map[string]string) string {
		for _, a := range decode[apiDocument](t, s.getWith("/api/doc/"+page, merged(headers))).Auto {
			if a.Key == autoNetPlan {
				return a.HTML
			}
		}
		return ""
	}
	read := func(agent map[string]string) string {
		got, _ := call(t, mcpSession(t, s.http, agent), "read", map[string]any{"pages": []string{page}, "automatic": true})
		return got
	}

	html := section(nil)
	for _, want := range []string{`data-netpick="0">Overview</button>`, `data-netpick="1">fw-north</button>`, `data-netpick="2">fw-south</button>`,
		`data-netpanel="2" hidden>`, `data-netdiagram="network-plan-fw-north"`, "South house", "Hidden &lt;printer&gt;", "north-south",
		"The device export devices.json holds no device fw-gone."} {
		if !strings.Contains(html, want) {
			t.Errorf("the section lacks %q:\n%s", want, html)
		}
	}
	if got := read(annasAgent); !strings.Contains(got, "Hidden <printer>") {
		t.Errorf("anna's agent reads the devices:\n%s", got)
	}
	// Bob reads it all while the export is shared.
	if html := section(plain); !strings.Contains(html, "Hidden &lt;printer&gt;") {
		t.Errorf("bob reads the shared export:\n%s", html)
	}

	if got := s.send(http.MethodPut, "/api/objects/"+export+"/inherit", `{"inherit":false}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("take the export from the others: %d %s", got.Code, got.Body)
	}
	// Breaking copies what held from above; the grant to everyone goes afterwards.
	if got := s.send(http.MethodPut, "/api/objects/"+export+"/grants", `{"kind":"tenant","role":""}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("take the grant back: %d %s", got.Code, got.Body)
	}
	const gone = `The device export &#34;devices.json&#34; of the actual plan is not to be found beside it, or you may not read it.`
	bobs := section(plain)
	if !strings.Contains(bobs, gone) {
		t.Errorf("bob is told the export is not there:\n%s", bobs)
	}
	agents := read(bobsAgent)
	for _, secret := range []string{"Hidden", "north-south", "office", "M1"} {
		if strings.Contains(bobs, secret) {
			t.Errorf("bob sees %q of the export:\n%s", secret, bobs)
		}
		if strings.Contains(agents, secret) {
			t.Errorf("bob's agent reads %q of the export:\n%s", secret, agents)
		}
	}
	if !strings.Contains(section(nil), "Hidden &lt;printer&gt;") {
		t.Error("anna still reads her export")
	}

	// An export that breaks the format says so to whoever reads it.
	s.put(nil, `"parent":"`+files.ID+`"`, "other.json", []byte(`{"format":"other/1"}`), 1<<16)
	broken := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "kaputt.yaml", []byte("device_export: other.json\ndevices: [a]\n"), 1<<16)).ID
	s.send(http.MethodPut, "/api/pages/"+page+"/fields", `{"netplan":"underdoc:`+broken+`"}`, sameSite)
	if html := section(nil); !strings.Contains(html, "The device export other.json of the actual plan cannot be read: its format is not") {
		t.Errorf("another format:\n%s", html)
	}
}
