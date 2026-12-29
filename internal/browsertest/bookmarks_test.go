//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/web"
)

func withModules(t *testing.T, modules string, feedTargets string) (*browser, string, *db.DB) {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy(modules)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := connector.ParseFeedTargets(feedTargets)
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Modules: policy, FeedTargets: targets, GateClient: gateWithRole(t, "ops")}, nil)
	return b, base, database
}

// TestABookmarkOpensInATab (T-118): a bookmark opens in a tab with its address as a link that leaves for its site in a
// new tab, nothing of the site on the page, and its address changes there; the gear of a collection exports its
// bookmarks and imports a file of a browser below it.
func TestABookmarkOpensInATab(t *testing.T) {
	b, base, _ := withModules(t, "documents,files,bookmarks", "")
	clean(t, "workspace with bookmarks", b.open(base+"/"))
	team := makeTeam(b)
	b.eval(`window.bm = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const made = await (await fetch('/api/objects', {method: 'POST', headers: json, body: JSON.stringify({kind: 'bookmark', title: 'The manual', parent: '` + team + `'})})).json();
		await fetch('/api/bookmarks/' + made.id, {method: 'PUT', headers: json, body: JSON.stringify({url: 'https://docs.example.com/manual', note: 'Read <b>this</b> first'})});
		window.bm = made.id;
	})()`)
	if !b.waitFor(`!!window.bm`) {
		t.Fatal("a bookmark")
	}
	bm := b.eval(`window.bm`)
	clean(t, "workspace with a bookmark", b.open(base+"/"))
	b.eval(`openByID('` + bm + `'); 1`)
	link := `[data-bookmark-link]`
	if !b.waitFor(`document.querySelector('` + link + `')?.getAttribute('href') === 'https://docs.example.com/manual'`) {
		t.Fatalf("the bookmark opens with its link: %s", b.eval(`document.querySelector('.workspace-main')?.innerHTML`))
	}
	if got := b.eval(`(() => { const a = document.querySelector('` + link + `'); return a.target + ' ' + a.rel; })()`); got != "_blank noopener noreferrer nofollow" {
		t.Errorf("the link leaves in a new tab without telling where from: %q", got)
	}
	if got := b.eval(`document.querySelector('[data-bookmark-note]')?.textContent + ' ' + !!document.querySelector('[data-bookmark-note] b')`); got != "Read <b>this</b> first false" {
		t.Errorf("the description is text: %q", got)
	}
	// Nothing of the site is on the page: no picture, frame or icon from it.
	if got := b.eval(`String([...document.querySelectorAll('[src],[srcset],link[href]')].filter(n => (n.getAttribute('src') || n.getAttribute('srcset') || n.getAttribute('href') || '').includes('example.com')).length)`); got != "0" {
		t.Errorf("%s elements load from the linked site", got)
	}
	// Its address changes in the tab; a script is refused, with the reason.
	b.eval(`(() => { const f = document.querySelector('[data-bookmark-form]'); f.url.value = 'javascript:alert(1)'; f.url.type = 'text'; f.requestSubmit(); })(); 1`)
	if !b.waitFor(`(document.querySelector('[data-bookmark-said]')?.textContent || '').includes('http or https')`) {
		t.Errorf("a script as an address: %s", b.eval(`document.querySelector('[data-bookmark-form]')?.innerHTML`))
	}
	b.drain() // the refused save answers 400, as it should
	b.eval(`(() => { const f = document.querySelector('[data-bookmark-form]'); f.url.value = 'https://docs.example.com/v2'; f.requestSubmit(); })(); 1`)
	if !b.waitFor(`document.querySelector('` + link + `')?.getAttribute('href') === 'https://docs.example.com/v2'`) {
		t.Errorf("the new address: %s", b.eval(`document.querySelector('.workspace-main')?.innerHTML`))
	}

	// The gear of the collection: an export, and an import of a file of a browser.
	facts := b.eval(`(() => { const d = D[SID['` + team + `'] || '` + team + `']; const div = document.createElement('div'); div.id = 'bmfacts';
		div.innerHTML = UDModules.facts(d); document.body.appendChild(div); return div.querySelector('[data-bookmarks-export]')?.getAttribute('href') || ''; })()`)
	if facts != "/api/objects/"+team+"/bookmarks" {
		t.Fatalf("the export in the gear: %q", facts)
	}
	b.eval(`window.exported = null; fetch('/api/objects/` + team + `/bookmarks').then(r => r.text()).then(x => { window.exported = x; })`)
	if !b.waitFor(`(window.exported || '').includes('HREF="https://docs.example.com/v2"')`) {
		t.Errorf("the export: %s", b.eval(`window.exported`))
	}
	b.eval(`window.before = 1; (() => { const input = document.querySelector('#bmfacts [data-bookmarks-import]'); const t = new DataTransfer();
		t.items.add(new File(['<!DOCTYPE NETSCAPE-Bookmark-file-1><DL><p><DT><H3>Dev</H3><DL><p><DT><A HREF="https://go.example.com/">Go</A></DL><p></DL><p>'], 'bookmarks.html', {type: 'text/html'}));
		input.files = t.files; input.dispatchEvent(new Event('change', {bubbles: true})); })(); 1`)
	// The folder it made opens on a page of its own, with the tree that holds it.
	if !b.waitFor(`!window.before && location.pathname.startsWith('/o/') && location.pathname !== '/o/` + team + `' && !!document.querySelector('#root [aria-label=Nav1] > div')`) {
		t.Fatalf("the import opens what it made: %s", b.eval(`location.pathname`))
	}
	b.eval(`window.again = null; fetch('/api/objects/` + team + `/bookmarks').then(r => r.text()).then(x => { window.again = x; })`)
	if !b.waitFor(`(window.again || '').includes('HREF="https://go.example.com/"') && />Dev<\/H3>/.test(window.again)`) {
		t.Errorf("the import: %s", b.eval(`String(window.again).slice(0, 2000)`))
	}
	// A bookmark without an address yet shows no link, only that it has none.
	b.eval(`window.bare = null; fetch('/api/objects', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({kind: 'bookmark', title: 'Not yet', parent: '` + team + `'})}).then(r => r.json()).then(x => { window.bare = x.id; })`)
	if !b.waitFor(`!!window.bare`) {
		t.Fatal("a bookmark without an address")
	}
	bare := b.eval(`window.bare`)
	clean(t, "workspace with a bookmark without an address", b.open(base+"/"))
	b.eval(`openByID('` + bare + `'); 1`)
	if !b.waitFor(`!!document.querySelector('[data-bookmark-none]')`) || b.exists(`[data-bookmark-link]`) {
		t.Errorf("a bookmark without an address: %s", b.eval(`document.querySelector('.workspace-main')?.innerHTML`))
	}
	if csp, errors := b.drain(); len(csp)+len(errors) != 0 {
		t.Errorf("the page: %v %v", csp, errors)
	}
}

// TestTheViewNews (T-121): the view News lists the feeds of the person with their unread entries in nav1 and nav2, an
// entry opens in a tab as text with a link to its site, opened it counts as read and can be unread again; an address the
// instance fetches no feed from is refused in the form, with the reason.
func TestTheViewNews(t *testing.T) {
	b, base, database := withModules(t, "documents,files,news", "news.example.com")
	clean(t, "workspace with news", b.open(base+"/"))
	b.eval(`window.sub = null; fetch('/api/feeds', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({url: 'https://news.example.com/feed', title: 'Daily news'})}).then(r => r.json()).then(x => { window.sub = x.id; })`)
	if !b.waitFor(`!!window.sub`) {
		t.Fatal("a subscription")
	}
	sub := b.eval(`window.sub`)
	ctx := tenant.With(context.Background(), tenant.Main)
	due, err := database.DueFeeds(ctx, time.Now(), 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("%+v %v", due, err)
	}
	if err := database.FeedFetched(ctx, due[0], []db.FeedItem{
		{ID: "a/1", Title: "First <i>news</i>", Link: "https://news.example.com/1", Summary: `It <img src=x onerror="window.bad=1"> happened.`},
		{ID: "2", Title: "Second"},
	}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	clean(t, "workspace with a fetched feed", b.open(base+"/"))
	news := `[aria-label=Nav1] [data-act="view"][data-id="news"]`
	if !b.waitFor(`document.querySelectorAll('` + news + `').length === 1`) {
		t.Errorf("News is in nav1 once, from its module: %s", b.eval(`document.querySelectorAll('`+news+`').length`))
	}
	if !b.waitFor(`document.querySelector('` + news + ` [data-count]')?.textContent === '2'`) {
		// The count comes once the feeds are read: open the view once.
		b.clickOn(news, 1)
		if !b.waitFor(`document.querySelector('` + news + ` [data-count]')?.textContent === '2'`) {
			t.Fatalf("the count of unread entries: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.innerHTML`))
		}
	} else {
		b.clickOn(news, 1)
	}
	b.clickOn(probe(b, `[aria-label=Nav2] [data-act="sec"]`, "Daily news (2)"), 1)
	if !b.waitFor(`(document.querySelector('[aria-label=Nav3]')?.textContent || '').includes('First <i>news</i>')`) {
		t.Fatalf("nav3 lists the entries: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.innerHTML`))
	}
	b.clickOn(probe(b, `[aria-label=Nav3] li`, "• First <i>news</i>"), 1)
	if !b.waitFor(`(document.querySelector('[data-feed-summary]')?.textContent || '').includes('happened')`) {
		t.Fatalf("the entry opens: %s", b.eval(`document.querySelector('.workspace-main')?.innerHTML`))
	}
	if got := b.eval(`String(!!document.querySelector('[data-feed-entry] img, [data-feed-entry] i') || !!window.bad)`); got != "false" {
		t.Error("the text of a feed made elements")
	}
	if got := b.eval(`(() => { const a = document.querySelector('[data-feed-link]'); return a.getAttribute('href') + ' ' + a.target + ' ' + a.rel; })()`); got != "https://news.example.com/1 _blank noopener noreferrer nofollow" {
		t.Errorf("the link of the entry: %q", got)
	}
	if !b.waitFor(`document.querySelector('` + news + ` [data-count]')?.textContent === '1'`) {
		t.Errorf("opened, it is read: %s", b.eval(`document.querySelector('`+news+`')?.textContent`))
	}
	b.clickOn(`[data-feed-unread]`, 1)
	if !b.waitFor(`document.querySelector('` + news + ` [data-count]')?.textContent === '2'`) {
		t.Errorf("unread again: %s", b.eval(`document.querySelector('`+news+`')?.textContent`))
	}
	if subs, _ := database.Subscriptions(ctx, remoteID("anna")); len(subs) == 1 && subs[0].ID == sub && subs[0].Unread != 2 {
		t.Errorf("the server counts %d unread", subs[0].Unread)
	}

	// Subscribing: an address the instance does not fetch from is refused with the reason.
	b.clickOn(probe(b, `[aria-label=Nav2] [data-act="sec"]`, "Subscribe to a feed"), 1)
	b.clickOn(probe(b, `[aria-label=Nav3] button[data-act="modact"]`, "Subscribe to a feed"), 1)
	if !b.waitFor(`!!document.querySelector('[data-feed-form]')`) {
		t.Fatalf("the form: %s", b.eval(`document.querySelector('.workspace-main')?.innerHTML`))
	}
	b.eval(`(() => { const f = document.querySelector('[data-feed-form]'); f.url.value = 'https://elsewhere.example.org/feed'; f.requestSubmit(); })(); 1`)
	if !b.waitFor(`(document.querySelector('[data-feed-said]')?.textContent || '').includes('fetches no feeds')`) {
		t.Errorf("a refused address: %s", b.eval(`document.querySelector('[data-feed-form]')?.innerHTML`))
	}
	// The refused subscription answers 400, as it should; nothing else may have failed.
	if csp, errors := b.drain(); len(csp) != 0 || len(errors) > 1 || len(errors) == 1 && !strings.Contains(errors[0], "status of 400") {
		t.Errorf("the page: %v %v", csp, errors)
	}
}
