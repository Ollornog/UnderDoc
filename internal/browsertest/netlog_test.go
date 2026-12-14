//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// A call Chrome did not answer, or a page that stood still, has two suspects: Chrome and the test server. Under load a
// Page.navigate went unanswered for 30 s while a stylesheet of the page took 32 s (T-73). The trail therefore writes
// down both sides of every request: what Chrome reported of it, as the test read it and by Chrome's own clock, and when
// the server began and ended its answer. A request the server never saw, or answered at once, while Chrome waited for
// it, points at Chrome; a request the server took long for points at the server.

// netLog keeps what Chrome reported of each request of the page (the Network events), read as they come, not through
// the events channel, which drops what nobody collects.
type netLog struct {
	mu       sync.Mutex
	order    []string
	requests map[string]*netRequest
}

type netRequest struct {
	method, url string
	// sent, answered and ended are when the test read the event; zero is not yet.
	sent, answered, ended time.Time
	// chromeSent and chromeEnded are Chrome's own clock (seconds), so a delay of the pipe shows against a delay inside.
	chromeSent, chromeEnded float64
	status                  int
	failed                  string
}

func (l *netLog) note(m message) {
	if !strings.HasPrefix(m.Method, "Network.") {
		return
	}
	var p struct {
		RequestID string  `json:"requestId"`
		Timestamp float64 `json:"timestamp"`
		Request   struct {
			Method string `json:"method"`
			URL    string `json:"url"`
		} `json:"request"`
		Response struct {
			Status int `json:"status"`
		} `json:"response"`
		ErrorText string `json:"errorText"`
		Canceled  bool   `json:"canceled"`
	}
	if json.Unmarshal(m.Params, &p) != nil || p.RequestID == "" {
		return
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.requests == nil {
		l.requests = map[string]*netRequest{}
	}
	r := l.requests[p.RequestID]
	if r == nil {
		if m.Method != "Network.requestWillBeSent" {
			return
		}
		r = &netRequest{}
		l.requests[p.RequestID] = r
		l.order = append(l.order, p.RequestID)
	}
	switch m.Method {
	case "Network.requestWillBeSent":
		// A redirect sends the same request again: the last address counts, the first moment stays.
		r.method, r.url = p.Request.Method, p.Request.URL
		if r.sent.IsZero() {
			r.sent, r.chromeSent = now, p.Timestamp
		}
	case "Network.responseReceived":
		r.answered, r.status = now, p.Response.Status
	case "Network.loadingFinished":
		r.ended, r.chromeEnded = now, p.Timestamp
	case "Network.loadingFailed":
		r.ended, r.chromeEnded, r.failed = now, p.Timestamp, p.ErrorText
		if p.Canceled {
			r.failed += " (canceled)"
		}
	}
}

// slowAfter is how long a request may take before the trail names it.
const slowAfter = time.Second

// report names the requests that failed, took longer than slowAfter or never ended, and counts the others.
func (l *netLog) report(zero time.Time) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var lines []string
	quick := 0
	for _, id := range l.order {
		r := l.requests[id]
		if !r.ended.IsZero() && r.ended.Sub(r.sent) <= slowAfter && r.failed == "" {
			quick++
			continue
		}
		line := fmt.Sprintf("  %s %s %s sent", at(r.sent, zero), r.method, short(r.url))
		if !r.answered.IsZero() {
			line += fmt.Sprintf(", answer %d read %s", r.status, at(r.answered, zero))
		}
		switch {
		case r.ended.IsZero():
			line += ", not ended"
		default:
			if r.failed != "" {
				line += ", failed " + r.failed
			} else {
				line += ", ended"
			}
			line += fmt.Sprintf(" read %s, %.3fs by Chrome's clock", at(r.ended, zero), r.chromeEnded-r.chromeSent)
		}
		lines = append(lines, line)
	}
	head := fmt.Sprintf("network (Chrome): %d requests, %d ended within %v without failing", len(l.order), quick, slowAfter)
	if len(lines) == 0 {
		return head + ", none failed, slow or open"
	}
	return head + "; failed, slow or open:\n" + strings.Join(lines, "\n")
}

// servedLog keeps when the test server began and ended each answer. The handler is wrapped without touching its
// ResponseWriter, so every interface of the writer stays as the handler sees it in production.
type servedLog struct {
	mu      sync.Mutex
	answers []*served
}

type served struct {
	method, url  string
	began, ended time.Time
}

func (l *servedLog) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := &served{method: r.Method, url: r.URL.RequestURI(), began: time.Now()}
		l.mu.Lock()
		l.answers = append(l.answers, s)
		l.mu.Unlock()
		defer func() {
			l.mu.Lock()
			s.ended = time.Now()
			l.mu.Unlock()
		}()
		next.ServeHTTP(w, r)
	})
}

// report names the answers that took longer than slowAfter or are still running, and counts the others.
func (l *servedLog) report(zero time.Time) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var lines []string
	quick := 0
	for _, s := range l.answers {
		switch {
		case s.ended.IsZero():
			lines = append(lines, fmt.Sprintf("  %s %s %s began, still answering", at(s.began, zero), s.method, short(s.url)))
		case s.ended.Sub(s.began) > slowAfter:
			lines = append(lines, fmt.Sprintf("  %s %s %s began, took %.3fs", at(s.began, zero), s.method, short(s.url), s.ended.Sub(s.began).Seconds()))
		default:
			quick++
		}
	}
	head := fmt.Sprintf("server: %d answers, %d within %v", len(l.answers), quick, slowAfter)
	if len(lines) == 0 {
		return head + ", none slow or running"
	}
	return head + "; slow or running:\n" + strings.Join(lines, "\n")
}

// at is a moment as seconds since the test started.
func at(t, zero time.Time) string { return fmt.Sprintf("+%.3fs", t.Sub(zero).Seconds()) }

// short is an address without the server, at most 120 characters (data: addresses are long).
func short(address string) string {
	if u, err := url.Parse(address); err == nil && u.Host != "" {
		address = u.RequestURI()
	}
	if len(address) > 120 {
		address = address[:117] + "..."
	}
	return address
}

// The trail of the requests tells the two suspects apart: a request Chrome still waits for, and an answer the server
// still writes. Fed by hand, so it shows without a hang.
func TestTheTrailNamesBothSidesOfARequest(t *testing.T) {
	zero := time.Now()
	event := func(method, params string) message { return message{Method: method, Params: json.RawMessage(params)} }
	var l netLog
	l.note(event("Network.requestWillBeSent", `{"requestId":"1","timestamp":10,"request":{"method":"GET","url":"http://127.0.0.1:1/dev/ui"}}`))
	l.note(event("Network.responseReceived", `{"requestId":"1","timestamp":10.01,"response":{"status":200}}`))
	l.note(event("Network.loadingFinished", `{"requestId":"1","timestamp":10.02}`))
	l.note(event("Network.requestWillBeSent", `{"requestId":"2","timestamp":10.03,"request":{"method":"GET","url":"http://127.0.0.1:1/assets/app/editor/editor.css?v=1"}}`))
	l.note(event("Network.requestWillBeSent", `{"requestId":"3","timestamp":10.04,"request":{"method":"GET","url":"http://127.0.0.1:1/assets/app/theme.js?v=1"}}`))
	l.note(event("Network.loadingFailed", `{"requestId":"3","timestamp":10.05,"errorText":"net::ERR_FAILED"}`))
	l.note(event("Page.loadEventFired", `{"timestamp":10.06}`))
	report := l.report(zero)
	for _, want := range []string{
		"network (Chrome): 3 requests, 1 ended within 1s without failing; failed, slow or open:",
		"GET /assets/app/editor/editor.css?v=1 sent, not ended",
		"GET /assets/app/theme.js?v=1 sent, failed net::ERR_FAILED read +",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("the trail of Chrome lacks %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, "/dev/ui") {
		t.Errorf("a quick request is only counted:\n%s", report)
	}

	served := &servedLog{}
	hold := make(chan struct{})
	handler := served.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hold" {
			<-hold
		}
	}))
	server := httptest.NewServer(handler)
	defer server.Close()
	defer close(hold)
	if _, err := http.Get(server.URL + "/quick"); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = http.Get(server.URL + "/hold?x=1") }()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(served.report(zero), "/hold") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	report = served.report(zero)
	for _, want := range []string{"server: 2 answers, 1 within 1s; slow or running:", "GET /hold?x=1 began, still answering"} {
		if !strings.Contains(report, want) {
			t.Errorf("the trail of the server lacks %q:\n%s", want, report)
		}
	}
}
