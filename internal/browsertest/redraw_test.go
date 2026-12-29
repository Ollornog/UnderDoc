//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"fmt"
	"strings"
	"testing"
)

// nextTurn reads an expression in the next turn of the page's timers (setTimeout 0), after what the last event put there.
func (b *browser) nextTurn(expression string) string {
	b.t.Helper()
	var result struct{ Result struct{ Value any } }
	b.call("Runtime.evaluate", map[string]any{"expression": `new Promise((done) => setTimeout(() => done(String(` + expression + `)), 0))`,
		"awaitPromise": true, "returnByValue": true}, &result)
	return fmt.Sprint(result.Result.Value)
}

// A redraw of the workspace replaces its elements. One that falls between the press and the release of the mouse took
// the pressed button away, and the browser sent no click: it sends one only where press and release met the same
// element (B-9). The test forces such a redraw from the background (as an answer of the server or a timer would ask for
// it) between the two, and the click still opens the page; the redraw is not lost but drawn after the click.
func TestABackgroundRedrawKeepsTheClick(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	entry := probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "plain")
	r := b.rect(entry)
	b.mouse("mouseMoved", r.X, r.Y, 0, 0)
	b.mouse("mousePressed", r.X, r.Y, 1, 0)
	// From the background: no event of the pointer is being handled while it draws.
	b.eval(`S.toast = 'Drawn in the background'; render(); 'drawn'`)
	b.mouse("mouseReleased", r.X, r.Y, 1, 0)
	// Right after the click, not only after the wait for a release without one: read in the next turn of the page.
	if got := b.nextTurn(`document.querySelector('.workspace > .toaster')?.textContent.trim() || 'none'`); got != "Drawn in the background" {
		t.Errorf("the redraw asked for while the button was held was not drawn right after the click: %q", got)
	}
	b.ready("plain")
	// Without a press a redraw from the background draws at once.
	if got := b.eval(`S.toast = 'At once'; render(); document.querySelector('.workspace > .toaster')?.textContent.trim()`); got != "At once" {
		t.Errorf("a redraw without a press waited: %q", got)
	}
}

// A click that draws nothing itself (into a field, which takes it on its own) still gets the redraw it held back, and a
// drag keeps drawing while the button is held: the pointer asks for those redraws itself.
func TestARedrawHeldBackByAPressComes(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	r := b.rect(`#search`)
	b.mouse("mouseMoved", r.X, r.Y, 0, 0)
	b.mouse("mousePressed", r.X, r.Y, 1, 0)
	b.eval(`S.toast = 'Held back'; render(); 'drawn'`)
	if got := b.eval(`document.querySelector('.workspace > .toaster')?.textContent.trim() || 'none'`); got != "none" {
		t.Errorf("a redraw from the background drew while the button was held: %q", got)
	}
	b.mouse("mouseReleased", r.X, r.Y, 1, 0)
	if !b.waitFor(`document.querySelector('.workspace > .toaster')?.textContent.trim() === 'Held back'`) {
		t.Error("the redraw held back by a press never came")
	}
	// The grip of nav1 takes its steps while it is dragged: each step is a redraw the pointer asks for.
	grip := `#root > .workspace > .workspace-nav[data-level="1"] > [data-grip]`
	step := `document.querySelector('#root > .workspace > .workspace-nav[data-level="1"]').dataset.step`
	was := b.eval(step)
	g := b.rect(grip)
	b.mouse("mouseMoved", g.X, g.Y, 0, 0)
	b.mouse("mousePressed", g.X, g.Y, 1, 0)
	b.mouse("mouseMoved", g.X+60, g.Y, 0, 0)
	b.mouse("mouseMoved", g.X+120, g.Y, 0, 0)
	if got := b.eval(step); got == was {
		t.Errorf("the grip took no step while it was dragged: %s", got)
	}
	b.mouse("mouseReleased", g.X+120, g.Y, 1, 0)
}

// The hold of a redraw ends with the click, not with the timer that draws what was held back: an answer of the server
// right after a click draws at once (follow-up of B-9). A redraw a key asks for draws at once even while a button is
// held: Escape puts a dragged entry back (TestDragOpensAGapAndNests) and ends a selection right after a click with
// Shift (TestSelectSeveralAndMove); both waited for the timer, which can come late. The events are sent in the page and
// the redraw is asked for in the same task, before any timer can run.
func TestARedrawAfterTheClickOrByAKeyDrawsAtOnce(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	got := b.eval(`(() => {
		const el = document.getElementById('search'), at = {bubbles: true, cancelable: true, isPrimary: true, pointerId: 1, button: 0};
		el.dispatchEvent(new PointerEvent('pointerdown', {...at, buttons: 1}));
		el.dispatchEvent(new PointerEvent('pointerup', at));
		el.dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true, detail: 1}));
		S.toast = 'Drawn after the click'; render();
		return document.querySelector('.workspace > .toaster')?.textContent.trim() || 'none';
	})()`)
	if got != "Drawn after the click" {
		t.Errorf("a redraw right after the click waited for the timer: %q", got)
	}
	// A click from a key or a script (no count of clicks) ends no hold: the button may still be held.
	got = b.eval(`(() => {
		const el = document.getElementById('search'), at = {bubbles: true, cancelable: true, isPrimary: true, pointerId: 1, button: 0};
		el.dispatchEvent(new PointerEvent('pointerdown', {...at, buttons: 1}));
		el.dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true, detail: 0}));
		S.toast = 'Held while pressed'; render();
		const now = document.querySelector('.workspace > .toaster')?.textContent.trim() || 'none';
		el.dispatchEvent(new PointerEvent('pointerup', at));
		return now;
	})()`)
	if got == "Held while pressed" {
		t.Errorf("a click without a count ended the hold of a pressed button")
	}
	if !b.waitFor(`document.querySelector('.workspace > .toaster')?.textContent.trim() === 'Held while pressed'`) {
		t.Error("the redraw held back while pressed never came")
	}
	// A key pressed while the button is held asks for its redraw itself.
	got = b.eval(`(() => {
		const el = document.getElementById('search'), at = {bubbles: true, cancelable: true, isPrimary: true, pointerId: 1, button: 0};
		const key = () => { S.toast = 'Drawn by a key'; render(); };
		el.dispatchEvent(new PointerEvent('pointerdown', {...at, buttons: 1}));
		addEventListener('keydown', key);
		document.body.dispatchEvent(new KeyboardEvent('keydown', {bubbles: true, key: 'Escape'}));
		removeEventListener('keydown', key);
		const now = document.querySelector('.workspace > .toaster')?.textContent.trim() || 'none';
		el.dispatchEvent(new PointerEvent('pointerup', at));
		return now;
	})()`)
	if got != "Drawn by a key" {
		t.Errorf("a redraw a key asked for while the button was held waited: %q", got)
	}
}

// The drawer of the settings scrolls on its own. A redraw from the background (an answer of the server, a toast) drew it
// anew at its top, and the field the reader was about to click moved away under the pointer: the click went elsewhere
// and what was typed got lost (TestNetworkPlanSection under load, 2026-12-29). A redraw keeps where the drawer stood.
func TestARedrawKeepsTheDrawerWhereItStood(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 1280, "height": 600, "deviceScaleFactor": 1, "mobile": false}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	page := makePage(b, "Scrolled", "Some text.")
	b.open(base + "/o/" + page)
	b.ready("Scrolled")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	drawer := `document.querySelector('[data-win="0"] aside[data-drawer]')`
	if !b.waitFor(`!!document.querySelector('[data-win="0"] aside[data-drawer] [data-fieldin="status"]')`) {
		t.Fatal("the settings with the fields did not open")
	}
	if got := b.eval(`String(` + drawer + `.scrollHeight - ` + drawer + `.clientHeight > 100)`); got != "true" {
		t.Fatalf("the drawer does not scroll, so the test proves nothing: %s", b.eval(drawer+`.scrollHeight + ' ' + `+drawer+`.clientHeight`))
	}
	b.reachFor(`[data-fieldin="status"]`)
	where := `Math.round(` + drawer + `.scrollTop) + ' ' + Math.round(document.querySelector('[data-fieldin="status"]').getBoundingClientRect().top)`
	before := b.eval(where)
	if strings.HasPrefix(before, "0 ") {
		t.Fatalf("reaching the field did not scroll the drawer: %s", before)
	}
	b.eval(`S.toast = 'Drawn in the background'; render(); 1`)
	if got := b.eval(where); got != before {
		t.Errorf("a redraw moved the drawer: before %s, after %s", before, got)
	}
	// The field is still under the pointer: clicking where it was and typing fills it.
	b.typeInto(`[data-fieldin="status"]`, "active")
	if got := b.eval(`document.querySelector('[data-fieldin="status"]').value`); got != "active" {
		t.Errorf("what was typed: %q", got)
	}
}
