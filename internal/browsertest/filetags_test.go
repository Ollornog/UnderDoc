//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"
	"time"
)

// The window of a file shows its tags and sets them (T-101): a tag typed there is kept in the database, still there after
// a reload, and the x beside it takes it off again.
func TestTagsInTheWindowOfAFile(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "offer.txt", []byte("an offer\n")))
	if !b.waitFor(fileRows + ` === 'offer.txt'`) {
		t.Fatalf("the upload is not listed: %q", b.eval(fileRows))
	}
	b.filesSettled()
	id := b.eval(`document.querySelector('[aria-label=Nav3] [data-act="fopen"]').dataset.id`)
	b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, "offer.txt"), 1)
	b.ready("offer.txt")
	input := `article.typeset [data-file-tags] [data-addtag]`
	shown := `[...document.querySelectorAll('article.typeset [data-file-tags] [data-act="tagsearch"]')].map(n => n.textContent.trim()).join(' ')`
	if !b.waitFor(`!!document.querySelector('` + input + `')`) {
		t.Fatalf("no tags in the window of the file: %s", b.eval(`document.querySelector('article.typeset')?.innerText`))
	}
	// The tags stand at the end of the window: what is below the fold is not under the mouse until it is scrolled to,
	// at once, and a section that arrives late moves it again, so the click is tried until the field has the focus.
	click := func(selector, done string) {
		t.Helper()
		b.filesSettled()
		for try := 0; ; try++ {
			b.eval(`document.querySelector('` + selector + `')?.scrollIntoView({block: 'center', behavior: 'instant'})`)
			b.clickOn(selector, 1)
			if b.eval(`String(`+done+`)`) == "true" {
				return
			}
			if try == 20 {
				t.Fatalf("the click on %s does not land, the focus is on %s", selector, b.eval(`document.activeElement?.outerHTML.slice(0, 200)`))
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	focus := func(selector string) {
		t.Helper()
		click(selector, `document.activeElement === document.querySelector('`+selector+`')`)
	}
	focus(input)
	b.typeText("Roofing")
	// A redraw while a tag is typed (a preview that arrives, a toast that goes) keeps the typing and the focus.
	b.eval(`render()`)
	b.enter()
	if !b.waitFor(shown + ` === '#roofing'`) {
		t.Fatalf("the tag is not shown: %q", b.eval(shown))
	}
	if got := b.eval(`document.querySelector('` + input + `').value`); got != "" {
		t.Errorf("the input still holds %q", got)
	}
	b.shot("file-tags")
	// A tag that is none stays in the input.
	focus(input)
	b.typeText("two words")
	b.enter()
	if !b.waitFor(`document.querySelector('` + input + `').value === 'two words' && !!S.toast`) {
		t.Errorf("a refused tag is gone: %q", b.eval(`document.querySelector('`+input+`').value`))
	}
	b.eval(`document.querySelector('` + input + `').value = ''`)
	// The drawer of the window shows the same tags: typing in either input keeps to its own through a redraw.
	drawer := `aside[data-drawer] [data-addtag]`
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	if !b.waitFor(`!!document.querySelector('` + drawer + `')`) {
		t.Fatalf("no tags in the drawer: %s", b.eval(`document.querySelector('aside[data-drawer]')?.innerText`))
	}
	focus(drawer)
	b.typeText("Draft")
	b.eval(`render()`)
	if got := b.eval(`document.querySelector('` + drawer + `').value + '|' + document.querySelector('` + input + `').value`); got != "Draft|" {
		t.Errorf("after a redraw the inputs hold %q", got)
	}
	b.enter()
	if !b.waitFor(shown + ` === '#roofing #draft'`) {
		t.Fatalf("the tag of the drawer is not shown: %q", b.eval(shown))
	}
	remove := `article.typeset [data-file-tags] [data-act="tagdel"][data-tag="draft"]`
	// A click that landed takes the focus to the button or, once the tag is gone, leaves no such button.
	click(remove, `!document.querySelector('`+remove+`') || document.activeElement === document.querySelector('`+remove+`')`)
	if !b.waitFor(shown + ` === '#roofing'`) {
		t.Fatalf("the second tag stays: %q", b.eval(shown))
	}
	// Kept, not only shown: a fresh window has it.
	b.open(base + "/o/" + id)
	b.ready("offer.txt")
	if !b.waitFor(shown + ` === '#roofing'`) {
		t.Fatalf("after a reload: %q", b.eval(shown))
	}
	last := `article.typeset [data-file-tags] [data-act="tagdel"]`
	click(last, `!document.querySelector('`+last+`') || document.activeElement === document.querySelector('`+last+`')`)
	if !b.waitFor(shown + ` === ''`) {
		t.Fatalf("the tag stays: %q", b.eval(shown))
	}
	b.open(base + "/o/" + id)
	b.ready("offer.txt")
	if !b.waitFor(`!!document.querySelector('`+input+`')`) || b.eval(shown) != "" {
		t.Errorf("taken off only in the window: %q", b.eval(shown))
	}
	if csp, errors := b.drain(); len(csp) > 0 || len(errors) > 0 {
		t.Errorf("csp %v, errors %v", csp, errors)
	}
}
