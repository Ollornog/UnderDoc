//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"fmt"
	"testing"
)

// The form of the workspace follows its width: below 48rem it is the phone's (C22's data-form="phone"), from 48rem on
// the desktop's. A phone turned on its side crosses that line (T-105, T-174).
const isPhoneForm = `!!document.querySelector('.workspace[data-form=phone]')`

// galleryOfFolder is how the gallery of web tools below a folder stands: its width, the columns of its cards and
// whether it reaches beyond the window.
const galleryOfFolder = `(() => {
	const s = document.querySelector('[data-tools]'), g = s && s.querySelector('.grid-cols-2');
	if (!g) return 'no gallery';
	const r = s.getBoundingClientRect();
	return getComputedStyle(g).gridTemplateColumns.split(' ').length + ' columns' + (r.left < -1 || r.right > innerWidth + 1 ? ', beyond the window' : '');
})()`

// TestTurningThePhone: a phone held upright shows the phone form, turned on its side the desktop's, turned back the
// phone's again. The document on screen stays the one it was, nothing of it is out of reach in either form, and the
// gallery of web tools below a folder follows: two columns upright, three turned.
func TestTurningThePhone(t *testing.T) {
	for _, size := range phoneSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b, base, _, _ := setupWithFiles(t)
			b.phone(size[0], size[1])
			b.open(base + "/")
			b.ready("")
			b.eval(`window.made = null; (async () => {
				const json = {'Content-Type': 'application/json'}, send = async (u, v) => (await fetch(u, {method: 'POST', headers: json, body: JSON.stringify(v)})).json();
				const state = await (await fetch('/api/state')).json();
				const folder = await send('/api/folders', {title: 'Tools', parent: state.collections[0].id});
				for (const name of ['one', 'two', 'three', 'four']) await send('/api/places/' + folder.id + '/tools', {name, title: 'A tool named ' + name, files: [{path: 'index.html', content: btoa('<p>' + name + '</p>')}]});
				window.made = folder.id;
			})()`)
			if !b.waitFor(`!!window.made`) {
				t.Fatal("the folder with its tools was not made")
			}
			b.open(base + "/o/" + b.eval(`window.made`))
			b.ready("Tools")
			if !b.waitFor(`document.querySelectorAll('[data-tools] [data-tool-start]').length === 4`) {
				t.Fatalf("the gallery: %s", b.eval(`document.querySelector('.workspace-main')?.innerText.slice(0, 300)`))
			}
			path := b.eval(`location.pathname`)
			turned := func(state string, width, height int, phone bool, gallery string) {
				t.Helper()
				b.phone(width, height)
				if !b.waitFor(fmt.Sprintf(`innerWidth === %d && %s === %t && !!document.querySelector('[data-tools] [data-tool-start]')`, width, isPhoneForm, phone)) {
					t.Fatalf("%s: at %d x %d the phone form is %s", state, width, height, b.eval(isPhoneForm))
				}
				if got := b.eval(`location.pathname + ' ' + document.querySelector('.workspace-main > header > h1, .workspace-main > section > header > h1')?.textContent`); got != path+" Tools" {
					t.Errorf("%s: the document on screen is %q, was %q", state, got, path+" Tools")
				}
				if got := b.eval(galleryOfFolder); got != gallery {
					t.Errorf("%s: the gallery has %q, want %q", state, got, gallery)
				}
				b.reach(state)
			}
			turned("upright", size[0], size[1], true, "2 columns")
			// The small phone stays below 48rem on its side and keeps the phone form; the common one crosses it.
			if side := size[1]; side < 768 {
				turned("on-its-side", side, size[0], true, "2 columns")
			} else {
				turned("on-its-side", side, size[0], false, "3 columns")
			}
			turned("upright-again", size[0], size[1], true, "2 columns")
			// The gallery is no part of the text of a folder, so it has no speech bubbles, which its cards would cut off.
			if got := b.eval(`document.querySelectorAll('[data-tools] [data-comment]').length`); got != "0" {
				t.Errorf("speech bubbles in the gallery of web tools: %s", got)
			}
		})
	}
}
