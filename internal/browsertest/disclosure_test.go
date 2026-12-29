//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// TestTheAuditorAndTheSelfDisclosureInTheTabRights: Anna, whom the gate makes an auditor and no administrator, reads in
// the Log of the tab Rights that she reads everything as an auditor, and her own sign-in with the role is there; the
// links of the self-disclosure give her export, which shows in the log as audit (T-44).
func TestTheAuditorAndTheSelfDisclosureInTheTabRights(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	gate, err := account.NewGate(account.GateConfig{AuditRole: "ops"})
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DevUI: true, DB: database, GateClient: gate}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.clickOn(`[data-act="view"][data-id="rights"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="log"]`, 1)
	section := `document.querySelector('[data-rights="log"]')`
	if !b.waitFor(`(` + section + `?.innerText || '').includes('as an auditor')`) {
		t.Fatalf("the auditor is told: %s", b.eval(section+`?.innerText`))
	}
	if !b.waitFor(`!!document.querySelector('[data-rights="log"] li[data-entry="audit role"][data-class="audit"]')`) {
		t.Errorf("the role of anna is in the log: %s", b.eval(section+`?.innerText`))
	}
	links := b.eval(`[...document.querySelectorAll('[data-rights="log"] [data-mine] a')].map(a => a.getAttribute('href')).join(' ')`)
	if links != "/api/log/mine?format=csv /api/log/mine?format=json" {
		t.Fatalf("the links of the self-disclosure: %q", links)
	}
	b.eval(`window.mine = null; fetch(document.querySelector('[data-rights="log"] [data-mine] a[href$="json"]').href).then(r => r.json()).then(j => { window.mine = j.account + ' ' + j.entries.some(e => e.action === 'audit role' && e.by === 'you'); }); ''`)
	if !b.waitFor(`window.mine !== null`) {
		t.Fatal("no export")
	}
	if got := b.eval(`window.mine`); got != "1007 true" {
		t.Errorf("the export of anna: %q", got)
	}
	b.clickOn(`[data-ract="reloadlog"]`, 1)
	if !b.waitFor(`(document.querySelector('[data-rights="log"] li[data-entry="log export"][data-class="audit"]')?.innerText || '').includes('self-disclosure export')`) {
		t.Errorf("the export is in the log: %s", b.eval(section+`?.innerText`))
	}
	b.shot("log-auditor")
}
