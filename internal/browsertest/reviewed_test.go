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

// A file an agent uploads into a reviewed folder of the view Files waits as a proposal (T-124): the inbox lists it as a
// new file, its entry opens the proposals of the folder, the person downloads the proposed bytes and accepts it, and the
// file is there, theirs.
func TestAProposedFileThroughTheInbox(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const roots = (await (await fetch('/api/files')).json()).roots;
		const root = roots.find(r => r.role === 'tenant') || roots[0];
		const r = await fetch('/api/objects/' + root.id + '/reviewed', {method: 'PUT', headers: json, body: JSON.stringify({reviewed: true})});
		window.made = r.status === 204 ? root.id : 'failed ' + r.status;
	})()`)
	if !b.waitFor(`!!window.made`) || strings.HasPrefix(b.eval(`window.made`), "failed") {
		t.Fatalf("the reviewed folder: %s", b.eval(`String(window.made)`))
	}
	root := b.eval(`window.made`)
	b.asAgent()
	b.eval(`window.agentDone = null; (async () => {
		const json = {'Content-Type': 'application/json'}, body = 'the minutes\n';
		const u = await (await fetch('/api/uploads', {method: 'POST', headers: json, body: JSON.stringify({parent: ` + jsQuote(root) + `, name: 'minutes.txt', size: body.length})})).json();
		await fetch('/api/uploads/' + u.id, {method: 'PATCH', headers: {'Upload-Offset': '0'}, body});
		const r = await fetch('/api/uploads/' + u.id + '/finish', {method: 'POST'});
		window.agentDone = r.status + ' ' + JSON.stringify(await r.json());
	})()`)
	if !b.waitFor(`!!window.agentDone`) || !strings.HasPrefix(b.eval(`window.agentDone`), "202 ") {
		t.Fatalf("the agent's upload did not wait: %s", b.eval(`String(window.agentDone)`))
	}
	b.signIn(true)
	clean(t, "the workspace of anna", b.open(base+"/"))
	b.ready("")
	inbox := `[aria-label=Nav1] [data-act="view"][data-id="inbox"]`
	if !b.waitFor(`document.querySelector('` + inbox + ` [data-count]')?.textContent === '1'`) {
		t.Fatalf("the inbox counts the proposed file: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.innerText`))
	}
	b.clickOn(inbox, 1)
	nav3 := `[aria-label=Nav3] button[data-act="modact"]`
	if !b.waitFor(`(document.querySelector('[aria-label=Nav3]')?.textContent || '').includes('New file in')`) {
		t.Fatalf("the proposal in nav3: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.textContent`))
	}
	b.clickOn(probe(b, nav3, "New file in Company, by Anna Berg"), 1)
	if !b.waitFor(`document.querySelectorAll('#udproposals[open] [data-proposal][data-op="file"] [data-proposal-file]').length === 1`) {
		t.Fatalf("the entry opens the proposal of the file: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	if got := b.eval(`document.querySelector('#udproposals [data-proposal-file]').textContent`); !strings.HasPrefix(got, "minutes.txt · 12 B") {
		t.Errorf("the proposal names the file: %q", got)
	}
	// The link gives the proposed bytes to whoever decides.
	b.eval(`window.bytes = null; fetch(document.querySelector('#udproposals [data-proposal] a[href*="/content"]').getAttribute('href')).then(async r => { window.bytes = r.status + ' ' + await r.text(); })`)
	if !b.waitFor(`!!window.bytes`) || b.eval(`window.bytes`) != "200 the minutes\n" {
		t.Errorf("the proposed bytes: %q", b.eval(`String(window.bytes)`))
	}
	b.shot("proposed-file")
	// Accepting reloads the workspace: the mark is gone once the new one stands.
	b.eval(`window.beforeAccept = 1`)
	b.clickOn(`#udproposals [data-prop-act="accept"]`, 1)
	if !b.waitFor(`window.beforeAccept === undefined`) {
		t.Fatalf("accepting did not reload: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	b.ready("")
	b.eval(`window.listed = null; fetch('/api/files/` + root + `/list').then(r => r.text()).then(t => { window.listed = t; })`)
	if !b.waitFor(`!!window.listed && window.listed.includes('minutes.txt')`) {
		t.Fatalf("the file is not made: %s", b.eval(`String(window.listed)`))
	}
	if !b.waitFor(`!document.querySelector('` + inbox + ` [data-count]') || document.querySelector('` + inbox + ` [data-count]').textContent === '0'`) {
		t.Errorf("the inbox after the accept: %s", b.eval(`document.querySelector('`+inbox+`')?.textContent`))
	}
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}

// A block an agent moves out of a reviewed page into another page waits as a proposal of the page it leaves (T-124): the
// panel says where it goes and shows the text it takes as going; the person accepts it, and the block stands on the other
// page.
func TestAProposedBlockMove(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	_, page := reviewedPage(b, "Restore", "This guide brings files back.", "1. Open the backup.")
	b.eval(`window.loose = null; (async () => {
		const json = {'Content-Type': 'application/json'}, post = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
		const team = await post('/api/collections', {title: 'Free ' + Math.random().toString(36).slice(2, 6)});
		window.loose = (await post('/api/pages', {title: 'Loose', parent: team.id})).id;
	})()`)
	if !b.waitFor(`!!window.loose`) {
		t.Fatal("the free page was not made")
	}
	loose := b.eval(`window.loose`)
	b.agentProposes("POST", "/api/pages/"+page+"/blocks/b2/move", `{"page":"`+loose+`"}`)
	b.open(base + "/o/" + page)
	b.ready("Restore")
	if got := b.eval(`document.querySelector('[data-ud-proposals]')?.textContent || ''`); got != "✦ 1 proposal by an agent waits" {
		t.Fatalf("the head says what waits: %q", got)
	}
	b.clickOn(`[data-ud-proposals]`, 1)
	moved := `#udproposals[open] [data-proposal][data-op="blockmove"]`
	if !b.waitFor(`!!document.querySelector('` + moved + ` [data-proposal-to]')`) {
		t.Fatalf("the proposal of the move did not open: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	if got := b.eval(`document.querySelector('` + moved + ` [data-proposal-to]').textContent`); got != "Moves it to Loose." {
		t.Errorf("the proposal says where the block goes: %q", got)
	}
	if got := b.eval(`[...document.querySelectorAll('` + moved + ` [data-diff]')].map(x => x.dataset.diff + ' ' + x.textContent).join(' | ')`); got != "went − 1. Open the backup." {
		t.Errorf("the proposal shows the text it takes: %q", got)
	}
	b.shot("proposed-block-move")
	b.clickOn(moved+` [data-prop-act="accept"]`, 1)
	if !b.waitFor(`!document.querySelector('[data-block="b2"]')`) {
		t.Fatalf("accepted, the block left the page: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	b.eval(`window.there = null; fetch('/api/doc/` + loose + `').then(r => r.json()).then(d => { window.there = (d.blocks || []).map(x => x.id + ' ' + x.md).join('|'); })`)
	if !b.waitFor(`window.there !== null`) || !strings.Contains(b.eval(`window.there`), "1. Open the backup.") {
		t.Fatalf("the block is not on the other page: %s", b.eval(`String(window.there)`))
	}
	// Moved back into the guide, it waits as a proposal of the free page, which shows it in its head as well.
	block, _, _ := strings.Cut(b.eval(`window.there.split('|').find(x => x.includes('Open the backup'))`), " ")
	b.agentProposes("POST", "/api/pages/"+loose+"/blocks/"+block+"/move", `{"page":"`+page+`"}`)
	b.open(base + "/o/" + loose)
	b.ready("Loose")
	if got := b.eval(`document.querySelector('[data-ud-proposals]')?.textContent || ''`); got != "✦ 1 proposal by an agent waits" {
		t.Fatalf("the free page says what waits: %q", got)
	}
	b.clickOn(`[data-ud-proposals]`, 1)
	if !b.waitFor(`!!document.querySelector('` + moved + ` [data-proposal-to]')`) {
		t.Fatalf("the proposal on the free page did not open: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	if got := b.eval(`document.querySelector('` + moved + ` [data-proposal-to]').textContent`); got != "Moves it to Restore." {
		t.Errorf("the proposal says where the block goes: %q", got)
	}
	b.clickOn(moved+` [data-prop-act="accept"]`, 1)
	if !b.waitFor(`!document.querySelector('[data-block="` + block + `"]')`) {
		t.Fatalf("accepted, the block left the free page: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	b.clean("proposed-block-move")
}

// A page anna's agent brings back from the trash into a reviewed space waits as a proposal of the space (T-124): the
// inbox lists it, its entry opens the proposal, which names what comes back, and accepting brings it back.
func TestAProposedRestoreThroughTheInbox(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	space, _ := reviewedPage(b, "Restore", "This guide brings files back.")
	b.eval(`window.gone = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const page = await (await fetch('/api/pages', {method: 'POST', headers: json, body: JSON.stringify({title: 'Old guide', parent: ` + jsQuote(space) + `, kind: 'tutorial'})})).json();
		const r = await fetch('/api/objects/' + page.id, {method: 'DELETE'});
		const title = (await (await fetch('/api/doc/' + ` + jsQuote(space) + `)).json()).n;
		window.gone = r.ok ? page.id + ' ' + title : 'failed ' + r.status;
	})()`)
	if !b.waitFor(`!!window.gone`) || strings.HasPrefix(b.eval(`window.gone`), "failed") {
		t.Fatalf("the page in the trash: %s", b.eval(`String(window.gone)`))
	}
	gone, title, _ := strings.Cut(b.eval(`window.gone`), " ")
	b.agentProposes("POST", "/api/trash/"+gone+"/restore", "")
	clean(t, "the workspace of anna", b.open(base+"/"))
	b.ready("")
	inbox := `[aria-label=Nav1] [data-act="view"][data-id="inbox"]`
	if !b.waitFor(`document.querySelector('` + inbox + ` [data-count]')?.textContent === '1'`) {
		t.Fatalf("the inbox counts the restore: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.innerText`))
	}
	b.clickOn(inbox, 1)
	nav3 := `[aria-label=Nav3] button[data-act="modact"]`
	if !b.waitFor(`(document.querySelector('[aria-label=Nav3]')?.textContent || '').includes('Back from the trash')`) {
		t.Fatalf("the proposal in nav3: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.textContent`))
	}
	b.clickOn(probe(b, nav3, "Back from the trash into "+title+", by Anna Berg"), 1)
	restore := `#udproposals[open] [data-proposal][data-op="restore"] [data-proposal-restore]`
	if !b.waitFor(`!!document.querySelector('` + restore + `')`) {
		t.Fatalf("the entry opens the proposal: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	if got := b.eval(`document.querySelector('` + restore + `').textContent`); got != "Brings back Old guide into "+title+"." {
		t.Errorf("the proposal names what comes back: %q", got)
	}
	b.shot("proposed-restore")
	b.eval(`window.beforeAccept = 1`)
	b.clickOn(`#udproposals [data-prop-act="accept"]`, 1)
	if !b.waitFor(`window.beforeAccept === undefined`) {
		t.Fatalf("accepting did not reload: %s", b.eval(`document.getElementById('udproposals')?.innerText`))
	}
	b.ready("")
	b.eval(`window.back = null; fetch('/api/doc/` + gone + `').then(r => { window.back = r.status; })`)
	if !b.waitFor(`window.back !== null`) || b.eval(`String(window.back)`) != "200" {
		t.Errorf("the page is not back: %s", b.eval(`String(window.back)`))
	}
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}
