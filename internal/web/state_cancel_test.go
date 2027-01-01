// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// logLines keeps what a handler logs, line by line.
type logLines struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logLines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// take returns the lines logged since the last call, each with its level and message.
func (l *logLines) take() []map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(l.buf.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			entry = map[string]any{"level": "?", "msg": line}
		}
		out = append(out, entry)
	}
	l.buf.Reset()
	return out
}

func errorsIn(lines []map[string]any) int {
	n := 0
	for _, l := range lines {
		if l["level"] == slog.LevelError.String() {
			n++
		}
	}
	return n
}

// TestAGivenUpRequestIsLoggedWith499: the line of a request the client gave up before anything was sent carries 499, not
// the 200 no response said (B-47); one that was answered before the client went keeps the status it was sent with, and
// one that wrote a body without a header keeps 200.
func TestAGivenUpRequestIsLoggedWith499(t *testing.T) {
	for _, c := range []struct {
		name    string
		giveUp  bool
		handler http.HandlerFunc
		want    float64
	}{
		{"given up, nothing sent", true, func(http.ResponseWriter, *http.Request) {}, 499},
		{"given up after the answer", true, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, 404},
		{"given up after a body", true, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }, 200},
		{"not given up, nothing sent", false, func(http.ResponseWriter, *http.Request) {}, 200},
	} {
		logged := &logLines{}
		ctx, cancel := context.WithCancel(context.Background())
		if c.giveUp {
			cancel()
		}
		accessLog(slog.New(slog.NewJSONHandler(logged, nil)), c.handler).ServeHTTP(httptest.NewRecorder(),
			httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/state", nil))
		cancel()
		if lines := logged.take(); len(lines) != 1 || lines[0]["status"] != c.want || (lines[0]["given_up"] == true) != c.giveUp {
			t.Errorf("%s: %v", c.name, lines)
		}
	}
}

// TestValuesAndAPageGivenUpLogNoError: GET /api/values given up at any statement is one line with the status 499, no
// ERROR beside it (B-52); a page given up while it loads logs no ERROR either, whatever it still sends. A deadline that
// passes stays an error.
func TestValuesAndAPageGivenUpLogNoError(t *testing.T) {
	ti := withImport(t, 6, 14, 40, 4)
	logged := &logLines{}
	handler, err := New(ti.s.store, slog.New(slog.NewJSONHandler(logged, &slog.HandlerOptions{Level: slog.LevelDebug})), ti.options)
	if err != nil {
		t.Fatal(err)
	}
	ti.s.http = handler
	admin := readers()[0]
	state, _, _ := ti.state(t, admin)
	node := state.Collections[0]
	for len(node.Kids) > 0 {
		node = node.Kids[0]
	}
	logged.take()
	for _, target := range []string{"/api/values", "/api/doc/" + node.ID} {
		// The first request fills the caches.
		ti.s.serve(context.Background(), target, admin.headers)
		probe := &queryProbe{}
		logged.take()
		if got := ti.s.serve(db.WithQueryHook(context.Background(), probe.hook), target, admin.headers); got.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", target, got.Code, got.Body)
		}
		total := probe.queries
		if lines := logged.take(); errorsIn(lines) > 0 || total < 3 {
			t.Fatalf("%s whole: %d statements, logged %v", target, total, lines)
		}
		for stop := 1; stop <= total; stop++ {
			ctx, cancel := context.WithCancel(context.Background())
			probe := &queryProbe{stopAt: stop, stop: cancel}
			ti.s.serve(db.WithQueryHook(ctx, probe.hook), target, admin.headers)
			cancel()
			lines := logged.take()
			if errorsIn(lines) > 0 || len(lines) != 1 || lines[0]["given_up"] != true {
				t.Errorf("%s given up before statement %d of %d: %v", target, stop, total, lines)
			} else if target == "/api/values" && lines[0]["status"] != float64(499) {
				t.Errorf("%s given up before statement %d of %d: status %v", target, stop, total, lines[0]["status"])
			}
		}
		deadline := time.Now().Add(time.Second)
		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		probe = &queryProbe{stopAt: total, stop: func() { time.Sleep(time.Until(deadline) + 50*time.Millisecond) }}
		ti.s.serve(db.WithQueryHook(ctx, probe.hook), target, admin.headers)
		cancel()
		if lines := logged.take(); errorsIn(lines) == 0 {
			t.Errorf("%s, a deadline that passed: %v", target, lines)
		}
	}
}

// TestAStateGivenUpLogsOneLine:when the client gives GET /api/state up, as a reload of the page does, at any statement,
// the walk stops and the log holds one line, the line of the request below ERROR, which says so with the status 499
// (B-47); a deadline that passes in the middle stays an error (B-45).
func TestAStateGivenUpLogsOneLine(t *testing.T) {
	ti := withImport(t, 6, 14, 40, 4)
	logged := &logLines{}
	handler, err := New(ti.s.store, slog.New(slog.NewJSONHandler(logged, &slog.HandlerOptions{Level: slog.LevelDebug})), ti.options)
	if err != nil {
		t.Fatal(err)
	}
	ti.s.http = handler
	admin := readers()[0]
	// The first request of a new handler fills its caches.
	ti.state(t, admin)
	logged.take()
	_, total, _ := ti.state(t, admin)
	// Every request has its line.
	if lines := logged.take(); len(lines) != 1 || lines[0]["msg"] != "request" || lines[0]["given_up"] != nil || lines[0]["status"] != float64(200) || total < 10 {
		t.Fatalf("a whole request: %d statements, logged %v", total, lines)
	}
	for stop := 1; stop <= total; stop++ {
		ctx, cancel := context.WithCancel(context.Background())
		probe := &queryProbe{stopAt: stop, stop: cancel}
		ti.s.serve(db.WithQueryHook(ctx, probe.hook), "/api/state", admin.headers)
		cancel()
		lines := logged.take()
		if errorsIn(lines) > 0 || len(lines) != 1 || lines[0]["given_up"] != true || lines[0]["status"] != float64(499) {
			t.Errorf("given up before statement %d of %d: %d statements, logged %v", stop, total, probe.queries, lines)
		}
		if probe.queries > stop {
			t.Errorf("given up before statement %d, the request went on to %d", stop, probe.queries)
		}
	}
	// A deadline that passes during the tree is an error of the server.
	deadline := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	probe := &queryProbe{stopAt: total - 3, stop: func() { time.Sleep(time.Until(deadline) + 50*time.Millisecond) }}
	ti.s.serve(db.WithQueryHook(ctx, probe.hook), "/api/state", admin.headers)
	if lines := logged.take(); errorsIn(lines) == 0 {
		t.Errorf("a deadline that passed: %v", lines)
	}
}
