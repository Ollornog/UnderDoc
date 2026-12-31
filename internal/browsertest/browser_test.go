//go:build browser

// SPDX-License-Identifier: MIT

// Package browsertest runs the real handler in a real headless Chrome. A missing Chrome fails the test: a skipped browser
// test is not a green one. It talks to Chrome over a pipe, without a websocket and without a third-party library.
//
//	go test -tags browser ./internal/browsertest/
//
// BROWSER_SHOTS=<folder> also saves a picture of every page. A failed test logs a trail (both sides of every request that
// failed, took long or is open: what Chrome reported and what the server did, netlog_test.go; then address, text and markup
// of the workspace, console errors, requests on their way); BROWSER_FAILURES=<folder> adds a picture of the page.
package browsertest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/folder"
	"github.com/Ollornog/UnderDoc/internal/library"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/web"
)

func findChrome(t *testing.T) string {
	t.Helper()
	for _, name := range []string{os.Getenv("CHROME"), "google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if name == "" {
			continue
		}
		if found, err := exec.LookPath(name); err == nil {
			return found
		}
	}
	t.Fatal("no Chrome or Chromium found (set CHROME=...): the browser test is required")
	return ""
}

type message struct {
	ID        int                       `json:"id,omitempty"`
	Method    string                    `json:"method,omitempty"`
	Params    json.RawMessage           `json:"params,omitempty"`
	Result    json.RawMessage           `json:"result,omitempty"`
	Error     *struct{ Message string } `json:"error,omitempty"`
	SessionID string                    `json:"sessionId,omitempty"`
}

type browser struct {
	t       *testing.T
	out     io.Writer
	mu      sync.Mutex
	next    int
	waiting map[int]chan message
	events  chan message
	session string
	stall   time.Duration // see UNDERDOC_BROWSERTEST_STALL_MS
	// exited closes when Chrome ends; stderr keeps the end of what it wrote, so a silent Chrome can say why.
	exited  chan struct{}
	exitErr error
	stderr  *tail
	// marked is the last probe: the workspace redraws its lists and drops the mark, so it is put back when it is asked for.
	marked struct{ selector, text string }
	// started is when Chrome was started; net and served keep both sides of every request for the trail (netlog_test.go).
	started time.Time
	net     netLog
	served  *servedLog
}

// tail keeps the last bytes written to it.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (w *tail) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	if len(w.buf) > 4096 {
		w.buf = w.buf[len(w.buf)-4096:]
	}
	return len(p), nil
}

func (w *tail) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.buf)
}

// withoutDesktop is the environment without the desktop the tests run on. A headless Chrome needs none of it, but asks
// the session bus for the portal, the keyring and more, connects to the system bus, the accessibility bus and the
// display, and holds its requests until they answer, which on a loaded desktop took longer than a test waits (T-73,
// TestChromeAsksNothingOfTheDesktop). The buses get an address Chrome cannot read, not none: without one the D-Bus
// library looks for the session bus itself.
func withoutDesktop(environ []string) []string {
	var out []string
	for _, entry := range environ {
		switch name, _, _ := strings.Cut(entry, "="); name {
		case "DISPLAY", "AT_SPI_BUS_ADDRESS":
		default:
			out = append(out, entry)
		}
	}
	return append(out, "DBUS_SESSION_BUS_ADDRESS=disabled:", "DBUS_SYSTEM_BUS_ADDRESS=disabled:") // the last value counts
}

func start(t *testing.T) *browser {
	t.Helper()
	toChrome, weWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	fromChrome, chromeWrites, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// Not t.TempDir: helper processes keep writing after the main process ends, which would fail its cleanup.
	profile, err := os.MkdirTemp("", "underdoc-browsertest-")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(findChrome(t), "--headless=new", "--remote-debugging-pipe", "--no-first-run", "--lang=en-US", "--accept-lang=en-US",
		"--no-default-browser-check", "--disable-gpu", "--disable-extensions", "--disable-sync",
		"--disable-background-networking", "--disable-component-update", "--no-sandbox",
		"--user-data-dir="+profile, "--window-size=1280,900", "about:blank")
	cmd.Env = withoutDesktop(os.Environ())
	cmd.ExtraFiles = []*os.File{toChrome, chromeWrites} // Chrome reads fd 3 and writes fd 4
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stderr := &tail{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	_ = toChrome.Close()
	_ = chromeWrites.Close()
	b := &browser{t: t, out: weWrite, waiting: map[int]chan message{}, events: make(chan message, 4096), exited: exited, stderr: stderr,
		started: time.Now()}
	go func() {
		b.exitErr = cmd.Wait()
		close(exited)
	}()
	go func() {
		reader := bufio.NewReader(fromChrome)
		for {
			raw, err := reader.ReadBytes(0)
			if err != nil {
				close(b.events)
				return
			}
			var m message
			if json.Unmarshal(bytes.TrimSuffix(raw, []byte{0}), &m) != nil {
				continue
			}
			if m.ID != 0 {
				b.mu.Lock()
				answer := b.waiting[m.ID]
				delete(b.waiting, m.ID)
				b.mu.Unlock()
				if answer != nil {
					answer <- m
				}
				continue
			}
			b.net.note(m)
			select {
			case b.events <- m:
			default:
			}
		}
	}()
	t.Cleanup(func() {
		_ = weWrite.Close()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // the whole group: renderer, GPU, crash handler
		<-exited
		for range 20 {
			if os.RemoveAll(profile) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	return b
}

func (b *browser) call(method string, params, result any) {
	b.t.Helper()
	if err := b.request(method, params, result, 30*time.Second); err != nil {
		b.t.Fatal(err)
	}
}

// request is call that returns its error instead of failing the test, for the trail of a test that has failed already.
func (b *browser) request(method string, params, result any, patience time.Duration) error {
	b.mu.Lock()
	b.next++
	id := b.next
	answer := make(chan message, 1)
	b.waiting[id] = answer
	b.mu.Unlock()
	raw, _ := json.Marshal(params)
	m := message{ID: id, Method: method, Params: raw, SessionID: b.session}
	if method == "Target.createTarget" || method == "Target.attachToTarget" {
		m.SessionID = ""
	}
	encoded, _ := json.Marshal(m)
	sent := time.Now()
	if _, err := b.out.Write(append(encoded, 0)); err != nil {
		return fmt.Errorf("%s: %v; %s", method, err, b.why())
	}
	select {
	case r := <-answer:
		if r.Error != nil {
			return fmt.Errorf("%s: %s", method, r.Error.Message)
		}
		if result != nil {
			if err := json.Unmarshal(r.Result, result); err != nil {
				return fmt.Errorf("%s: %v", method, err)
			}
		}
	case <-time.After(patience):
		return fmt.Errorf("%s: no answer within %v (sent %s); %s", method, patience, at(sent, b.started), b.why())
	}
	return nil
}

// trailScript keeps the last console errors and warnings of the page and its uncaught errors, so a failed test can say
// what the page complained about (window.trail).
const trailScript = `(() => { const keep = (line) => { const t = window.trail || (window.trail = []); t.push(Math.round(performance.now()) + 'ms ' + line); if (t.length > 50) t.shift(); };
	for (const level of ['error', 'warn']) { const f = console[level]; console[level] = function () { keep(level + ': ' + [...arguments].map(String).join(' ')); return f.apply(this, arguments); }; }
	addEventListener('error', (e) => keep('uncaught: ' + (e.message || (e.target && (e.target.src || e.target.href)) || e.type)), true);
	addEventListener('unhandledrejection', (e) => keep('unhandled rejection: ' + String(e.reason))); })()`

// trail writes down, once a test has failed, where the page stood: its address, the start of the workspace's text and
// markup, the page's console trail and the requests on their way; with BROWSER_FAILURES=<folder> also a picture of the
// page (the CI keeps that folder as an artifact). A failing check names its symptom, the trail shows the state around it
// (Register 2026-11-19 and 2026-11-22: two failures that never came again and left only their one line).
func (b *browser) trail() {
	if !b.t.Failed() {
		return
	}
	// Both sides of the requests first: they need no answer from the page, which may be the one that hangs.
	b.t.Logf("trail of the requests (%s now):\n%s", at(time.Now(), b.started), b.net.report(b.started))
	if b.served != nil {
		b.t.Logf("trail of the server:\n%s", b.served.report(b.started))
	}
	var result struct {
		Result struct{ Value string }
	}
	script := `(() => { const root = document.querySelector('#root'); return 'address: ' + location.pathname + location.search +
		'\nrequests on their way: ' + window.inflight + '\ntext: ' + (root ? root.innerText.replace(/\s+/g, ' ').slice(0, 1500) : '-') +
		'\nmarkup: ' + (root ? root.outerHTML.slice(0, 4000) : document.documentElement.outerHTML.slice(0, 4000)) +
		'\nconsole: ' + ((window.trail || []).join('\n  ') || '-'); })()`
	if err := b.request("Runtime.evaluate", map[string]any{"expression": script, "returnByValue": true}, &result, 5*time.Second); err != nil {
		b.t.Logf("trail of the failed test: the page did not answer: %v", err)
		return
	}
	b.t.Logf("trail of the failed test:\n%s", result.Result.Value)
	folder := os.Getenv("BROWSER_FAILURES")
	if folder == "" {
		return
	}
	var shot struct{ Data string }
	if err := b.request("Page.captureScreenshot", map[string]any{"format": "png"}, &shot, 10*time.Second); err != nil {
		b.t.Logf("trail: no picture: %v", err)
		return
	}
	picture, err := base64.StdEncoding.DecodeString(shot.Data)
	if err == nil {
		name := strings.NewReplacer("/", "_", " ", "_").Replace(b.t.Name()) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36) + ".png"
		if err = os.MkdirAll(folder, 0o755); err == nil {
			err = os.WriteFile(filepath.Join(folder, name), picture, 0o644)
		}
		if err == nil {
			b.t.Logf("trail: picture %s", filepath.Join(folder, name))
		}
	}
	if err != nil {
		b.t.Logf("trail: no picture: %v", err)
	}
}

// why says whether Chrome still runs and what it wrote last, for a call it did not answer.
func (b *browser) why() string {
	state := "Chrome still runs"
	select {
	case <-b.exited:
		state = fmt.Sprintf("Chrome has ended (%v)", b.exitErr)
	default:
	}
	return state + "; the end of its stderr:\n" + b.stderr.String()
}

type findings struct {
	requests, failed, csp, errors []string
}

// collect reads events until the page has loaded and the network has been quiet for a while.
func (b *browser) collect() findings {
	b.t.Helper()
	var f findings
	loaded := false
	quiet := time.NewTimer(10 * time.Second)
	deadline := time.After(20 * time.Second)
	for {
		select {
		case m, open := <-b.events:
			if !open {
				b.t.Fatal("Chrome has ended")
			}
			if m.SessionID != b.session {
				continue
			}
			switch m.Method {
			case "Page.loadEventFired":
				loaded = true
				quiet.Reset(500 * time.Millisecond)
			case "Network.requestWillBeSent":
				var p struct{ Request struct{ URL string } }
				_ = json.Unmarshal(m.Params, &p)
				f.requests = append(f.requests, p.Request.URL)
			case "Network.loadingFailed":
				var p struct{ ErrorText, BlockedReason, Type string }
				_ = json.Unmarshal(m.Params, &p)
				f.failed = append(f.failed, fmt.Sprintf("%s %s %s", p.Type, p.ErrorText, p.BlockedReason))
			case "Network.responseReceived":
				var p struct {
					Response struct {
						URL    string
						Status int
					}
				}
				_ = json.Unmarshal(m.Params, &p)
				if p.Response.Status >= 400 {
					f.failed = append(f.failed, fmt.Sprintf("%d %s", p.Response.Status, p.Response.URL))
				}
			case "Log.entryAdded":
				var p struct {
					Entry struct{ Source, Level, Text string }
				}
				_ = json.Unmarshal(m.Params, &p)
				if p.Entry.Source == "security" || strings.Contains(p.Entry.Text, "Content Security Policy") {
					f.csp = append(f.csp, p.Entry.Text)
				} else if p.Entry.Level == "error" {
					f.errors = append(f.errors, p.Entry.Source+": "+p.Entry.Text)
				}
			case "Runtime.exceptionThrown":
				f.errors = append(f.errors, "exception: "+string(m.Params))
			}
		case <-quiet.C:
			if loaded {
				return f
			}
		case <-deadline:
			b.t.Fatal("the page does not finish loading")
		}
	}
}

func (b *browser) open(address string) findings {
	b.t.Helper()
	b.call("Page.navigate", map[string]any{"url": address}, nil)
	return b.collect()
}

// eval runs an expression in the page and returns its value as a string. The workspace draws itself in the background,
// so an expression that reaches for an element which is not there yet (a read of a property of null) is tried again until
// the element comes, within the same time as waitFor gives; any other exception fails at once.
func (b *browser) eval(expression string) string {
	b.t.Helper()
	deadline := time.Now().Add(evalPatience)
	for {
		var result struct {
			Result struct {
				Value any
			}
			ExceptionDetails *struct {
				Text      string
				Exception struct{ Description string }
			}
		}
		b.call("Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true}, &result)
		if result.ExceptionDetails == nil {
			return fmt.Sprint(result.Result.Value)
		}
		d := result.ExceptionDetails.Exception.Description
		if !notThereYet(d) || time.Now().After(deadline) {
			b.t.Fatalf("%s: %s %s", expression, result.ExceptionDetails.Text, d)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// evalPatience is how long the workspace may take to draw what a test reaches for, also under the load of other runs.
const evalPatience = 5 * time.Second

// notThereYet tells the exception of reaching into an element that is not on the page yet from any other one.
func notThereYet(description string) bool {
	return strings.HasPrefix(description, "TypeError: Cannot read properties of null") ||
		strings.HasPrefix(description, "TypeError: Cannot set properties of null") ||
		strings.Contains(description, "is not a function") && strings.Contains(description, "null")
}

// exists tells whether a selector matches an element, waiting for it as eval does.
func (b *browser) exists(selector string) bool {
	b.t.Helper()
	return b.waitFor(b.found(selector))
}

func (b *browser) press(key, code string, keyCode, modifiers int) {
	b.t.Helper()
	for _, kind := range []string{"keyDown", "keyUp"} {
		params := map[string]any{"type": kind, "key": key, "code": code, "windowsVirtualKeyCode": keyCode, "modifiers": modifiers}
		b.call("Input.dispatchKeyEvent", params, nil)
	}
}

func (b *browser) shot(name string) {
	b.t.Helper()
	folder := os.Getenv("BROWSER_SHOTS")
	if folder == "" {
		return
	}
	var result struct{ Data string }
	b.call("Page.captureScreenshot", map[string]any{"format": "png"}, &result)
	picture, err := base64.StdEncoding.DecodeString(result.Data)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, name+".png"), picture, 0o644); err != nil {
		b.t.Fatal(err)
	}
}

// A 1x1 PNG.
const pixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

func setup(t *testing.T) (*browser, string) {
	t.Helper()
	return setupWith(t, web.Options{DevUI: true}, nil)
}

// setupWithDatabase starts the handler with a throwaway PostgreSQL behind it.
func setupWithDatabase(t *testing.T) (*browser, string) {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	return setupWith(t, web.Options{DevUI: true, DB: database}, nil)
}

func setupWith(t *testing.T, options web.Options, extra map[string]string) (*browser, string) {
	t.Helper()
	dir := t.TempDir()
	picture, err := base64.StdEncoding.DecodeString(pixel)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"README.md": []byte("---\nid: start\ntitle: Start page\n---\n# Welcome\n\nSee [[plan]], [[missing]] and ![outside](https://example.com/a.png).\n\n" +
			"| Name | Value |\n|---|---:|\n| Height | 50 m |\n\n- [x] done\n- [ ] open\n\n> A quote.\n\n<script>window.injected = true</script>\n\n[bad](javascript:window.injected=true)\n"),
		"ops/net/plan.md": []byte("---\nid: plan\n---\n# Network plan\n\n![Map](map.png)\n\n## Devices\n\nRouter.\n\n## Übersicht\n\n```text\nrouter 192.0.2.1\n```\n\n[[start]]\n"),
		"ops/net/map.png": picture,
		"ops/plain.md":    []byte("No heading here.\n"),
	}
	for name, content := range extra {
		files[name] = []byte(content)
	}
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The persons of these tests are in ops, which may create spaces (B-3), unless a test brings a gate of its own.
	if options.GateClient == nil {
		gate, err := account.NewGate(account.GateConfig{Mode: account.GateHeader, SpacesRole: "ops", Tenants: options.Tenants == tenant.ModeMany})
		if err != nil {
			t.Fatal(err)
		}
		options.GateClient = gate
	}
	log := slog.New(slog.DiscardHandler)
	store := library.NewStore(folder.New(dir), log)
	if err := store.Refresh(); err != nil {
		t.Fatal(err)
	}
	handler, err := web.New(store, log, options)
	if err != nil {
		t.Fatal(err)
	}
	if options.Tenants == tenant.ModeMany {
		handler = gateOfTenants(handler, options)
	}
	served := &servedLog{}
	server := httptest.NewServer(served.wrap(handler))
	t.Cleanup(server.Close)

	b := start(t)
	b.served = served
	var target struct{ TargetID string }
	b.call("Target.createTarget", map[string]any{"url": "about:blank"}, &target)
	var session struct{ SessionID string }
	b.call("Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &session)
	b.session = session.SessionID
	for _, domain := range []string{"Page.enable", "Network.enable", "Log.enable", "Runtime.enable"} {
		b.call(domain, map[string]any{}, nil)
	}
	// Registered after start, so it runs before Chrome is stopped.
	b.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": trailScript}, nil)
	t.Cleanup(b.trail)
	// Without the cache every page loads its own assets, otherwise only the first would show an error.
	b.call("Network.setCacheDisabled", map[string]any{"cacheDisabled": true}, nil)
	// Every fetch of the page is counted while it runs, so a test can wait for the server to have answered (settled).
	// UNDERDOC_BROWSERTEST_JITTER_MS holds each answer back by a random time up to that many milliseconds, as a loaded host
	// answers: an answer that draws the workspace again then lands anywhere between two steps of the test, also between
	// the press and the release of a click, where it takes the button away (try 40; nightly-repeat 2026-11-24).
	jitter := 0
	if ms, err := strconv.Atoi(os.Getenv("UNDERDOC_BROWSERTEST_JITTER_MS")); err == nil && ms > 0 {
		jitter = ms
	}
	b.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `(() => { const f = window.fetch, jitter = ` + strconv.Itoa(jitter) + `; window.inflight = 0;
		window.fetch = function () { window.inflight++; const done = () => { window.inflight--; }; let p = f.apply(this, arguments);
			if (jitter) p = p.then((r) => new Promise((ok) => setTimeout(() => ok(r), Math.random() * jitter)));
			p.then(done, done); return p; }; })()`}, nil)
	// UNDERDOC_BROWSERTEST_LATENCY_MS adds a delay to every request, as a loaded host does: a test that waits a fixed time
	// for the server instead of for the state it needs fails with it (try 1500), a test that waits for the state does not.
	if ms, err := strconv.Atoi(os.Getenv("UNDERDOC_BROWSERTEST_LATENCY_MS")); err == nil && ms > 0 {
		b.call("Network.emulateNetworkConditions", map[string]any{"offline": false, "latency": ms, "downloadThroughput": -1, "uploadThroughput": -1}, nil)
	}
	// UNDERDOC_BROWSERTEST_CPU_SLOWDOWN makes the page that many times slower than the machine, as a starved one is.
	if n, err := strconv.Atoi(os.Getenv("UNDERDOC_BROWSERTEST_CPU_SLOWDOWN")); err == nil && n > 1 {
		b.call("Emulation.setCPUThrottlingRate", map[string]any{"rate": n}, nil)
	}
	// UNDERDOC_BROWSERTEST_ANIMATION_SLOWDOWN plays the animations of the page that many times slower, as a renderer does
	// that is starved or paged out: they end later on the wall clock. A test that waits a fixed time for a slide to end
	// fails with it (try 3), a test that waits until the slide has ended (slid) does not.
	if n, err := strconv.Atoi(os.Getenv("UNDERDOC_BROWSERTEST_ANIMATION_SLOWDOWN")); err == nil && n > 1 {
		b.call("Animation.setPlaybackRate", map[string]any{"playbackRate": 1 / float64(n)}, nil)
	}
	// UNDERDOC_BROWSERTEST_STALL_MS stalls the test between two pointer events, as a host does whose processes are starved
	// (the page's own clock runs on): a test that reads a dwell on the wall clock fails with it (try 400), a test that
	// holds the page's clock (freezeClock) does not.
	if ms, err := strconv.Atoi(os.Getenv("UNDERDOC_BROWSERTEST_STALL_MS")); err == nil && ms > 0 {
		b.stall = time.Duration(ms) * time.Millisecond
	}
	b.signIn(true)
	return b, server.URL
}

// freezeClock stops Date.now() of the page, where the app measures how long the pointer waited (the dwell): a check
// "not yet" then does not depend on how fast the test is. advanceClock lets that time pass at once.
func (b *browser) freezeClock() {
	b.t.Helper()
	b.eval(`(() => { const now = Date.now(); window.frozenAt = now; Date.now = () => window.frozenAt; return now; })()`)
}

func (b *browser) advanceClock(ms int) {
	b.t.Helper()
	b.eval(`(() => { window.frozenAt += ` + strconv.Itoa(ms) + `; return window.frozenAt; })()`)
}

// gateOfTenants stands in for the gate of many tenants (T-45, TinySesam's ADR-20): like its proxy, it names the tenant of
// the host of each request in Remote-Tenant, whatever the request sent. Chrome's extra headers are the same on every
// host, so they cannot carry it. The hoster host is the tenant hoster, <id>.<domain> the tenant id, any other host Main.
func gateOfTenants(next http.Handler, options web.Options) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		named := tenant.Main
		switch sub, ok := strings.CutSuffix(host, "."+options.TenantDomain); {
		case options.HosterHost != "" && host == options.HosterHost:
			named = tenant.Hoster
		case ok && options.TenantDomain != "" && sub != "" && !strings.Contains(sub, "."):
			named = sub
		}
		r.Header.Set("Remote-Tenant", named)
		next.ServeHTTP(w, r)
	})
}

// signIn sets the headers the gate in front would set, on every request of the browser.
func (b *browser) signIn(on bool) {
	b.t.Helper()
	headers := map[string]string{}
	if on {
		headers = map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "anna", "Remote-Id": "1007", "Remote-Name": "Anna Berg", "Remote-Email": "anna@example.com", "Remote-Groups": "ops"}
	}
	b.call("Network.setExtraHTTPHeaders", map[string]any{"headers": headers}, nil)
}

type box struct{ X, Y, Left, Right, Top, Bottom, Width float64 }

// rect returns where an element is on the screen, for real pointer input.
func (b *browser) rect(selector string) box {
	b.t.Helper()
	b.exists(selector)
	// The workspace may draw anew between finding and measuring: the mark of a probe goes back on in the same step.
	again := ""
	if b.marked.selector != "" && selector == b.marked.selector+"[data-probe]" {
		again = `if (!document.querySelector(` + strconv.Quote(selector) + `)) { ` + b.mark() + ` } `
	}
	raw := b.eval(`JSON.stringify((() => { ` + again + `const r = document.querySelector(` + strconv.Quote(selector) + `).getBoundingClientRect();
		return {X: r.left + r.width / 2, Y: r.top + r.height / 2, Left: r.left, Right: r.right, Top: r.top, Bottom: r.bottom, Width: r.width}; })())`)
	var r box
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		b.t.Fatalf("%s: %s", selector, raw)
	}
	return r
}

// mouse sends one real pointer event, as a hand on a mouse would.
func (b *browser) mouse(kind string, x, y float64, clicks int, modifiers int) {
	b.t.Helper()
	if kind == "mouseMoved" {
		time.Sleep(b.stall)
	}
	button, buttons := "none", 0
	if kind != "mouseMoved" {
		button = "left"
	}
	if kind == "mousePressed" {
		buttons = 1
	}
	b.call("Input.dispatchMouseEvent", map[string]any{"type": kind, "x": x, "y": y, "button": button, "buttons": buttons, "clickCount": clicks, "modifiers": modifiers}, nil)
}

// waitFor polls an expression until it is true, since a swap of the window loads in the background.
func (b *browser) waitFor(expression string) bool {
	b.t.Helper()
	for deadline := time.Now().Add(evalPatience); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if b.eval(expression) == "true" {
			return true
		}
	}
	return false
}

// settled waits until no request of the page is on its way: what a drop, a click or a menu entry sends is answered, so
// that reloading the page next shows what the server kept. A fixed pause instead fails on a loaded host.
//
// A save of the editor is several requests one after another (the page, then each block), and between two of them, while
// the answer of the first is read, none is on its way: counting requests alone let a test go on in that gap, before the
// change reached the server, so it read the version before (TestAPastedTextNotesWhereItCameFrom, PR #205, 2026-11-24).
// It waits for the editors as well, closed ones included.
func (b *browser) settled() {
	b.t.Helper()
	if !b.waitFor(`window.inflight === 0 && !(window.UnderDocEditor && window.UnderDocEditor.busy())`) {
		b.t.Fatalf("requests are still on their way: %s, an editor saving: %s", b.eval(`window.inflight`),
			b.eval(`String(!!(window.UnderDocEditor && window.UnderDocEditor.busy()))`))
	}
}

// settingsSent waits until the workspace has sent its settings to the account, which it does a moment after a change. A test
// that leaves the page before has the next page start from the older settings.
func (b *browser) settingsSent() {
	b.t.Helper()
	if !b.waitFor(`sentSettings !== null && sentSettings === localStorage.getItem('ud.workspace')`) {
		b.t.Fatal("the settings did not go to the server")
	}
}

// ready waits until the workspace has drawn itself and, on the address of a page, has loaded that page.
func (b *browser) ready(title string) {
	b.t.Helper()
	// On a phone the head of the document stands at the start of the page, inside its section (T-105).
	check := `!!document.querySelector('#root .workspace-main > header > h1, #root .workspace-main > section > header > h1, #root [aria-label=Nav1]')`
	if title != "" {
		check += ` && document.querySelector('.workspace-main > header > h1, .workspace-main > section > header > h1')?.textContent === ` + strconv.Quote(title) + ` && !/^(Loading|This page could not)/.test(document.querySelector('article.typeset')?.textContent.trim())`
	}
	if !b.waitFor(check) {
		// The state of the document says whether its loading hung or failed (Register 2026-11-19, TestBlocksAreAligned).
		b.t.Fatalf("the workspace did not show %q: %s", title, b.eval(`document.querySelector('.workspace-main > header > h1, .workspace-main > section > header > h1')?.textContent + ' | ' + location.pathname +
			' | article: ' + (document.querySelector('article.typeset')?.textContent.trim().slice(0, 120) || '-') +
			' | document: ' + (() => { try { const d = D[at(S.focus).d]; return d ? JSON.stringify({t: d.t, sid: d.sid, loading: !!d.loading, loaded: !!d.loaded, blocks: d.blocks ? d.blocks.length : null}) : 'none'; } catch (e) { return String(e); } })()`))
	}
}

// probe marks the first element of a selector with exactly this text, so a test needs no ID of the workspace. The
// workspace may redraw the element after that and drop the mark; rect and exists mark it again.
func probe(b *browser, selector, text string) string {
	b.t.Helper()
	b.marked.selector, b.marked.text = selector, text
	b.waitFor(`[...document.querySelectorAll(` + strconv.Quote(selector) + `)].some(n => n.textContent.trim() === ` + strconv.Quote(text) + `)`)
	b.eval(b.mark())
	return selector + "[data-probe]"
}

// mark is the script that puts the mark of the last probe on its element.
func (b *browser) mark() string {
	return `document.querySelectorAll('[data-probe]').forEach(n => n.removeAttribute('data-probe')); [...document.querySelectorAll(` + strconv.Quote(b.marked.selector) + `)].find(n => n.textContent.trim() === ` + strconv.Quote(b.marked.text) + `)?.setAttribute('data-probe', '')`
}

// found tells whether a selector matches an element now; of the last probe it first puts the mark back.
func (b *browser) found(selector string) string {
	if b.marked.selector != "" && selector == b.marked.selector+"[data-probe]" {
		return `(() => { if (!document.querySelector(` + strconv.Quote(selector) + `)) { ` + b.mark() + ` } return !!document.querySelector(` + strconv.Quote(selector) + `); })()`
	}
	return `!!document.querySelector(` + strconv.Quote(selector) + `)`
}

// clickPoint is where clickOn clicks: the middle of an element. It fails for a point outside the window or cut off by
// a scrolling box around the element, where a click would go into the void and the test would fail far from the cause.
func (b *browser) clickPoint(selector string) (box, error) {
	b.t.Helper()
	r := b.rect(selector)
	again := ""
	if b.marked.selector != "" && selector == b.marked.selector+"[data-probe]" {
		again = `if (!document.querySelector(` + strconv.Quote(selector) + `)) { ` + b.mark() + ` } `
	}
	cut := b.eval(`(() => { ` + again + `let e = document.querySelector(` + strconv.Quote(selector) + `);
		const r = e.getBoundingClientRect(), x = r.left + r.width / 2, y = r.top + r.height / 2;
		if (x < 0 || y < 0 || x >= innerWidth || y >= innerHeight) return 'the window of ' + innerWidth + 'x' + innerHeight;
		/* A box clips what it contains: an absolute element only from its positioned box up, a fixed one by none. */
		for (let at = getComputedStyle(e).position; e.parentElement && e.parentElement !== document.body && at !== 'fixed';) {
			e = e.parentElement;
			const s = getComputedStyle(e);
			if (at === 'absolute' && s.position === 'static') continue;
			at = s.position;
			if (s.overflowX === 'visible' && s.overflowY === 'visible') continue;
			const c = e.getBoundingClientRect();
			if (x < c.left || x > c.right || y < c.top || y > c.bottom) return 'the scrolling box <' + e.tagName.toLowerCase() + ' class="' + e.className + '">';
		}
		return ''; })()`)
	if cut != "" {
		return r, fmt.Errorf("%s is out of view, the click at (%.0f, %.0f) would miss it: outside %s", selector, r.X, r.Y, cut)
	}
	return r, nil
}

// clickOn clicks the middle of an element with the real mouse.
func (b *browser) clickOn(selector string, clicks int) {
	b.t.Helper()
	if !b.exists(selector) {
		b.t.Fatalf("%s is not on the page; nav2: %s; nav3: %s", selector, b.eval(`document.querySelector('[aria-label=Nav2]')?.innerText.replace(/\s+/g, ' ')`), b.eval(`[...document.querySelectorAll('[aria-label=Nav3] [data-id]')].map(n => n.dataset.id).join(' ')`))
	}
	r, err := b.clickPoint(selector)
	if err != nil {
		b.t.Fatal(err)
	}
	b.mouse("mouseMoved", r.X, r.Y, 0, 0)
	for n := 1; n <= clicks; n++ {
		b.mouse("mousePressed", r.X, r.Y, n, 0)
		b.mouse("mouseReleased", r.X, r.Y, n, 0)
	}
}

func TestEveryPageIsClean(t *testing.T) {
	b, base := setup(t)
	own, _ := url.Parse(base)
	for name, c := range map[string]struct{ target, title string }{
		"home":    {"/", "Start page"},
		"start":   {"/o/start", "Start page"},
		"plan":    {"/o/plan", "Network plan"},
		"plain":   {"/o/~ops/plain.md", "plain"},
		"folder":  {"/f/ops", ""},
		"profile": {"/profile", ""},
		"gallery": {"/dev/ui", ""},
	} {
		f := b.open(base + c.target)
		b.ready(c.title)
		if len(f.requests) < 4 {
			t.Errorf("%s: only %d requests, the collection is broken", name, len(f.requests))
		}
		for _, request := range f.requests {
			u, err := url.Parse(request)
			if err != nil || (u.Scheme != "data" && u.Host != own.Host) {
				t.Errorf("%s: request to a foreign origin: %s", name, request)
			}
		}
		for _, list := range [][]string{f.failed, f.csp, f.errors} {
			for _, entry := range list {
				t.Errorf("%s: %s", name, entry)
			}
		}
		// An image may still be on its way under load: wait for all of them, then name any that failed.
		b.waitFor(`[...document.images].every(i => i.complete)`)
		if got := b.eval(`[...document.images].filter(i => !i.complete || !i.naturalWidth).map(i => i.src).join()`); got != "" {
			t.Errorf("%s: images did not load: %s", name, got)
		}
		if got := b.eval(`getComputedStyle(document.body).fontFamily`); !strings.Contains(got, "Inter") {
			t.Errorf("%s: the stylesheet did not apply, font is %q", name, got)
		}
		// A font loads when the first text needs it, which can be after the page is drawn: wait for it, then name it if it is missing.
		if !b.waitFor(`document.fonts.check('15px Inter')`) {
			t.Errorf("%s: the font did not load", name)
		}
		// The look of the mockup comes from C22 under its root class: the sizes of the approved mockup.
		if c.title == "" {
			b.shot(name)
			continue
		}
		if got := b.eval(`getComputedStyle(document.querySelector('[aria-label=Nav3] li > div') || document.body).height + ' ' + getComputedStyle(document.querySelector('[aria-label=Nav3] li > div > button:not([data-toggle])') || document.body).fontSize`); got != "30px 14px" {
			t.Errorf("%s: a row of nav3 is %s, the mockup has 30px 14px", name, got)
		}
		if got := b.eval(`document.documentElement.scrollWidth > innerWidth || document.body.scrollHeight > innerHeight`); got != "false" {
			t.Errorf("%s: the page itself scrolls, only the columns should", name)
		}
		b.shot(name)
	}
}

func TestNothingWithoutTheGate(t *testing.T) {
	b, base := setup(t)
	b.signIn(false)
	b.open(base + "/o/plan")
	if got := b.eval(`document.querySelector('h1').textContent`); got != "Not signed in" {
		t.Errorf("without the gate: %q", got)
	}
	if got := b.eval(`document.body.textContent.includes('Router')`); got != "false" {
		t.Error("content showed without the gate")
	}
	b.shot("signed-out")
}

func TestMarkdownCannotRunScripts(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/o/start")
	b.ready("Start page")
	if got := b.eval(`String(window.injected)`); got != "undefined" {
		t.Errorf("a script from Markdown ran: %s", got)
	}
	if got := b.eval(`document.querySelectorAll('article.typeset table').length + ' ' + document.querySelectorAll('article script, article a[href^="javascript"], article img[src^="http"]').length`); got != "1 0" {
		t.Errorf("the table should show and nothing dangerous: %s", got)
	}
}

func TestCSPReallyBlocks(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/o/start")
	b.ready("Start page")
	// The control for the clean pages above: an inline script injected here must be stopped and reported.
	b.eval(`(() => { const s = document.createElement('script'); s.textContent = 'window.ran = true'; document.head.append(s); })()`)
	if got := b.eval(`String(window.ran)`); got != "undefined" {
		t.Error("the CSP let an inline script run")
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case m := <-b.events:
			if m.Method == "Log.entryAdded" && strings.Contains(string(m.Params), "Content Security Policy") {
				return
			}
		case <-deadline:
			t.Fatal("the violation was not reported, so the clean pages above prove nothing")
		}
	}
}

// Titles, descriptions, tags and folder names come from files and from people: the workspace shows them as text,
// wherever it shows them.
func TestNamesStayText(t *testing.T) {
	b, base := setupWith(t, web.Options{DevUI: true}, map[string]string{
		// The slash of </i> makes a folder inside a folder: the name of the outer one is <i class="x1">evil<.
		`<i class="x1">evil</i>/page.md`: "---\nid: evil\ntitle: '<b class=\"x2\">Bold</b>'\ndescription: '<u class=\"x3\">desc</u>'\ntags: ['<s class=\"x4\">tag</s>']\n---\nSome evil text.\n",
	})
	b.open(base + "/o/evil")
	b.ready(`<b class="x2">Bold</b>`)
	b.eval(`[...document.querySelectorAll('[aria-label=Nav2] .workspace-item')].find(n => n.textContent.includes('evil')).setAttribute('data-probe', '')`)
	b.clickOn(`[aria-label=Nav2] [data-probe]`, 1)
	b.clickOn(`[aria-label=Nav3] section > header > a`, 1)
	if !b.waitFor(`location.pathname === "/f/%3Ci%20class%3D%22x1%22%3Eevil%3C"`) {
		t.Errorf("the address of the folder: %s", b.eval(`location.pathname`))
	}
	b.clickOn(`[data-act="gear"]`, 1)
	b.eval(`(() => { const f = document.getElementById('search'); f.value = 'evil'; f.dispatchEvent(new Event('input', {bubbles: true})); })()`)
	time.Sleep(600 * time.Millisecond)
	if got := b.eval(`document.querySelectorAll('.x1, .x2, .x3, .x4').length`); got != "0" {
		t.Errorf("%s names became markup: %s", got, b.eval(`[...document.querySelectorAll('.x1, .x2, .x3, .x4')].map(n => n.parentElement.outerHTML.slice(0, 160)).join(' || ')`))
	}
	b.shot("names-stay-text")
}

// On a phone the workspace keeps the layout of the mockup for phones: nav1 at the side, the window readable (T-10).
func TestWorkspaceOnAPhone(t *testing.T) {
	b, base := setup(t)
	b.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 390, "height": 844, "deviceScaleFactor": 1, "mobile": true}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	if got := b.eval(`document.documentElement.scrollWidth > innerWidth`); got != "false" {
		t.Error("the page scrolls sideways on a phone")
	}
	if got := b.eval(`document.querySelector('article.typeset').getBoundingClientRect().width > 250`); got != "true" {
		t.Error("the window is too narrow to read")
	}
	b.shot("phone")
}

// A click on an entry in nav3 opens it, the address follows; a double click unfolds a folder (ADR-17).
func TestClickOpensDoubleClickUnfolds(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.clickOn(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "plain"), 1)
	b.ready("plain")
	if got := b.eval(`location.pathname`); got != "/o/~ops/plain.md" {
		t.Errorf("the address did not follow: %s", got)
	}
	plan := `[...document.querySelectorAll('[aria-label=Nav3] li > div > button:not([data-toggle])')].some(n => n.textContent === 'Network plan')`
	if got := b.eval(plan); got != "true" {
		t.Fatal("the open page should show where it is")
	}
	b.clickOn(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "net"), 2)
	if !b.waitFor(`!` + plan) {
		t.Error("a double click should fold the folder")
	}
	b.clickOn(probe(b, `[aria-label=Nav3] li > div > button:not([data-toggle])`, "net"), 2)
	if !b.waitFor(plan) {
		t.Error("a second double click should unfold it again")
	}
	b.eval(`history.back()`)
	b.ready("plain")
}

// A link inside a page opens its target in the window, as a click in the list does.
func TestLinksInAPageStayInTheWorkspace(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/o/start")
	b.ready("Start page")
	b.eval(`window.sameLoad = true`)
	b.clickOn(`article.typeset a[href="/o/plan"]`, 1)
	b.ready("Network plan")
	if got := b.eval(`location.pathname + ' ' + window.sameLoad`); got != "/o/plan true" {
		t.Errorf("the link left the workspace: %s", got)
	}
}

// The search field finds what the server knows, also pages that are not loaded yet.
func TestSearch(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/o/start")
	b.ready("Start page")
	b.press("/", "Slash", 191, 0)
	if got := b.eval(`document.activeElement.id`); got != "search" {
		t.Errorf("/ should focus the search: %q", got)
	}
	// Only the page that is not loaded yet has this word, so only the server can find it.
	b.call("Input.insertText", map[string]any{"text": "Übersicht"}, nil)
	if !b.waitFor(`document.getElementById('sres')?.textContent.includes('Network plan')`) {
		t.Fatalf("the server hit is missing: %s", b.eval(`document.querySelector('main, #root').textContent.slice(0, 300)`))
	}
	if got := b.eval(`!!document.querySelector('mark')`); got != "true" {
		t.Error("the hit should mark the word")
	}
	b.shot("search")
}

// The theme follows the system until it is set (ADR-16).
func TestDarkModeFollowsTheSystem(t *testing.T) {
	b, base := setup(t)
	b.call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": "dark"}}}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	if got := b.eval(`document.documentElement.classList.contains('dark') && getComputedStyle(document.body).backgroundColor !== 'rgb(255, 255, 255)'`); got != "true" {
		t.Error("the system asks for dark")
	}
	b.shot("dark")
	b.call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": "light"}}}, nil)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	if got := b.eval(`document.documentElement.classList.contains('dark')`); got != "false" {
		t.Error("the system asks for light")
	}
}

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// New in nav2 asks for the name of a collection at the top, numbered, and with whom to share it: by default with nobody,
// so it is its maker's alone (ADR-29, 2026-11-19). Enter makes it, Escape makes nothing.
func TestNewCollectionByHand(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	if got := b.eval(`[...document.querySelectorAll('[aria-label=Nav2] button')].some(n => n.textContent.trim() === 'My notes')`); got != "true" {
		t.Fatal("the private notes of the account are missing")
	}
	newIn := func() {
		b.clickOn(`[aria-label=Nav2] [data-act="addmenu"][data-id="n2"]`, 1)
		if !b.waitFor(`document.activeElement?.dataset?.nfilter !== undefined`) {
			t.Fatalf("the filter of New did not get the focus: %q", b.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
		}
		b.clickOn(probe(b, `[data-menu="new"] [role="menuitem"]`, "Collection"), 1)
		if !b.waitFor(`document.getElementById('udrights')?.open && document.activeElement?.dataset?.newTitle !== undefined`) {
			t.Fatalf("the dialog does not ask for the name: %q", b.eval(`document.activeElement?.outerHTML.slice(0, 120)`))
		}
	}
	// The people for the step Share with come after the dialog opens; they are held back here, so drawing them again must
	// keep the name focused and selected (in the CI of #92 it lost the focus, and what was typed went nowhere).
	b.call("Fetch.enable", map[string]any{"patterns": []any{map[string]any{"urlPattern": "*/api/people", "requestStage": "Request"}}}, nil)
	newIn()
	selected := `[document.activeElement.value, document.activeElement.selectionStart, document.activeElement.selectionEnd].join('|')`
	if got := b.eval(selected); got != "New collection (1)|0|18" {
		t.Errorf("the first new collection is numbered, its name selected: %q", got)
	}
	var held struct{ RequestID string }
	if err := json.Unmarshal(b.waitEvent("Fetch.requestPaused"), &held); err != nil {
		t.Fatal(err)
	}
	b.call("Fetch.continueRequest", map[string]any{"requestId": held.RequestID}, nil)
	b.call("Fetch.disable", map[string]any{}, nil)
	if !b.waitFor(`!!document.querySelector('#udrights [data-share-step] .combobox [role=group] [role=option][data-value^="person:"]')`) {
		t.Fatalf("the people came: %s", b.eval(`document.getElementById('udrights').innerHTML.slice(0, 300)`))
	}
	if got := b.eval(selected); got != "New collection (1)|0|18" {
		t.Errorf("drawn again with the people, the name keeps its focus and selection: %q", got)
	}
	if got := b.eval(`!!document.querySelector('#udrights [data-only-me]') && document.querySelector('#udrights [data-share-step] .combobox > input[name="who"]')?.value === 'tenant:'`); got != "true" {
		t.Errorf("the step Share with starts with only me: %s", b.eval(`document.getElementById('udrights').innerText`))
	}
	b.typeText("Operations")
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(`!document.getElementById('udrights').open && [...document.querySelectorAll('[aria-label=Nav2] .workspace-item > span')].some(n => n.textContent === 'Operations')`) {
		t.Fatalf("Enter makes it: %s", b.eval(`document.querySelector('[aria-label=Nav2]').innerText.replace(/\s+/g, ' ')`))
	}
	b.rightClickOn(probe(b, `[aria-label=Nav2] [data-act="coll"]`, "Operations"))
	if got := b.eval(`[...document.querySelectorAll('[data-cm-panel] button')].find(n => n.textContent.trim() === 'Delete')?.disabled`); got != "false" {
		t.Errorf("a collection just made is one's own: Delete is offered at once, got %q", got)
	}
	b.press("Escape", "Escape", 27, 0)
	// Escape in the dialog makes nothing.
	newIn()
	if !b.waitFor(`document.activeElement?.value === "New collection (1)"`) {
		t.Fatalf("the free number again: %q", b.eval(`document.activeElement?.value`))
	}
	b.typeText("Not made")
	b.press("Escape", "Escape", 27, 0)
	if !b.waitFor(`!document.getElementById('udrights').open`) {
		t.Fatal("Escape closes the dialog")
	}
	b.shot("new-collection")
	b.settled()
	b.open(base + "/o/plan")
	b.ready("Network plan")
	if got := b.eval(`[...document.querySelectorAll('[aria-label=Nav2] .workspace-item > span')].map(n => n.textContent).filter(n => n === 'Operations' || n === 'Not made' || n.startsWith('New collection')).sort().join(', ')`); got != "Operations" {
		t.Errorf("the database keeps the one made: %q", got)
	}
}

// New is one menu in groups, and typing filters it: arrows move the choice, Enter takes it.
func TestNewMenuFilters(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	visible := `[...document.querySelectorAll('[data-menu="new"] [role="menuitem"]')].filter(n => n.offsetParent).map(n => n.textContent.trim()).join(', ')`
	b.clickOn(`[aria-label=Nav2] [data-act="addmenu"][data-id="n2"]`, 1)
	if got := b.eval(`[...document.querySelectorAll('[data-menu="new"] [role="heading"]')].map(n => n.textContent).join(', ')`); got != "Make, Set apart, Bring in" {
		t.Errorf("the groups of New in nav2: %q", got)
	}
	b.shot("new-menu-nav2")
	if got := b.eval(visible); got != "Collection, Line, Space, Import, Link" {
		t.Errorf("what New in nav2 offers: %q", got)
	}
	if got := b.eval(`(() => { const s = getComputedStyle(document.activeElement); return document.activeElement.dataset.nfilter !== undefined && s.outlineStyle + ' ' + s.borderTopWidth; })()`); got != "none 0px" {
		t.Errorf("the filter has no box of its own: %q", got)
	}
	b.typeText("spa")
	if got := b.eval(visible); got != "Space" {
		t.Errorf("typing filters: %q", got)
	}
	before := b.eval(`document.querySelectorAll('#clist [data-deco][data-deco="space"]').length`)
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(`!document.querySelector('[data-menu="new"]') && document.querySelectorAll('#clist [data-deco][data-deco="space"]').length === ` + before + ` + 1 && document.querySelector('#clist').lastElementChild.dataset.deco === 'space'`) {
		t.Errorf("Enter adds a space at the end of nav2: %q", b.eval(`[...document.querySelectorAll('#clist > *')].map(n => n.dataset.deco || n.dataset.favid).join(' ')`))
	}
	b.clickOn(`[aria-label=Nav2] [data-act="addmenu"][data-id="n2"]`, 1)
	b.typeText("zzz")
	if got := b.eval(visible); got != "" {
		t.Errorf("nothing matches: %q", got)
	}
	b.press("Escape", "Escape", 27, 0)
	if !b.waitFor(`!document.querySelector('[data-menu="new"]')`) {
		t.Error("Escape closes New")
	}

	team := makeTeam(b)
	b.open(base + "/o/" + team)
	b.ready("Team")
	b.clickOn(`section > header[data-cdrop="`+team+`"] .btn`, 1)
	if got := b.eval(`[...document.querySelectorAll('[data-menu="new"] [role="heading"]')].map(n => n.textContent).join(', ')`); got != "From a template, Tables, Databases, Records, Boards and lists, Media, Organize, Set apart, Bring in" {
		t.Errorf("New in a collection, in blocks: %q", got)
	}
	b.shot("new-menu-blocks")
	if got := b.eval(`(() => { const m = document.querySelector('[data-menu="new"] [role="menu"]'); return [getComputedStyle(m).scrollbarWidth !== 'none', m.scrollHeight > m.clientHeight].join(' '); })()`); got != "true true" {
		t.Errorf("the long list of New shows its scrollbar: %q", got)
	}
	// A page first, then the templates a page can start from (M-8), then tables.
	if got := b.eval(`[...document.querySelectorAll('[data-menu="new"] [role="menuitem"]')].slice(0, 8).map(n => n.dataset.filter).join(', ')`); got != "Page, Meeting notes, How-to, Runbook, Decision, Rules for agents, Table, Excel file" {
		t.Errorf("what is needed most comes first: %q", got)
	}
	b.typeText("lin")
	b.shot("new-menu-filtered")
	if got := b.eval(visible); got != "Line, Link" {
		t.Errorf("New in a collection, filtered: %q", got)
	}
	b.press("ArrowDown", "ArrowDown", 40, 0)
	if got := b.eval(`document.querySelector('[data-menu="new"] .active')?.textContent.trim()`); got != "Line" {
		t.Errorf("the arrow skips what is not built: %q", got)
	}
	b.press("Enter", "Enter", 13, 0)
	if !b.waitFor(`document.querySelectorAll('[aria-label=Nav3] li > div[data-deco]').length === 1`) {
		t.Fatal("Enter adds a line to the collection")
	}
	if got := b.eval(`[...document.querySelectorAll('[aria-label=Nav3] section > header[data-cdrop="` + team + `"] + ul > li > div')].map(n => n.dataset.deco || n.querySelector(':scope > button:not([data-toggle])')?.textContent.trim()).join(' ')`); got != "A B C line" {
		t.Errorf("the line is at the end: %q", got)
	}
}

// typeText types into the element that has the focus, as a keyboard would.
func (b *browser) typeText(text string) {
	b.t.Helper()
	b.call("Input.insertText", map[string]any{"text": text}, nil)
}

// A new page opens in the editor, ready to write; what is written becomes blocks, one per paragraph, and reading shows
// them with their handles (ADR-21).
func TestANewPageOpensInTheEditor(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`window.made = null; fetch('/api/collections', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{"title":"Team"}'}).then(r => r.json()).then(j => { window.made = j.id; })`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the collection for the test was not made")
	}
	team := b.eval(`window.made`)
	b.open(base + "/o/" + team)
	b.ready("Team")

	b.clickOn(`section > header[data-cdrop="`+team+`"] .btn`, 1)
	b.clickOn(`[data-menu="new"] [data-act="add"][data-id="page"]`, 1)
	if !b.waitFor(`document.activeElement?.classList.contains('cm-content') && !!document.querySelector('[data-edbar]')`) {
		t.Fatalf("a new page opens in the editor, ready to write: %q", b.eval(`document.activeElement?.outerHTML.slice(0, 160)`))
	}
	page := b.eval(`location.pathname.slice(3)`)
	b.typeKeys("## Switches\n\nTwo in the rack.")
	if !b.waitFor(`EDS[at(0).d]?.ed.text() === '<!-- block b1 -->\n## Switches\n\n<!-- block b2 -->\nTwo in the rack.' && document.querySelector('[data-edstatus]')?.textContent === 'Saved'`) {
		t.Fatalf("the page was not saved as two blocks: %q", b.eval(`EDS[at(0).d]?.ed.text()`))
	}
	b.shot("edit-new-page")
	b.clickOn(`[data-act="edit"]`, 1)
	if !b.waitFor(`!!document.querySelector('article.typeset h2') && !!document.querySelector('article.typeset [data-block="b2"] p') && !document.querySelector('.cm-editor')`) {
		t.Fatalf("the view shows the blocks: %s", b.eval(`document.querySelector('article.typeset')?.innerHTML.slice(0, 300)`))
	}
	if got := b.eval(`document.querySelector('article.typeset [data-block="b2"] > .editor-handle > button')?.title + ' ' + !document.querySelector('article.typeset [data-act="blocklink"]')`); got != "Block #b2: address, editing, comments true" {
		t.Errorf("a block has its handle, to embed it by, and no chip of its own: %q", got)
	}
	b.open(base + "/o/" + page)
	b.ready("New page")
	if got := b.eval(`document.querySelector('article.typeset h2')?.textContent + ' | ' + document.querySelector('article.typeset [data-block="b2"]')?.textContent.trim()`); got != "Switches | Two in the rack." {
		t.Errorf("both blocks are kept: %q", got)
	}
	b.clickOn(`[data-act="gear"]`, 1)
	// Each block was made with its text: one version each, newest first.
	if !b.waitFor(`[...document.querySelectorAll('aside[data-drawer] [data-facts] dd')].map(dd => (dd.textContent.match(/#b\d+ \S+/) || [''])[0]).filter(Boolean).join(', ') === '#b2 Two, #b1 ##'`) {
		t.Errorf("the versions list both blocks: %s", b.eval(`document.querySelector('aside[data-drawer]')?.innerText.replace(/\s+/g, ' ')`))
	}
}

func TestBlockTextStaysText(t *testing.T) {
	b, base := setupWithDatabase(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`window.made = null; (async () => {
		const json = {'Content-Type': 'application/json'};
		const team = await (await fetch('/api/collections', {method: 'POST', headers: json, body: '{"title":"Team"}'})).json();
		const page = await (await fetch('/api/pages', {method: 'POST', headers: json, body: JSON.stringify({title: 'Tricky', parent: team.id})})).json();
		await fetch('/api/pages/' + page.id + '/blocks', {method: 'POST', headers: json, body: JSON.stringify({md: '</textarea><b id="escaped">x</b> & <i>'})});
		window.made = page.id;
	})()`)
	if !b.waitFor(`!!window.made`) {
		t.Fatal("the page for the test was not made")
	}
	b.open(base + "/o/" + b.eval(`window.made`))
	b.ready("Tricky")
	b.clickOn(`[data-act="edit"]`, 1)
	if !b.waitFor(`!!document.querySelector('.cm-editor .cm-line')`) {
		t.Fatal("no editor")
	}
	if got := b.eval(`(document.getElementById('escaped') ? 'markup ' : '') + EDS[at(0).d].ed.text()`); got != `<!-- block b1 -->`+"\n"+`</textarea><b id="escaped">x</b> & <i>` {
		t.Errorf("the Markdown of a block is its text in the editor, never markup: %q", got)
	}
	if got := b.eval(`[...document.querySelectorAll('.cm-editor .cm-line')].map(l => l.textContent).join('|')`); got != `</textarea><b id="escaped">x</b> & <i>` {
		t.Errorf("the editor shows it as text: %q", got)
	}
}

// typeKeys types key by key, unlike typeText: every character is a keyDown with its text, a newline is Enter. Input
// rules of an editor see what a keyboard would send.
func (b *browser) typeKeys(text string) {
	b.t.Helper()
	for _, r := range text {
		if r == '\n' {
			for _, kind := range []string{"keyDown", "keyUp"} {
				params := map[string]any{"type": kind, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}
				if kind == "keyDown" {
					params["text"] = "\r"
				}
				b.call("Input.dispatchKeyEvent", params, nil)
			}
			continue
		}
		ch := string(r)
		down := map[string]any{"type": "keyDown", "key": ch, "text": ch, "unmodifiedText": ch}
		up := map[string]any{"type": "keyUp", "key": ch}
		if r == ' ' {
			for _, p := range []map[string]any{down, up} {
				p["code"], p["windowsVirtualKeyCode"] = "Space", 32
			}
		}
		b.call("Input.dispatchKeyEvent", down, nil)
		b.call("Input.dispatchKeyEvent", up, nil)
		// A quick typist, not a machine: some editors finish their work on a key in a later task.
		time.Sleep(15 * time.Millisecond)
	}
}

// drain reads the events that came after the page loaded, without waiting.
func (b *browser) drain() (csp, errors []string) {
	for {
		select {
		case m, open := <-b.events:
			if !open {
				return
			}
			switch m.Method {
			case "Log.entryAdded":
				var p struct {
					Entry struct{ Source, Level, Text string }
				}
				_ = json.Unmarshal(m.Params, &p)
				if p.Entry.Source == "security" || strings.Contains(p.Entry.Text, "Content Security Policy") {
					csp = append(csp, p.Entry.Text)
				} else if p.Entry.Level == "error" {
					errors = append(errors, p.Entry.Source+": "+p.Entry.Text)
				}
			case "Runtime.exceptionThrown":
				errors = append(errors, "exception: "+string(m.Params))
			}
		default:
			return
		}
	}
}

// The workspace draws its lists anew at any time, which drops the mark a probe sets. A pointer that measures a probed
// element must still find it then (CI 2026-11-17: TestFilesByHand lost "Restore" between finding and measuring it).
func TestAProbeSurvivesARedraw(t *testing.T) {
	b, base := setup(t)
	b.open(base + "/dev/ui")
	b.ready("")
	// A button outside the workspace, drawn anew every few milliseconds, as a busy workspace does.
	b.eval(`window.redraws = setInterval(() => { const n = document.createElement('button'); n.className = 'redrawn'; n.textContent = 'Restore';
		const old = document.querySelector('button.redrawn'); if (old) old.replaceWith(n); else document.body.append(n); }, 2)`)
	target := probe(b, "button.redrawn", "Restore")
	for range 50 {
		if r := b.rect(target); r.Width == 0 {
			t.Fatalf("the probed button has no size: %+v", r)
		}
	}
	b.eval(`clearInterval(window.redraws)`)
}
