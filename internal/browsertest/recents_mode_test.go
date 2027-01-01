//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// TestRecentsOfTheInstance (T-225): with optin the profile offers to switch the list on, and only then is something
// kept; with off nav1 has no view, the profile says so, and nothing is sent. The administrator sees the setting.
func TestRecentsOfTheInstance(t *testing.T) {
	for mode, says := range map[db.RecentsMode]string{db.RecentsOptIn: "Opt-in", db.RecentsOff: "Off:"} {
		t.Run(string(mode), func(t *testing.T) {
			database, err := db.Open(context.Background(), pgtest.URL(t))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(database.Close)
			database.SetRecents(mode)
			b, base := setupWith(t, web.Options{DevUI: true, DB: database, GateClient: gateWithRole(t, "ops")}, nil)
			b.open(base + "/")
			b.ready("")
			desk := makeCollection(b, "Desk")
			made := makerIn(b, desk)
			first, second := made("/api/pages", "First"), made("/api/pages", "Second")
			visit := func(id, title string) {
				t.Helper()
				b.open(base + "/o/" + id)
				b.ready(title)
			}
			profile := `[aria-label=Nav1] [data-act="view"][data-id="profile"]`
			admin := func() {
				t.Helper()
				b.clickOn(`[data-act="sec"][data-id="mods"]`, 1)
				if !b.waitFor(`(document.querySelector('[data-recents-mode]')?.textContent || '').includes('` + says + `')`) {
					t.Fatalf("the administration says %q", b.eval(`document.querySelector('[data-recents-mode]')?.textContent || ''`))
				}
			}
			card := `document.querySelector('[data-viewed]')?.textContent || ''`
			sent := `performance.getEntriesByType('resource').filter(e => e.name.endsWith('/api/recent')).length`
			visit(first, "First")
			if mode == db.RecentsOff {
				if got := b.eval(`String(` + sent + `)`); got != "0" {
					t.Errorf("%s requests to /api/recent", got)
				}
				if got := b.eval(`String(!!document.querySelector('[aria-label=Nav1] [data-id="recent"]'))`); got != "false" {
					t.Error("nav1 still has the view")
				}
				b.clickOn(profile, 1)
				if !b.waitFor(`/keeps no list/.test(` + card + `) && !document.querySelector('[data-viewed-switch]')`) {
					t.Fatalf("the profile says %q", b.eval(card))
				}
				admin()
				return
			}
			b.clickOn(profile, 1)
			if !b.waitFor(`/Switch on/.test(`+card+`)`) || b.eval(`String(document.querySelector('[data-viewed-switch]').checked)`) != "false" {
				t.Fatalf("the profile offers %q", b.eval(card))
			}
			b.clickOn(`[data-viewed-switch]`, 1)
			if !b.waitFor(`(fetch('/api/recent').then(r => r.json()).then(a => { window.off = String(a.off); }), window.off === 'false')`) {
				t.Fatal("the server did not switch on")
			}
			visit(second, "Second")
			b.wantViewed("only what came after the switch", "Second")
			b.clickOn(profile, 1)
			admin()
		})
	}
}
