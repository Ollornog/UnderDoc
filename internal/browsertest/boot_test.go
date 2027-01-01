//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// TestTheRealAppNeverShowsTheMockup (B-66): whether the page is the app or the mockup of /dev/ui is what the server
// wrote into it, not whether the state could be fetched. Without the state the app says so and offers to try again, and
// shows nothing made up, also not after a key that redraws; /dev/ui stays the mockup.
func TestTheRealAppNeverShowsTheMockup(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	// The state fails as window.name says: a server error, no network, or the page of a sign-in instead of JSON.
	b.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `(() => { const f = window.fetch;
		window.fetch = async (u, o) => { if (String(u).startsWith('/api/state')) {
			if (window.name === '500') return new Response('', {status: 500});
			if (window.name === 'offline') throw new TypeError('Failed to fetch');
			if (window.name === 'signin') return new Response('<!doctype html>', {status: 200}); }
			return f(u, o); }; })()`}, nil)
	b.open(base + "/")
	b.ready("")
	for _, kind := range []string{"500", "offline", "signin"} {
		b.eval(`window.name = '` + kind + `'`)
		clean(t, "without the state: "+kind, b.open(base+"/"))
		if !b.waitFor(`!!document.querySelector('#root [role=alert] button')`) {
			t.Fatalf("%s: no error with a way to try again: %s", kind, b.eval(`document.getElementById('root').innerText.slice(0, 300)`))
		}
		b.press("/", "Slash", 191, 0)
		b.eval(`document.dispatchEvent(new KeyboardEvent('keydown', {key: '/', bubbles: true}))`)
		got := b.eval(`document.getElementById('root').innerText`)
		for _, made := range []string{"Operations", "Projects", "Demo", "AI"} {
			if strings.Contains(got, made) {
				t.Errorf("%s: the app shows %q of the mockup: %s", kind, made, got)
			}
		}
		if n := b.eval(`String(document.querySelectorAll('.workspace, [data-demo]').length)`); n != "0" {
			t.Errorf("%s: the app draws a workspace (%s)", kind, n)
		}
	}
	// Trying again loads the page anew, and with the state back the workspace opens.
	b.eval(`window.name = ''`)
	b.clickOn(`#root [role=alert] button`, 1)
	if !b.waitFor(`typeof S !== 'undefined' && S.booted && !!document.querySelector('.workspace [aria-label=Nav1]')`) {
		t.Fatalf("trying again: %s", b.eval(`document.getElementById('root').innerText.slice(0, 300)`))
	}
	b.eval(`window.name = '500'`)
	clean(t, "the mockup", b.open(base+"/dev/ui"))
	if !b.waitFor(`[...document.querySelectorAll('[aria-label=Nav2] [data-act="coll"]')].some(n => n.textContent.includes('Operations'))`) {
		t.Errorf("/dev/ui stays the mockup: %s", b.eval(`document.getElementById('root').innerText.slice(0, 300)`))
	}
}
