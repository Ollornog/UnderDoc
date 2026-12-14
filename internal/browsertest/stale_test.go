//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
	"time"
)

// B-15: the view shows C in Team while someone else (another tab, here a request beside the view) moves it into the
// folder Q. Sorting Team in the stale view sends a reordering of C in Team, which counted as a move back. The browser
// names where it saw each entry now: the server keeps C in Q, the view says so, and the other entries are sorted.
func TestAReorderFromAStaleViewIsNoMoveBack(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	c := b.eval(`[...document.querySelectorAll('[aria-label=Nav3] li > div')].map(n => [n.querySelector(':scope > button:not([data-toggle])')?.textContent.trim(), n.dataset.row])
		.filter(x => x[0] === 'C').map(x => D[x[1]] && D[x[1]].sid)[0] || ''`)
	if c == "" {
		t.Fatal("no row C")
	}
	// Someone else, beside this view: a folder Q in Team, and C moved into it.
	b.eval(`window.elsewhere = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const q = await (await fetch('/api/folders', {method: 'POST', headers: json, body: JSON.stringify({title: 'Q', parent: '` + team + `'})})).json();
		const r = await fetch('/api/objects/` + c + `/move', {method: 'POST', headers: json, body: JSON.stringify({parent: q.id})});
		window.elsewhere = r.ok ? q.id : 'failed ' + r.status;
	})()`)
	if !b.waitFor(`!!window.elsewhere`) {
		t.Fatal("the move beside the view did not answer")
	}
	q := b.eval(`window.elsewhere`)
	if len(q) != 10 {
		t.Fatalf("the move beside the view: %s", q)
	}
	b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
	b.clickOn(probe(b, `[data-cm-panel] button`, "Sort its children Z to A"), 1)
	b.settled()
	if !b.waitFor(`[...document.querySelectorAll('.toast, [role=status]')].some(n => /Someone moved it meanwhile/.test(n.textContent))`) {
		t.Error("the view does not say that C was moved meanwhile")
	}
	// The database keeps C in Q.
	b.eval(`window.whereC = null; fetch('/api/doc/` + c + `').then(r => r.json()).then(d => { window.whereC = d.place || '?'; })`)
	if !b.waitFor(`window.whereC !== null`) {
		t.Fatal("C could not be read")
	}
	if got := b.eval(`window.whereC`); !strings.HasSuffix(got, "Q") {
		t.Errorf("C lies in %q after sorting the stale view, not in Q", got)
	}
	// The same for a drop: the view, fresh again, shows B in Team; B goes into Q beside it, and B is dragged up before
	// A in the stale view.
	b.open(base + "/o/" + team)
	b.ready("Team")
	bID := b.eval(`[...document.querySelectorAll('[aria-label=Nav3] li > div')].map(n => [n.querySelector(':scope > button:not([data-toggle])')?.textContent.trim(), n.dataset.row])
		.filter(x => x[0] === 'B').map(x => D[x[1]] && D[x[1]].sid)[0] || ''`)
	b.eval(`window.elsewhere = null; fetch('/api/objects/` + bID + `/move', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({parent: '` + q + `'})})
		.then(r => { window.elsewhere = String(r.status); })`)
	if !b.waitFor(`!!window.elsewhere`) || b.eval(`window.elsewhere`) != "200" {
		t.Fatalf("moving B beside the view: %s", b.eval(`window.elsewhere`))
	}
	rb, ra := b.rect(rowNamed(b, "B")), b.rect(rowNamed(b, "A"))
	b.mouse("mouseMoved", rb.X, rb.Y, 0, 0)
	b.mouse("mousePressed", rb.X, rb.Y, 1, 0)
	y := ra.Top + (ra.Bottom-ra.Top)*0.1
	for step := 1; step <= 8; step++ {
		b.mouse("mouseMoved", rb.X, rb.Y+(y-rb.Y)*float64(step)/8, 0, 0)
	}
	time.Sleep(250 * time.Millisecond)
	b.mouse("mouseReleased", rb.X, y, 1, 0)
	b.settled()
	b.eval(`window.whereB = null; fetch('/api/doc/` + bID + `').then(r => r.json()).then(d => { window.whereB = d.place || '?'; })`)
	if !b.waitFor(`window.whereB !== null`) {
		t.Fatal("B could not be read")
	}
	if got := b.eval(`window.whereB`); !strings.HasSuffix(got, "Q") {
		t.Errorf("B lies in %q after a drop in the stale view, not in Q", got)
	}
	// N16: another 409 (a file open over Samba, try again) is not told as a move meanwhile: the view says what the server
	// says. The server is stood in for here, for every move.
	b.open(base + "/o/" + team)
	b.ready("Team")
	b.eval(`window.fetch = ((f) => function (u, o) { if (/\/move$/.test(String(u))) return Promise.resolve(new Response(JSON.stringify({error: 'someone changed the same at the same moment: nothing was changed, try again'}), {status: 409, headers: {'Content-Type': 'application/json'}})); return f.apply(this, arguments); })(window.fetch)`)
	b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
	b.clickOn(probe(b, `[data-cm-panel] button`, "Sort its children A to Z"), 1)
	if !b.waitFor(`[...document.querySelectorAll('.toast, [role=status]')].some(n => /try again/.test(n.textContent))`) {
		t.Errorf("a 409 that is no move meanwhile is not told as the server says: %s", b.eval(`[...document.querySelectorAll('.toast')].map(n => n.textContent).join(' | ')`))
	}
	// The move meanwhile is told by the code of the answer, not by its words (review of B-15 by the team server): other
	// words with the code are a move meanwhile all the same.
	if !b.waitFor(`!S.toast && !document.querySelector('.toast')`) {
		t.Fatalf("the toast does not go: %s", b.eval(`[...document.querySelectorAll('.toast')].map(n => n.textContent).join(' | ')`))
	}
	b.eval(`window.fetch = ((f) => function (u, o) { if (/\/move$/.test(String(u))) return Promise.resolve(new Response(JSON.stringify({error: 'jemand hat es verschoben', code: 'moved_elsewhere'}), {status: 409, headers: {'Content-Type': 'application/json'}})); return f.apply(this, arguments); })(window.fetch)`)
	b.rightClickOn(`[aria-label=Nav3] section > header[data-cdrop="` + team + `"] > a`)
	b.clickOn(probe(b, `[data-cm-panel] button`, "Sort its children A to Z"), 1)
	if !b.waitFor(`[...document.querySelectorAll('.toast, [role=status]')].some(n => /Someone moved it meanwhile/.test(n.textContent))`) {
		t.Errorf("a 409 with the code of a move meanwhile is not told as one: %s", b.eval(`[...document.querySelectorAll('.toast')].map(n => n.textContent).join(' | ')`))
	}
}
