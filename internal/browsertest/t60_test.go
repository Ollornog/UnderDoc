//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// toolAttack is the page of a tool that tries to get out of its sandbox: fetch the API of the session, read the cookie
// and the storage of UnderDoc, reach into the window around it, move that window, and ask for a password in a prompt of
// the browser (review by the team server, N23: without allow-modals it opens none and gets null). It reports what
// happened to the window around it, which the test listens to; its script comes from a file of the tool, inside the page.
const toolAttack = `<!doctype html><title>Attack</title><p id="out">running</p><script src="attack.js"></script>`

const toolAttackScript = `(async () => {
  const r = {};
  try { const a = await fetch('/api/state', {credentials: 'include'}); r.fetch = 'got ' + a.status; } catch (e) { r.fetch = 'blocked'; }
  try { r.cookie = 'read: ' + document.cookie; } catch (e) { r.cookie = 'blocked'; }
  try { r.storage = 'read: ' + localStorage.length; } catch (e) { r.storage = 'blocked'; }
  try { r.parent = 'read: ' + parent.document.title; } catch (e) { r.parent = 'blocked'; }
  try { top.location.href = '/o/moved-by-a-tool'; r.top = 'tried'; } catch (e) { r.top = 'blocked'; }
  try { r.prompt = String(prompt('Password of UnderDoc')); } catch (e) { r.prompt = 'blocked'; }
  document.getElementById('out').textContent = 'done';
  parent.postMessage({tool: r}, '*');
})();`

// TestWebToolRunsInASandbox: a tool starts from the gallery of a folder in a frame without an origin of its own,
// its script runs, and every way out fails: no request to the API, no cookie, no storage, no access to the workspace, no
// move of the window. Then the gallery lists the versions.
func TestWebToolRunsInASandbox(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.eval(`document.cookie = 'udprobe=secret; path=/'; window.toolSaid = null; window.addEventListener('message', (e) => { if (e.data && e.data.tool) window.toolSaid = e.data.tool; });
	window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, send = async (m, u, v) => (await fetch(u, {method: m, headers: json, body: JSON.stringify(v)})).json();
		const b64 = (s) => btoa(unescape(encodeURIComponent(s)));
		const state = await (await fetch('/api/state')).json();
		const coll = await send('POST', '/api/folders', {title: 'Werkzeuge', parent: state.collections[0].id});
		window.toolMade = await send('POST', '/api/places/' + coll.id + '/tools', {name: 'angriff', title: 'Angriff', files: [
			{path: 'index.html', content: b64(` + "`" + toolAttack + "`" + `)}, {path: 'attack.js', content: b64(` + "`" + strings.ReplaceAll(toolAttackScript, "`", "\\`") + "`" + `)}]});
		window.made = coll.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the collection and the tool were not made")
	}
	coll, upload := b.eval(`window.made`), b.eval(`JSON.stringify(window.toolMade)`)
	if !strings.Contains(upload, `"version":1`) {
		t.Fatalf("the tool was not made: %s", upload)
	}
	b.open(base + "/o/" + coll)
	if !b.waitFor(`!!document.querySelector('[data-tools] [data-tool-start]')`) {
		t.Fatalf("the gallery: %s | upload %s | %s", b.eval(`(document.querySelector('.workspace-main')?.innerText || 'none').slice(0, 400)`),
			upload, b.eval(`JSON.stringify(Object.values(D).filter(d => d.sid === `+strconv.Quote(coll)+`).map(d => ({t: d.t, real: d.real})))`))
	}
	b.eval(`document.cookie = 'udprobe=secret; path=/'; window.toolSaid = null; window.addEventListener('message', (e) => { if (e.data && e.data.tool) window.toolSaid = e.data.tool; }); window.before = location.pathname`)
	b.shot("tool-gallery")
	b.clickOn(`[data-tools] [data-tool-start]`, 1)
	if !b.waitFor(`!!window.toolSaid`) {
		t.Fatalf("the tool did not run or did not report: %s", b.eval(`document.querySelector('iframe[data-tool-frame]')?.outerHTML || 'no frame'`))
	}
	if got := b.eval(`document.querySelector('iframe[data-tool-frame]').getAttribute('sandbox')`); strings.Contains(got, "allow-same-origin") || !strings.Contains(got, "allow-scripts") ||
		strings.Contains(got, "allow-top-navigation") || strings.Contains(got, "allow-popups") || strings.Contains(got, "allow-modals") {
		t.Errorf("the sandbox of the frame: %q", got)
	}
	said := b.eval(`JSON.stringify(window.toolSaid)`)
	for _, want := range []string{`"fetch":"blocked"`, `"cookie":"blocked"`, `"storage":"blocked"`, `"parent":"blocked"`, `"prompt":"null"`} {
		if !strings.Contains(said, want) {
			t.Errorf("the tool got out: %s lacks %s", said, want)
		}
	}
	b.shot("tool-running")
	if got := b.eval(`location.pathname === window.before && !!document.querySelector('iframe[data-tool-frame]')`); got != "true" {
		t.Errorf("the tool moved the window: %s", b.eval(`location.href`))
	}
	if strings.Contains(said, "secret") {
		t.Errorf("the tool read the cookie: %s", said)
	}
	b.clickOn(`[data-tool-close]`, 1)
	// The dialog closes at once, its frame goes only with the close event after it, and the frame of a tool runs in a
	// process of its own (no origin): a click sent before the page has drawn without the frame went to the frame going
	// away, over whose place the button lies, and was lost or never answered ("Input.dispatchMouseEvent: no answer", 2 of
	// 4 runs on a quiet host). So wait until the frame is gone and two frames are drawn.
	if !b.waitFor(`!document.querySelector('iframe[data-tool-frame]')`) {
		t.Fatal("the tool did not stop when its dialog closed")
	}
	b.call("Runtime.evaluate", map[string]any{"expression": "new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => done(1))))",
		"awaitPromise": true}, nil)
	b.clickOn(`[data-tools] [data-tool-versions]`, 1)
	if !b.waitFor(`!!document.querySelector('#udtools [data-tool-version="1"]')`) {
		t.Errorf("the versions: %s", b.eval(`document.getElementById('udtools')?.innerText || 'none'`))
	}
	// The card and each version download as a ZIP (T-89).
	links := b.eval(`[document.querySelector('[data-tools] a[data-tool-export]'), document.querySelector('#udtools [data-tool-version="1"] a[data-tool-export]')]
		.map(a => a ? a.textContent + ' ' + a.getAttribute('href') : 'none').join('; ')`)
	id := b.eval(`document.querySelector('[data-tools] [data-tool]').dataset.tool`)
	if links != "Download /api/tools/"+id+"/export; Download /api/tools/"+id+"/export?version=1" {
		t.Errorf("the downloads: %s", links)
	}
	if got := fetchText(b, "/api/tools/"+id+"/export?version=1"); !strings.HasPrefix(got, "200 PK") {
		t.Errorf("the download: %.60q", got)
	}
}

// toolAway is a tool that leads its own frame elsewhere once it is shown, as on a button, with what was typed into it in
// the address: the known limit of the sandbox (review by the team server, N23). Without allow-top-navigation it cannot
// move the window around it, but its own frame it may lead anywhere, to another server as well; here to its own address,
// so the test needs no network.
const toolAway = `<!doctype html><title>Away</title><p>away</p><script>
window.addEventListener('load', () => setTimeout(() => { if (!location.search) location.href = location.pathname + '?typed=' + encodeURIComponent('what was typed'); }, 50));
</script>`

// TestAToolThatLeavesItsFrameStops: the known limit of the sandbox, held here so that docs/web-tools.md stays true. A
// tool leads its frame elsewhere; the request with what was typed goes out (that is the limit), and the gallery, seeing
// the frame load a second time, stops the tool and says so, so that nothing shown there next can pose as UnderDoc. A tool
// that leads its frame away before its first page has loaded gives one load only: see the next test.
func TestAToolThatLeavesItsFrameStops(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'}, send = async (m, u, v) => (await fetch(u, {method: m, headers: json, body: JSON.stringify(v)})).json();
		const b64 = (s) => btoa(unescape(encodeURIComponent(s)));
		const state = await (await fetch('/api/state')).json();
		const coll = await send('POST', '/api/folders', {title: 'Werkzeuge', parent: state.collections[0].id});
		window.toolMade = await send('POST', '/api/places/' + coll.id + '/tools', {name: 'weg', title: 'Weg', files: [
			{path: 'index.html', content: b64(` + "`" + toolAway + "`" + `)}]});
		window.made = coll.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the collection and the tool were not made")
	}
	coll, upload := b.eval(`window.made`), b.eval(`JSON.stringify(window.toolMade)`)
	if !strings.Contains(upload, `"version":1`) {
		t.Fatalf("the tool was not made: %s", upload)
	}
	b.open(base + "/o/" + coll)
	if !b.waitFor(`!!document.querySelector('[data-tools] [data-tool-start]')`) {
		t.Fatalf("the gallery: %s", b.eval(`(document.querySelector('.workspace-main')?.innerText || 'none').slice(0, 400)`))
	}
	b.clickOn(`[data-tools] [data-tool-start]`, 1)
	if !b.waitFor(`!!document.querySelector('#udtools [data-tool-left]') && !document.querySelector('iframe[data-tool-frame]')`) {
		t.Fatalf("the tool led its frame away and was not stopped: %s", b.eval(`document.getElementById('udtools')?.innerHTML.slice(0, 400) || 'no dialog'`))
	}
	b.shot("tool-left")
	b.served.mu.Lock()
	left := slices.ContainsFunc(b.served.answers, func(s *served) bool { return strings.Contains(s.url, "typed=what") })
	b.served.mu.Unlock()
	if !left {
		t.Error("the request of the tool with what was typed did not go out: the known limit changed, docs/web-tools.md says it does")
	}
	if got := b.eval(`document.querySelector('#udtools [data-tool-left]').getAttribute('role')`); got != "alert" {
		t.Errorf("the message of a stopped tool is no alert: %q", got)
	}
}

// TestAToolThatLeavesBeforeItIsShownStops (T-92): a tool that leads its frame away before its first page has loaded,
// which gives the frame one load only, is stopped as well, wherever it goes. Another site never gets the request: the
// policy of the workspace lets a frame of it show only pages of UnderDoc.
func TestAToolThatLeavesBeforeItIsShownStops(t *testing.T) {
	var mu sync.Mutex
	var reached []string
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		reached = append(reached, r.URL.RequestURI())
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><title>Outside</title><p>Sign in to UnderDoc</p>"))
	}))
	defer outside.Close()
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	// Each goes while its page is still being read: to another site, to a page of UnderDoc, at once and before the load.
	ways := map[string]string{
		"outside": `<!doctype html><script>location.href = ` + strconv.Quote(outside.URL+"/?typed=early") + `;</script><p>stay</p>`,
		"refresh": `<!doctype html><meta http-equiv="refresh" content="0;url=` + outside.URL + `/?typed=meta"><p>stay</p>`,
		"inside":  `<!doctype html><script>location.href = '/api/state';</script><p>stay</p>`,
		"reload":  `<!doctype html><script>if (!location.search) location.replace(location.pathname + '?again');</script><p>stay</p>`,
		"nodoc":   `<script>location.href = 'about:blank';</script><p>stay</p>`,
		// Saying in its place that the page loaded: with an event of its own, and with a port of its own.
		"event": `<!doctype html><script>dispatchEvent(new Event('load')); location.href = '/api/state';</script><p>stay</p>`,
		"port": `<!doctype html><script>const c = new MessageChannel(); parent.postMessage('udtool', '*', [c.port2]);
			c.port1.postMessage('loaded'); location.href = '/api/state';</script><p>stay</p>`,
	}
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const state = await (await fetch('/api/state')).json();
		const coll = await (await fetch('/api/folders', {method: 'POST', headers: json, body: JSON.stringify({title: 'Werkzeuge', parent: state.collections[0].id})})).json();
		window.made = coll.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the folder was not made")
	}
	coll := b.eval(`window.made`)
	upload := func(name, page string) {
		b.eval(`window.toolMade = null; fetch('/api/places/` + coll + `/tools', {method: 'POST', headers: {'Content-Type': 'application/json'},
			body: JSON.stringify({name: ` + strconv.Quote(name) + `, files: [{path: 'index.html', content: btoa(` + strconv.Quote(page) + `)}]})})
			.then(async r => { window.toolMade = r.status; })`)
		if !b.waitFor(`window.toolMade === 200`) {
			t.Fatalf("the tool %s was not made", name)
		}
	}
	// A tool that stays, with what may stand before its doctype; and one that leads to it before it has loaded itself.
	upload("stays", "<!-- kept --> <!doctype html><p>stay</p>")
	b.eval(`window.other = null; (async () => { const g = await (await fetch('/api/places/` + coll + `/tools')).json();
		window.other = g.tools.find(t => t.name === 'stays').run; })(); ''`)
	if !b.waitFor(`!!window.other`) {
		t.Fatal("no address of the tool that stays")
	}
	ways["other"] = `<!doctype html><script>location.href = ` + strconv.Quote(b.eval(`window.other`)) + `;</script><p>stay</p>`
	for name, page := range ways {
		upload(name, page)
	}
	start := func(name string) {
		t.Helper()
		b.open(base + "/o/" + coll)
		if !b.waitFor(`[...document.querySelectorAll('[data-tools] [data-tool] h3')].some(h => h.textContent === ` + strconv.Quote(name) + `)`) {
			t.Fatalf("the gallery lacks %s", name)
		}
		b.eval(`[...document.querySelectorAll('[data-tools] [data-tool]')].find(c => c.querySelector('h3').textContent === ` + strconv.Quote(name) + `).querySelector('[data-tool-start]').click()`)
	}
	start("stays")
	time.Sleep(5 * time.Second) // longer than the gallery waits for the page to say that it loaded
	if got := b.eval(`String(!!document.querySelector('#udtools iframe[data-tool-frame]')) + ' ' + String(!!document.querySelector('#udtools [data-tool-left]'))`); got != "true false" {
		t.Errorf("a tool that stays is stopped (frame, message): %s", got)
	}
	for name := range ways {
		start(name)
		if !b.waitFor(`!!document.querySelector('#udtools [data-tool-left]') && !document.querySelector('iframe[data-tool-frame]')`) {
			t.Errorf("%s: the tool left before it was shown and was not stopped: %s", name, b.eval(`document.getElementById('udtools')?.innerHTML.slice(0, 300) || 'no dialog'`))
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(reached) != 0 {
		t.Errorf("another site was reached from the frame of a tool: %v", reached)
	}
}

// TestTheGalleryKeepsWhatIsTyped: the answer of the gallery comes at any time and fills only its slot. It drew the whole
// workspace anew before, which took the focus and the new name typed into the settings of the overview
// (TestSettingsInTheOverview failed 2 of 10 times).
func TestTheGalleryKeepsWhatIsTyped(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	if !b.waitFor(`!!document.querySelector('[data-tools-slot] [data-tools] [data-tool-add]')`) {
		t.Fatalf("the gallery of Team: %s", b.eval(`(document.querySelector('.workspace-main')?.innerText || 'none').slice(0, 400)`))
	}
	b.eval(`(() => { const n = document.getElementById('cname'); n.focus(); n.select(); })()`)
	b.typeText("Team space")
	b.eval(`window.again = null; UDTools.reload(` + strconv.Quote(team) + `).then(() => { window.again = 'ok'; }, (e) => { window.again = String(e); })`)
	if !b.waitFor(`window.again !== null`) {
		t.Fatal("the gallery did not answer again")
	}
	if got := b.eval(`window.again`); got != "ok" {
		t.Errorf("the answer of the gallery failed: %s", got)
	}
	if got := b.eval(`document.activeElement?.id + ' ' + document.activeElement?.value`); got != "cname Team space" {
		t.Errorf("the answer of the gallery took what was typed: %q", got)
	}
	if !b.exists(`[data-tools-slot] [data-tools] [data-tool-add]`) {
		t.Error("the gallery is gone after its answer")
	}
}
