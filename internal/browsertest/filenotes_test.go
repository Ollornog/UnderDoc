//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The notes and the summary of a file in its window (T-59): an agent's summary shows its mark and, after a new version,
// that it is old; a person changes it by hand and the mark goes; a password is asked about before it is saved, and saved
// once the person answers that it is none. What is typed stays when the workspace draws itself again.
func TestFileNotesByHand(t *testing.T) {
	b, base, database, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "offer.txt", []byte("an offer\n")))
	if !b.waitFor(fileRows + ` === 'offer.txt'`) {
		t.Fatalf("the upload is not listed: %q", b.eval(fileRows))
	}
	b.filesSettled()
	id := b.eval(`document.querySelector('[aria-label=Nav3] [data-act="fopen"]').dataset.id`)
	user := b.eval(`S.user.id`)
	ctx := tenant.With(context.Background(), tenant.Main)
	summary := "An offer for the roof."
	// An agent writes it after it read what fewer may read: the mark of T-88.
	if _, err := database.SetFileNotes(db.WithWider(ctx), id, user, db.NotesChange{Summary: &summary, Agent: true}); err != nil {
		t.Fatal(err)
	}
	b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, "offer.txt"), 1)
	b.ready("offer.txt")
	view := `document.querySelector('article.typeset [data-file-notes-view]')`
	if !b.waitFor(`!!` + view + `?.querySelector('[data-notes-summary]')`) {
		t.Fatalf("no notes in the window: %s", b.eval(view+`?.innerText`))
	}
	if got := b.eval(view + `.querySelector('[data-notes-summary]').innerText + ' | ' + !!` + view + `.querySelector('[data-notes-ai]') + ' ' + !!` + view + `.querySelector('[data-notes-stale]')`); got != summary+" | true false" {
		t.Errorf("the summary of an agent: %q", got)
	}
	b.shot("file-notes")
	// The mark stands on its field until the person checks the notes.
	if got := b.eval(view + `.querySelectorAll('[data-notes-wider]').length + ' ' + ` + view + `.querySelector('[data-notes-wider]').textContent`); got != "1 after reading what fewer may read" {
		t.Fatalf("the mark of the summary: %q", got)
	}
	b.filesSettled()
	b.clickOn(`article.typeset [data-notes-check]`, 1)
	if !b.waitFor(`!!` + view + `?.querySelector('[data-notes-summary]') && !` + view + `.querySelector('[data-notes-wider]') && !` + view + `.querySelector('[data-notes-check]')`) {
		t.Fatalf("the mark stays after the check: %s", b.eval(view+`?.innerText`))
	}
	if v, err := database.FileNotes(ctx, id, user); err != nil || v.SummaryWider {
		t.Errorf("checked in the database: %+v %v", v, err)
	}
	// A new version: the summary is old.
	b.filesSettled()
	b.choose(probe(b, `article.typeset [data-file-actions] button`, "Upload a new version"), writeTemp(t, "offer2.txt", []byte("a better offer\n")))
	b.uploaded("offer2.txt")
	if !b.waitFor(`!!` + view + `?.querySelector('[data-notes-stale]')`) {
		t.Fatalf("no mark of an old summary: %s", b.eval(view+`?.innerText`))
	}
	// By hand, with a password first.
	b.filesSettled()
	b.clickOn(`article.typeset [data-notes-edit]`, 1)
	form := `article.typeset form[data-notes-form]`
	if !b.waitFor(`!!document.querySelector('` + form + ` textarea[name=summary]')`) {
		t.Fatalf("no form: %s", b.eval(view+`?.innerHTML.slice(0, 400)`))
	}
	b.eval(`document.querySelector('` + form + ` textarea[name=summary]').select()`)
	b.typeText("The better offer.")
	b.clickOn(form+` textarea[name=notes]`, 1)
	b.typeText("Door PIN: 4711-2x")
	// A redraw of the workspace keeps what is typed.
	b.eval(`render()`)
	if got := b.eval(`document.querySelector('` + form + ` textarea[name=notes]').value`); got != "Door PIN: 4711-2x" {
		t.Fatalf("the notes after a redraw: %q", got)
	}
	b.clickOn(form+` button[type=submit]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-notes-refusal]')`) {
		t.Fatalf("no question about the password: %s", b.eval(view+`?.innerText`))
	}
	if v, _ := database.FileNotes(ctx, id, user); v.Notes != "" || v.Summary != summary {
		t.Errorf("saved before the answer: %+v", v)
	}
	b.shot("file-notes-password")
	// Typing on takes the question away: the answer was about the words it named; saving asks again.
	b.eval(`(t => { t.focus(); t.setSelectionRange(t.value.length, t.value.length); })(document.querySelector('` + form + ` textarea[name=notes]'))`)
	b.typeText("\nSee the office.")
	if !b.waitFor(`!document.querySelector('[data-notes-refusal]')`) {
		t.Fatal("the question stays after typing on")
	}
	b.clickOn(form+` button[type=submit]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-notes-refusal]')`) {
		t.Fatalf("no question after typing on: %s", b.eval(view+`?.innerText`))
	}
	b.clickOn(`[data-notes-plain]`, 1)
	if !b.waitFor(`!document.querySelector('` + form + `') && !!` + view + `?.querySelector('[data-notes-text]')`) {
		t.Fatalf("not saved after the answer: %s", b.eval(view+`?.innerText`))
	}
	if got := b.eval(`!!` + view + `.querySelector('[data-notes-ai]') + ' ' + !!` + view + `.querySelector('[data-notes-stale]') + ' | ' + ` + view + `.querySelector('[data-notes-text]').innerText`); got != "false false | Door PIN: 4711-2x\nSee the office." {
		t.Errorf("after the change by hand: %q", got)
	}
	if v, _ := database.FileNotes(ctx, id, user); v.Notes != "Door PIN: 4711-2x\nSee the office." || v.Summary != "The better offer." || v.SummaryAI || v.Stale {
		t.Errorf("in the database: %+v", v)
	}
}
