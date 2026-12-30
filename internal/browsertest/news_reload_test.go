//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestAReloadOnANewsItem: the address of an entry of a feed opens that entry again after a reload, also with an ID that
// holds slashes, and the entries in other tabs come back with it (T-146).
func TestAReloadOnANewsItem(t *testing.T) {
	b, base, database := withModules(t, "documents,files,news", "news.example.com")
	b.open(base + "/")
	b.ready("")
	b.eval(`window.sub = null; fetch('/api/feeds', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({url: 'https://news.example.com/feed', title: 'Daily news'})}).then(r => r.json()).then(x => { window.sub = x.id; })`)
	if !b.waitFor(`!!window.sub`) {
		t.Fatal("a subscription")
	}
	ctx := tenant.With(context.Background(), tenant.Main)
	due, err := database.DueFeeds(ctx, time.Now(), 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("%+v %v", due, err)
	}
	if err := database.FeedFetched(ctx, due[0], []db.FeedItem{
		{ID: "https://news.example.com/a//1", Title: "Slashes", Summary: "The one with slashes."},
		{ID: "2", Title: "Second", Summary: "The other one."},
	}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	b.open(base + "/")
	b.ready("")
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="news"]`, 1)
	b.clickOn(probe(b, `[aria-label=Nav2] [data-act="sec"]`, "Daily news (2)"), 1)
	b.clickOn(probe(b, `[aria-label=Nav3] li`, "• Slashes"), 1)
	summary := func(text string) string {
		return `(document.querySelector('[data-feed-summary]')?.textContent || '') === '` + text + `'`
	}
	if !b.waitFor(summary("The one with slashes.")) {
		t.Fatalf("the entry opens: %s", b.eval(`location.href`))
	}
	address := b.eval(`location.href`)
	b.open(base + "/")
	b.ready("")
	b.open(address)
	if !b.waitFor(summary("The one with slashes.")) {
		t.Fatalf("after a reload the entry is not there: %s; %s", b.eval(`location.href`), b.eval(`document.querySelector('.workspace-main')?.innerText.slice(0, 200)`))
	}
	if got := b.eval(`location.href`); got != address {
		t.Errorf("the address after the reload: %q, want %q", got, address)
	}
	// A second entry in a tab of its own: the layout in the address brings both back.
	b.clickOn(probe(b, `[aria-label=Nav2] [data-act="sec"]`, "Daily news (1)"), 1)
	b.middleClickOn(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "• Second"))
	if !b.waitFor(`location.search.includes('w=')`) {
		t.Fatalf("two tabs: %s", b.eval(`location.href`))
	}
	address = b.eval(`location.href`)
	tabs := `S.wins[S.focus].tabs.map(t => D[t.d]?.sid || '').join(' ')`
	before := b.eval(tabs)
	b.open(base + "/")
	b.ready("")
	b.open(address)
	if !b.waitFor(tabs + ` === '` + before + `'`) {
		t.Errorf("the tabs after the reload: %q, want %q (%s)", b.eval(tabs), before, address)
	}
}
