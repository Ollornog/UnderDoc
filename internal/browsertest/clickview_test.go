//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// TestClickOnFailsOutOfView: a target below the fold, or cut off by a scrolling box, makes clickOn fail with a message
// that says so, instead of clicking into the void (T-145). clickOn fails with what clickPoint says.
func TestClickOnFailsOutOfView(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/")
	b.ready("")
	// The styles are set by script: the CSP of the workspace drops style attributes.
	b.eval(`(() => { const add = (parent, id, style) => { const e = document.createElement(id ? 'button' : 'div'); e.id = id; e.textContent = id; Object.assign(e.style, style); parent.append(e); return e; };
		const fixed = {position: 'fixed', left: '10px', zIndex: '99'};
		add(document.body, 'seen', {...fixed, top: '10px'});
		add(document.body, 'below', {...fixed, top: (innerHeight + 100) + 'px'});
		const box = add(document.body, '', {...fixed, top: '50px', height: '20px', overflow: 'auto'});
		add(box, '', {height: '100px'});
		add(box, 'cut', {}); })()`)
	if _, err := b.clickPoint("#seen"); err != nil {
		t.Errorf("in view: %v", err)
	}
	for target, want := range map[string]string{"#below": "outside the window", "#cut": "outside the scrolling box"} {
		if _, err := b.clickPoint(target); err == nil || !strings.Contains(err.Error(), "is out of view") || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", target, err)
		}
	}
}
