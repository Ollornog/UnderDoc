//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"
	"time"
)

// serverPage is what the server holds of a page: name, description, tags and access.
func serverPage(b *browser, page string) string {
	b.t.Helper()
	b.eval(`(() => { window.__server = null; (async () => {
		const p = await (await fetch('/api/doc/` + page + `')).json(), st = await (await fetch('/api/state')).json();
		const find = l => l.reduce((f, n) => f || (n.id === '` + page + `' ? n : find(n.kids || [])), null);
		window.__server = [p.n, p.desc, (p.tags || []).join(','), find(st.collections).access || ''].join('|'); })(); return 1; })()`)
	if !b.waitFor(`window.__server !== null`) {
		b.t.Fatal("the server did not answer")
	}
	return b.eval(`window.__server`)
}

// gateInFront is a proxy that names the signed-in person on every request, as a gate does. The headers the browser
// adds by itself (signIn) are left out by Chrome on a request that outlives its page.
func gateInFront(t *testing.T, base string) string {
	t.Helper()
	to, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(&httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(to)
		r.Out.Host = r.In.Host
		for name, value := range map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "anna",
			"Remote-Id": "1007", "Remote-Name": "Anna Berg", "Remote-Email": "anna@example.com", "Remote-Groups": "ops"} {
			r.Out.Header.Set(name, value)
		}
	}})
	t.Cleanup(proxy.Close)
	return proxy.URL
}

// A change that waits for an earlier one still goes out when the page is left or loaded again (B-76), the newest of each
// thing only. The first writes are held back for good, as if they were still on their way.
func TestAWaitingChangeGoesOutWhenThePageIsLeft(t *testing.T) {
	b, direct := setupWithDatabase(t)
	base := gateInFront(t, direct)
	b.open(base + "/")
	b.ready("")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	page := b.eval(`D[keyOf('` + team + `')].kids.map(k => D[k]).find(d => d.n === 'A').sid`)
	b.open(base + "/o/" + page)
	b.ready("A")
	b.eval(`(() => { const was = window.fetch; window.fetch = (u, o) => {
		if (o && o.keepalive) sessionStorage.setItem('sent', (sessionStorage.getItem('sent') || '') + o.body);
		return o && o.method && o.method !== 'GET' && !o.keepalive && String(u).startsWith('/api/objects/') ? new Promise(() => {}) : was(u, o); };
		const k = keyOf('` + page + `');
		renameObject(k, 'First'); renameObject(k, 'Between'); renameObject(k, 'Second');
		saveDescription(k, 'first'); saveDescription(k, 'second');
		saveTags(k, ['one']); saveTags(k, ['one', 'two']);
		setAccess(k, 'comment'); setAccess(k, 'read');
		return 1; })()`)
	b.open(base + "/o/" + page + "?again")
	b.ready("")
	want := "Second|second|one,two|read"
	got := ""
	for range 50 {
		if got = serverPage(b, page); got == want {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got != want {
		t.Errorf("after the reload the server holds %q, want %q", got, want)
	}
	newest := `{"title":"Second"}{"description":"second"}{"tags":["one","two"]}{"access":"read"}`
	if sent := b.eval(`sessionStorage.getItem('sent') || ''`); sent != newest {
		t.Errorf("sent while leaving: %s, want the newest of each only: %s", sent, newest)
	}
}

// Two changes of the same thing reach the server in the order they were made (B-75): the second is not sent while the
// first is on its way. The test holds every write back and lets the newest of those waiting go first, as a network may.
func TestChangesOfTheSameThingArriveInTheirOrder(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/")
	b.ready("")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	page := b.eval(`D[keyOf('` + team + `')].kids.map(k => D[k]).find(d => d.n === 'A').sid`)
	b.open(base + "/o/" + page)
	b.ready("A")
	b.eval(`(() => { const was = window.fetch; window.__held = []; window.fetch = (u, o) =>
		o && o.method && o.method !== 'GET' && String(u).startsWith('/api/objects/') ? new Promise((ok, no) => window.__held.push(() => was(u, o).then(ok, no))) : was(u, o);
		return 1; })()`)
	b.eval(`(() => { const k = keyOf('` + page + `'); window.__released = false; (async () => {
		const pause = () => new Promise(r => setTimeout(r, 100));
		renameObject(k, 'First'); renameObject(k, 'Second');
		saveDescription(k, 'first'); saveDescription(k, 'second');
		saveTags(k, ['one']); saveTags(k, ['one', 'two']);
		setAccess(k, 'comment'); setAccess(k, 'read');
		await pause();
		while (window.__held.length) { await window.__held.pop()(); await pause(); }
		window.__released = true; })(); return 1; })()`)
	if !b.waitFor(`window.__released`) {
		t.Fatal("the held writes did not end")
	}
	if got := serverPage(b, page); got != "Second|second|one,two|read" {
		t.Errorf("the server keeps what was chosen last, name, description, tags and access: %q", got)
	}
}
