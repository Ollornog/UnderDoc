//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"fmt"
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
