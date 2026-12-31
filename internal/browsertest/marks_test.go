//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/store"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// TestCheckedOnMarkedVersionsAndAttachments: a version of a file and an attachment of a page that an agent uploaded with
// the content of something it read, to where more may read it, show their mark (T-40, T-47) with a button Checked; a
// person who may edit them presses it, and the mark goes, in the page and in the database (T-50).
func TestCheckedOnMarkedVersionsAndAttachments(t *testing.T) {
	url := pgtest.URL(t)
	database, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	files, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DevUI: true, DB: database, Store: files, GateClient: gateWithRole(t, "ops"), TextWays: db.Ways{Browser: true}}, nil)
	// The marks are set as an agent's upload sets them; the connection is the test's own.
	conn, err := pgx.Connect(context.Background(), url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	mark := func(sql string, args ...any) {
		t.Helper()
		if tag, err := conn.Exec(context.Background(), sql, args...); err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("%s: %v (%d rows)", sql, err, tag.RowsAffected())
		}
	}
	marked := func(sql string, args ...any) bool {
		t.Helper()
		var wider bool
		if err := conn.QueryRow(context.Background(), sql, args...).Scan(&wider); err != nil {
			t.Fatal(err)
		}
		return wider
	}

	// A file with a second version, the second marked.
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	picture, _ := base64.StdEncoding.DecodeString(pixel)
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "photo.png", picture))
	if !b.waitFor(fileRows + ` === 'photo.png'`) {
		t.Fatalf("the upload is not listed: %q", b.eval(fileRows))
	}
	b.filesSettled()
	b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, "photo.png"), 1)
	b.ready("photo.png")
	b.filesSettled()
	b.choose(probe(b, `article.typeset [data-file-actions] button`, "Upload a new version"), writeTemp(t, "other.png", append(picture, 0)))
	b.uploaded("other.png")
	versions := `document.querySelectorAll('article.typeset table tr').length - 1`
	if !b.waitFor(versions + ` === 2`) {
		t.Fatalf("versions: %s", b.eval(versions))
	}
	b.filesSettled()
	var file string
	if err := conn.QueryRow(context.Background(), "SELECT id FROM objects WHERE title = 'photo.png' AND kind = 'file'").Scan(&file); err != nil {
		t.Fatal(err)
	}
	mark("UPDATE file_versions SET wider = true WHERE file = $1 AND number = 2", file)
	b.open(base + "/o/" + file)
	b.ready("photo.png")
	if !b.waitFor(`document.querySelectorAll('article.typeset [data-file-wider]').length === 1 && document.querySelectorAll('article.typeset [data-act="fcheck"]').length === 1`) {
		t.Fatalf("the marked version shows no mark and no Checked: %s", b.eval(`document.querySelector('article.typeset table')?.innerText`))
	}
	b.shot("file-version-marked")
	b.filesSettled()
	b.clickOn(probe(b, `article.typeset [data-act="fcheck"]`, "Checked"), 1)
	if !b.waitFor(`document.querySelectorAll('article.typeset [data-file-wider], article.typeset [data-act="fcheck"]').length === 0 && document.querySelectorAll('article.typeset table tr').length === 3`) {
		t.Fatalf("after Checked the version still shows: %s", b.eval(`document.querySelector('article.typeset table')?.innerText`))
	}
	if marked("SELECT wider FROM file_versions WHERE file = $1 AND number = 2", file) {
		t.Error("Checked left the mark of the version in the database")
	}

	// A page with an attachment, marked.
	b.eval(`window.made = null; fetch('/api/collections', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{"title":"Team"}'}).then(r => r.json()).then(j => { window.made = j.id; })`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the collection for the test was not made")
	}
	team := b.eval(`window.made`)
	b.eval(`window.made = null; fetch('/api/pages', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({title: 'Plan', parent: ` + "'" + team + "'" + `})}).then(r => r.json()).then(j => { window.made = j.id; })`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the page for the test was not made")
	}
	page := b.eval(`window.made`)
	b.eval(`window.attached = null; uploadOne(new File(['%PDF-1.4 plan'], 'plan.pdf', {type: 'application/pdf'}), {page: ` + "'" + page + "'" + `}, {}).then(d => { window.attached = d; }, e => { window.attached = {error: e.message}; })`)
	if !b.waitFor(`!!window.attached`) {
		t.Fatal("the attachment was not uploaded")
	}
	if got := b.eval(`JSON.stringify(window.attached)`); got == "" || b.eval(`String(!!window.attached.error)`) == "true" {
		t.Fatalf("the attachment: %s", got)
	}
	mark("UPDATE attachments SET wider = true WHERE page = $1", page)
	b.open(base + "/o/" + page)
	b.ready("Plan")
	b.clickOn(`[data-win="0"] [data-act="gear"]`, 1)
	// The facts of the page stand below the fold of the drawer; the button is taken by the keyboard, as in
	// TestImagesInTheEditor, which a drawer filling in under load cannot misdirect.
	if !b.waitFor(`D[at(0).d].atts?.length === 1 && !!document.querySelector('[data-att-wider]') && (() => { const x = document.querySelector('[data-act="acheck"]');
		if (!x) return false; x.scrollIntoView({block: 'center'}); return true; })()`) {
		t.Fatalf("the marked attachment shows no mark and no Checked: %s", b.eval(`JSON.stringify(D[at(0).d].atts)`))
	}
	b.shot("attachment-marked")
	b.eval(`document.querySelector('[data-act="acheck"]').focus()`)
	b.eval(`render()`)
	if got := b.eval(`document.activeElement?.dataset.act`); got != "acheck" {
		t.Fatalf("after a redraw the focus is on %q, not on Checked", got)
	}
	for _, kind := range []string{"keyDown", "keyUp"} {
		b.call("Input.dispatchKeyEvent", map[string]any{"type": kind, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "text": "\r"}, nil)
	}
	if !b.waitFor(`D[at(0).d].atts?.length === 1 && !D[at(0).d].atts[0].wider && !document.querySelector('[data-att-wider], [data-act="acheck"]')`) {
		t.Fatalf("after Checked the attachment still shows: %s", b.eval(`JSON.stringify(D[at(0).d].atts)`))
	}
	if marked("SELECT wider FROM attachments WHERE page = $1", page) {
		t.Error("Checked left the mark of the attachment in the database")
	}
}
