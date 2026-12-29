//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strconv"
	"strings"
	"testing"
)

// reviewedPage makes a space with a page of human documentation, switches the space to reviewed and answers both IDs.
func reviewedPage(b *browser, title string, blocks ...string) (space, page string) {
	b.t.Helper()
	list, _ := jsonList(blocks)
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Reviewed ' + Math.random().toString(36).slice(2, 6)});
		const page = await post('/api/pages', {title: ` + strconv.Quote(title) + `, parent: team.id});
		let after = '';
		for (const md of ` + list + `) after = (await post('/api/pages/' + page.id + '/blocks', {md, after})).id;
		const r = await fetch('/api/objects/' + team.id + '/reviewed', {method: 'PUT', headers: json, body: JSON.stringify({reviewed: true})});
		window.made = r.status === 204 ? team.id + ' ' + page.id : 'failed ' + r.status;
	})()`)
	if !b.waitFor(`!!window.made`) || strings.HasPrefix(b.eval(`window.made`), "failed") {
		b.t.Fatalf("the reviewed space for the test was not made: %s", b.eval(`String(window.made)`))
	}
	ids := strings.Fields(b.eval(`window.made`))
	return ids[0], ids[1]
}

// agentProposes sends a change of anna's agent through the API, which waits as a proposal (202), and signs anna in again.
func (b *browser) agentProposes(method, path, body string) {
	b.t.Helper()
	b.asAgent()
	b.eval(`window.agentDone = null; fetch(` + jsQuote(path) + `, {method: ` + jsQuote(method) + `, headers: {'Content-Type': 'application/json'}, body: ` + jsQuote(body) + ` || undefined}).then(r => { window.agentDone = r.status; })`)
	if !b.waitFor(`window.agentDone === 202`) {
		b.t.Fatalf("the agent's change did not wait as a proposal: %s", b.eval(`String(window.agentDone)`))
	}
	b.signIn(true)
}

// In a reviewed space the change of an agent waits: the page shows its text as it was, its head says it is reviewed and
// that a proposal waits; the person opens the proposals as a diff and accepts one and takes another back (T-35). An agent
// sees the proposals but has nothing to accept them with; the space's settings switch the mode.
func TestProposalsInAReviewedSpace(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	space, page := reviewedPage(b, "Restore", "This guide brings files back.", "1. Open the backup.")
	b.agentProposes("PUT", "/api/pages/"+page+"/blocks/b2", `{"md":"1. Open the backup of last night."}`)
	b.agentProposes("DELETE", "/api/pages/"+page+"/blocks/b1", "")

	// The agent in the browser sees what waits, but accepts nothing.
	b.asAgent()
	b.open(base + "/o/" + page)
	b.ready("Restore")
	b.clickOn(`[data-ud-proposals]`, 1)
	if !b.waitFor(`document.querySelectorAll('#udproposals[open] [data-proposal]').length === 2`) || b.exists(`#udproposals [data-prop-act="accept"]`) {
		t.Errorf("an agent sees the proposals without Checked: %s", b.eval(`document.getElementById('udproposals')?.innerHTML.slice(0, 400)`))
	}
	b.signIn(true)
	b.open(base + "/o/" + page)
	b.ready("Restore")
	b.watch()
	if got := b.eval(`document.querySelector('[data-block="b2"]')?.textContent || ''`); !strings.Contains(got, "Open the backup.") || strings.Contains(got, "last night") {
		t.Errorf("the page shows its text as it was: %q", got)
	}
	if got := b.eval(`document.querySelector('[data-kind-head] [data-reviewed]')?.textContent || ''`); got != "☑ Reviewed" {
		t.Errorf("the head says the page is reviewed: %q", got)
	}
	if got := b.eval(`document.querySelector('[data-ud-proposals]')?.textContent || ''`); got != "✦ 2 proposals by agents wait" {
		t.Fatalf("the head says what waits: %q", got)
	}
	b.clickOn(`[data-ud-proposals]`, 1)
	if !b.waitFor(`document.querySelectorAll('#udproposals[open] [data-proposal]').length === 2`) {
		t.Fatalf("the proposals did not open: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	edit := `#udproposals [data-proposal][data-op="block"]:has(ins[data-diff="came"])`
	if got := b.eval(`[...document.querySelectorAll('` + edit + ` [data-diff]')].map(x => x.dataset.diff + ' ' + x.textContent).join(' | ')`); got != "went − 1. Open the backup. | came + 1. Open the backup of last night." {
		t.Errorf("the diff shows what goes and what comes: %q", got)
	}
	b.shot("reviewed-proposals")
	b.clickOn(edit+` [data-prop-act="accept"]`, 1)
	if !b.waitFor(`document.querySelectorAll('#udproposals [data-proposal]').length === 1 && /last night/.test(document.querySelector('[data-block="b2"]')?.textContent || '')`) {
		t.Fatalf("accepted, the text stands on the page and one proposal is left: %s | %s", b.eval(`document.getElementById('udproposals')?.innerText`), b.eval(`window.writes.join(', ')`))
	}
	b.clickOn(`#udproposals [data-proposal] [data-prop-act="drop"]`, 1)
	if !b.waitFor(`document.querySelectorAll('#udproposals [data-proposal]').length === 0 && !document.querySelector('[data-ud-proposals]')`) {
		t.Fatalf("taken back, nothing waits: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	if !b.exists(`[data-block="b1"]`) {
		t.Error("the deletion taken back leaves the block")
	}
	writes := b.eval(`window.writes.join(', ')`)
	if !strings.Contains(writes, "/accept") || !strings.Contains(writes, "/drop") {
		t.Errorf("both went to the server: %s", writes)
	}
	b.clickOn(`#udproposals [data-prop-act="close"]`, 1)

	// The settings of the space hold the switch; switched off, the page no longer says it is reviewed.
	b.open(base + "/o/" + space)
	b.ready("")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-reviewed-state="on"]') && !!document.querySelector('[data-setreviewed][data-on="false"]')`) {
		t.Fatalf("the settings of the space show the mode: %s", b.eval(`document.querySelector('aside[data-drawer]')?.innerText.slice(0, 600)`))
	}
	b.clickOn(`[data-setreviewed][data-on="false"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-reviewed-state="off"]') && !!document.querySelector('[data-setreviewed][data-on="true"]')`) {
		t.Fatalf("the switch turns it off: %s", b.eval(`document.querySelector('aside[data-drawer]')?.innerText.slice(0, 600)`))
	}
	b.open(base + "/o/" + page)
	b.ready("Restore")
	if b.exists(`[data-kind-head] [data-reviewed]`) {
		t.Error("off, the page is no longer reviewed")
	}
	b.clean("reviewed-proposals")
}
