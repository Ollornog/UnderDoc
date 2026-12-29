//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
)

// The inbox (T-97) with the mouse: anna's entry in nav1 counts the proposal of her agent in a reviewed space and the
// change of her agent on a page that is not reviewed; its sections list them, and an entry opens its page, where the
// proposal waits. Her agent in the browser has no inbox at all and reads none.
func TestTheInboxWithTheMouse(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	_, page := reviewedPage(b, "Restore", "This guide brings files back.", "1. Open the backup.")
	b.eval(`window.open2 = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Open team'});
		window.open2 = (await post('/api/pages', {title: 'Runbook', parent: team.id})).id;
	})()`)
	if !b.waitFor(`!!window.open2`) {
		t.Fatal("the page that is not reviewed")
	}
	runbook := b.eval(`window.open2`)
	b.agentProposes("PUT", "/api/pages/"+page+"/blocks/b2", `{"md":"1. Open the backup of last night."}`)
	b.asAgent()
	b.eval(`window.agentDone = null; fetch('/api/pages/` + runbook + `/blocks', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({md: 'Restart the switch.'})}).then(r => { window.agentDone = r.status; })`)
	if !b.waitFor(`window.agentDone === 201 || window.agentDone === 200`) {
		t.Fatalf("the agent writes to the runbook: %s", b.eval(`String(window.agentDone)`))
	}

	// The agent in the browser: no entry, and no read of /api/inbox.
	clean(t, "the workspace of the agent", b.open(base+"/"))
	b.ready("")
	inbox := `[aria-label=Nav1] [data-act="view"][data-id="inbox"]`
	if b.exists(inbox) {
		t.Errorf("an agent has an inbox: %s", b.eval(`document.querySelector('`+inbox+`')?.outerHTML`))
	}

	b.signIn(true)
	clean(t, "the workspace of anna", b.open(base+"/"))
	b.ready("")
	if !b.waitFor(`document.querySelector('` + inbox + ` [data-count]')?.textContent === '2'`) {
		t.Fatalf("anna's inbox counts what waits: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.innerText`))
	}
	b.clickOn(inbox, 1)
	nav2 := `document.querySelector('[aria-label=Nav2]')?.textContent || ''`
	if !b.waitFor(`/Proposals \(1\)/.test(` + nav2 + `) && /To check \(1\)/.test(` + nav2 + `) && /Notices \(0\/0\)/.test(` + nav2 + `)`) {
		t.Fatalf("the sections of the inbox: %s", b.eval(nav2))
	}
	b.shot("inbox")
	nav3 := `[aria-label=Nav3] button[data-act="modact"]`
	if !b.waitFor(`(document.querySelector('[aria-label=Nav3]')?.textContent || '').includes('Restore: proposed by Anna Berg')`) {
		t.Fatalf("the proposal in nav3: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.textContent`))
	}
	b.clickOn(probe(b, nav3, "Restore: proposed by Anna Berg"), 1)
	if !b.waitFor(`(document.querySelector('[data-ud-proposals]')?.textContent || '') === '✦ 1 proposal by an agent waits'`) {
		t.Fatalf("the entry opens the page with its proposal: %s", b.eval(`document.querySelector('.workspace-main')?.innerText.slice(0, 300)`))
	}
	// Checked on the page: the count follows at once, not after the next minute. The entry opened the page by its
	// address; the inbox has read its list there before the click.
	b.ready("Restore")
	b.watch()
	if !b.waitFor(`document.querySelector('` + inbox + ` [data-count]')?.textContent === '2'`) {
		t.Fatalf("the inbox on the page: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.innerText`))
	}
	b.settled()
	b.clickOn(`[data-ud-proposals]`, 1)
	if !b.waitFor(`document.querySelectorAll('#udproposals[open] [data-proposal]').length === 1`) {
		t.Fatalf("the proposal did not open: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	b.eval(`window.acceptedAt = Date.now(); 1`)
	b.clickOn(`#udproposals [data-prop-act="accept"]`, 1)
	if !b.waitFor(`document.querySelector('`+inbox+` [data-count]')?.textContent === '1'`) ||
		b.eval(`String(Date.now() - window.acceptedAt < 30000)`) != "true" {
		t.Fatalf("the count after Checked: %s", b.eval(`document.querySelector('`+inbox+`')?.textContent`))
	}
	clean(t, "the workspace again", b.open(base+"/"))
	b.ready("")
	b.clickOn(inbox, 1)
	b.clickOn(probe(b, `[aria-label=Nav2] [data-act="sec"]`, "To check (1)"), 1)
	if !b.waitFor(`(document.querySelector('[aria-label=Nav3]')?.textContent || '').includes('Runbook: changed by an agent for Anna Berg')`) {
		t.Fatalf("the change to check in nav3: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.textContent`))
	}
	b.clickOn(probe(b, nav3, "Runbook: changed by an agent for Anna Berg"), 1)
	if !b.waitFor(`(document.querySelector('.workspace-main')?.textContent || '').includes('Restart the switch.')`) {
		t.Fatalf("the entry opens the runbook: %s", b.eval(`document.querySelector('.workspace-main')?.innerText.slice(0, 300)`))
	}
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}
