//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// TestTheAuditorAsksForTheNamesInTheTabRights: Anna, an auditor, reads an entry of Bob under his pseudonym in the Log of
// the tab Rights, asks for a release by it and finds no button to release it herself; once a second person released
// it, she reads Bob by name (T-133).
func TestTheAuditorAsksForTheNamesInTheTabRights(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	gate, err := account.NewGate(account.GateConfig{Mode: account.GateHeader, AuditRole: "ops"})
	if err != nil {
		t.Fatal(err)
	}
	main := tenant.With(context.Background(), tenant.Main)
	if err := database.SeeAccount(main, account.User{ID: "1002", Login: "bob", Name: "Bob"}); err != nil {
		t.Fatal(err)
	}
	if err := database.Log(main, "1002", db.LogGrant, "", "a grant of bob"); err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DevUI: true, DB: database, GateClient: gate}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.clickOn(`[data-act="view"][data-id="rights"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="log"]`, 1)
	section := `document.querySelector('[data-rights="log"]')`
	entry := `[...document.querySelectorAll('[data-rights="log"] li[data-entry="grant"]')].find(li => li.innerText.includes('a grant of'))`
	if !b.waitFor(`!!(` + entry + `)?.querySelector('[data-pseudonym]')`) {
		t.Fatalf("bob under a pseudonym: %s", b.eval(section+`?.innerText`))
	}
	pseudonym := b.eval(`(` + entry + `).querySelector('[data-pseudonym]').textContent`)
	if !strings.HasPrefix(pseudonym, "p-") || strings.Contains(b.eval(`(`+entry+`).innerText`), "Bob") {
		t.Fatalf("the entry of bob: %q, %q", pseudonym, b.eval(`(`+entry+`).innerText`))
	}
	form := `document.querySelector('[data-rights="log"] form[data-rform="logask"]')`
	if !b.waitFor(`!!` + form) {
		t.Fatalf("no form to ask: %s", b.eval(section+`?.innerText`))
	}
	// The time span is the scope of the release: a redraw keeps what was typed, never puts back the default.
	b.eval(`(` + form + `).elements.since.value = '2026-01-02T03:04'`)
	b.clickOn(`[data-ract="reloadlog"]`, 1)
	if !b.waitFor(`!!(` + entry + `)`) {
		t.Fatalf("the log after the reload: %s", b.eval(section+`?.innerText`))
	}
	if got := b.eval(`(` + form + `)?.elements.since.value`); got != "2026-01-02T03:04" {
		t.Errorf("the time span after a redraw: %q", got)
	}
	b.eval(`(() => { const f = ` + form + `; f.elements.reason.value = 'a complaint, case 7'; f.elements.pseudonym.value = '` + pseudonym + `'; f.requestSubmit(); })()`)
	if !b.waitFor(`!!document.querySelector('[data-rights="log"] [data-release][data-state="asked"]')`) {
		t.Fatalf("the release asked: %s", b.eval(section+`?.innerText`))
	}
	if b.exists(`[data-rights="log"] [data-ract="logrelease"][data-what="release"]`) {
		t.Error("anna may release what she asked")
	}
	id, err := strconv.ParseInt(b.eval(`document.querySelector('[data-rights="log"] [data-release]').dataset.release`), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.DecideLogRelease(main, db.Actor{ID: "1099", Admin: true}, id, true); err != nil {
		t.Fatal(err)
	}
	b.clickOn(`[data-ract="reloadlog"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-rights="log"] [data-release][data-state="released"]')`) {
		t.Errorf("the release released: %s", b.eval(section+`?.innerText`))
	}
	if !b.waitFor(`(() => { const li = ` + entry + `; return !!li && li.innerText.includes('Bob') && !li.querySelector('[data-pseudonym]'); })()`) {
		t.Errorf("bob by name after the release: %s", b.eval(`(`+entry+`)?.outerHTML`))
	}
	b.shot("log-release")
}
