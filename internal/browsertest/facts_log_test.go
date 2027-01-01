//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// TestTheDetailsAreNoOpeningInTheLog: with reads logged, the details of a collection and of a folder, also while their
// rights change, write no opening about the person; opening a page writes one (B-55).
func TestTheDetailsAreNoOpeningInTheLog(t *testing.T) {
	b, base, _, opens := setupLogged(t)
	b.open(base + "/")
	b.ready("")
	quiet := makeCollection(b, "Quiet")
	made := makerIn(b, quiet)
	folder, page := made("/api/folders", "Drawer"), made("/api/pages", "Plan")
	b.open(base + "/o/" + page)
	b.ready("Plan")
	if n := opens(page); n != 1 {
		t.Fatalf("opening a page logged %d openings", n)
	}
	seen := `(document.querySelector('aside[data-drawer] [data-seen-by]')?.textContent || '')`
	for _, c := range []struct{ id, title string }{{folder, "Drawer"}, {quiet, "Quiet"}} {
		b.open(base + "/o/" + c.id)
		b.ready(c.title)
		// What the window itself shows may be an opening; the details add none.
		time.Sleep(500 * time.Millisecond)
		before := opens("")
		openGear(b)
		if !b.waitFor(seen + ` !== ''`) {
			t.Fatalf("who sees %s: %s", c.title, b.eval(`document.querySelector('[data-facts]').innerText`))
		}
		was := b.eval(seen)
		b.clickOn(`[data-act="rights"]`, 1)
		if !b.waitFor(`document.getElementById('udrights')?.open && !!document.querySelector('#udrights [data-rform="grant"]')`) {
			t.Fatalf("the dialog opens: %s", b.eval(`document.getElementById('udrights')?.innerText`))
		}
		b.submit(`#udrights [data-rform="grant"]`, map[string]string{"who": "tenant:", "role": "read"})
		if !b.waitFor(seen + ` !== '' && ` + seen + `.includes('everyone')`) {
			t.Errorf("who sees %s after sharing it: before %q, now %q", c.title, was, b.eval(seen))
		}
		time.Sleep(500 * time.Millisecond)
		if n := opens(""); n != before || opens(c.id) != 0 {
			t.Errorf("the details of %s and a change of its rights logged %d openings, %d of itself", c.title, n-before, opens(c.id))
		}
	}
}

// TestMovingABlockOpensNoPage: Move to page puts the block at the end of the target without an opening of the target in
// the log (B-56).
func TestMovingABlockOpensNoPage(t *testing.T) {
	b, base, database, opens := setupLogged(t)
	b.open(base + "/")
	b.ready("")
	quiet := makeCollection(b, "Quiet")
	made := makerIn(b, quiet)
	source, target := made("/api/pages", "Source"), made("/api/pages", "Target")
	for _, add := range []struct{ page, md string }{{target, "First."}, {source, "Stays."}, {source, "Goes."}} {
		b.eval(`window.added = null; fetch('/api/pages/` + add.page + `/blocks', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({md: '` + add.md + `'})}).then(r => { window.added = r.status; })`)
		if !b.waitFor(`!!window.added`) {
			t.Fatal("a block")
		}
	}
	b.open(base + "/o/" + source)
	b.ready("Source")
	b.eval(`moveToPage(0, SID['` + source + `'], 'b2', SID['` + target + `']); ''`)
	ctx := tenant.With(context.Background(), tenant.Main)
	var got string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		blocks, err := database.Blocks(ctx, target, "1007")
		if err != nil {
			t.Fatal(err)
		}
		got = ""
		for _, block := range blocks {
			got += block.Body + " "
		}
		if len(blocks) == 2 {
			break
		}
	}
	if got != "First. Goes. " {
		t.Fatalf("the target holds %q", got)
	}
	time.Sleep(500 * time.Millisecond)
	if n := opens(target); n != 0 {
		t.Errorf("moving a block logged %d openings of the target", n)
	}
}

// makerIn makes a folder or page below parent over the API and returns its ID.
func makerIn(b *browser, parent string) func(path, title string) string {
	return func(path, title string) string {
		b.t.Helper()
		b.eval(`window.made = null; fetch('` + path + `', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({title: '` + title + `', parent: '` + parent + `'})}).then(r => r.json()).then(x => { window.made = x.id; })`)
		if !b.waitFor(`!!window.made`) {
			b.t.Fatal(title)
		}
		return b.eval(`window.made`)
	}
}

// setupLogged is a workspace with reads logged, and how many openings of an object (all with "") Anna reads of herself.
func setupLogged(t *testing.T) (*browser, string, *db.DB, func(object string) int) {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	ctx := tenant.With(context.Background(), tenant.Main)
	settings := db.DefaultLogSettings()
	settings.AccessOn, settings.AccessConfirmed = true, "the people were informed"
	if err := database.SetLogSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DevUI: true, DB: database}, nil)
	return b, base, database, func(object string) int {
		t.Helper()
		// What the person reads of the log about themselves.
		entries, err := database.LogEntries(ctx, db.Actor{ID: "1007"}, db.LogFilter{Limit: 500})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range entries {
			if e.Action == db.LogOpen && (object == "" || e.Object == object) {
				n++
			}
		}
		return n
	}
}

// TestTheDetailsWithoutAnAnswer: when the facts cannot be fetched, their rows stay away, nothing keeps waiting and
// nothing asks again and again (B-55).
func TestTheDetailsWithoutAnAnswer(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/")
	b.ready("")
	quiet := makeCollection(b, "Quiet")
	b.open(base + "/o/" + quiet)
	b.ready("Quiet")
	b.eval(`window.asked = 0; const f = window.fetch; window.fetch = async (u, o) => { if (String(u).endsWith('/facts')) { window.asked++; return new Response('{}', {status: 500}); } return f(u, o); };`)
	openGear(b)
	if !b.waitFor(`window.asked > 0 && !document.querySelector('[data-facts][aria-busy]')`) {
		t.Fatalf("the panel keeps waiting: %s", b.eval(`document.querySelector('[data-facts]').innerText`))
	}
	time.Sleep(500 * time.Millisecond)
	rows := b.eval(`[...document.querySelectorAll('aside[data-drawer] [data-facts] dt')].map(n => n.textContent).join(' | ')`)
	for _, row := range []string{"On disk", "Created", "Changed", "Visible to"} {
		if strings.Contains(rows, row) {
			t.Errorf("without an answer the row %q stands: %s", row, rows)
		}
	}
	if got := b.eval(`String(window.asked)`); got != "1" {
		t.Errorf("asked %s times", got)
	}
}
