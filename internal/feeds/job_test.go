// SPDX-License-Identifier: MIT

package feeds

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// store is a database of one tenant in memory.
type store struct {
	mu      sync.Mutex
	due     []db.FeedSource
	asked   int
	fetched map[string][]db.FeedItem
	next    map[string]time.Time
	failed  map[string]string
	logs    []string
}

func newStore(sources ...db.FeedSource) *store {
	return &store{due: sources, fetched: map[string][]db.FeedItem{}, next: map[string]time.Time{}, failed: map[string]string{}}
}

func (s *store) ForEachTenant(ctx context.Context, job func(context.Context) error) error {
	return job(ctx)
}

func (s *store) DueFeeds(_ context.Context, _ time.Time, limit int) ([]db.FeedSource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked++
	return s.due[:min(limit, len(s.due))], nil
}

func (s *store) FeedFetched(_ context.Context, f db.FeedSource, items []db.FeedItem, due time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fetched[f.ID], s.next[f.ID] = items, due
	return nil
}

func (s *store) FeedFailed(_ context.Context, id, problem string, due time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failed[id], s.next[id] = problem, due
	return nil
}

func (s *store) Log(_ context.Context, actor, action, object, detail string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, actor+"|"+action+"|"+object+"|"+detail)
	return nil
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

var clock = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func TestBackoffDoublesUpToADay(t *testing.T) {
	for n, want := range map[int]time.Duration{1: time.Hour, 2: 2 * time.Hour, 3: 4 * time.Hour, 5: 16 * time.Hour, 6: 24 * time.Hour, 60: 24 * time.Hour} {
		if got := Backoff(n); got != want {
			t.Errorf("Backoff(%d) = %v, want %v", n, got, want)
		}
	}
}

// A round fetches what is due, records entries and the next time, a failure with a neutral problem and its backoff,
// and writes the audit: host and count, no address, no content.
func TestARoundFetchesAndRecords(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte(rss))
		case "/slow-down":
			w.Header().Set("Retry-After", "7200")
			_, _ = w.Write([]byte(rss))
		case "/same":
			w.WriteHeader(http.StatusNotModified)
		default:
			w.Header().Set("Retry-After", "100000")
			http.Error(w, "secret detail", http.StatusServiceUnavailable)
		}
	}))
	defer s.Close()
	st := newStore(
		db.FeedSource{ID: "ok", URL: s.URL + "/ok?token=secret"},
		db.FeedSource{ID: "slow", URL: s.URL + "/slow-down"},
		db.FeedSource{ID: "same", URL: s.URL + "/same", ETag: `"1"`},
		db.FeedSource{ID: "down", URL: s.URL + "/down", Failures: 2},
	)
	j := Job{Store: st, Client: loopbackClient(t, s), On: func(context.Context) bool { return true }, Log: quiet(),
		Now: func() time.Time { return clock }}
	if err := j.Round(context.Background()); err != nil {
		t.Fatal(err)
	}
	if items := st.fetched["ok"]; len(items) != 3 || items[0].ID != "post-1" || items[0].Summary != "Hello world, longer text." {
		t.Fatalf("%+v", items)
	}
	if st.next["ok"] != clock.Add(Interval) || st.next["slow"] != clock.Add(2*time.Hour) {
		t.Errorf("next: ok %v, slow %v", st.next["ok"], st.next["slow"])
	}
	if items, ok := st.fetched["same"]; !ok || items != nil {
		t.Errorf("not modified: %v, %v", items, ok)
	}
	if st.failed["down"] != ErrUnreachable.Error() || st.next["down"] != clock.Add(24*time.Hour) {
		t.Errorf("down: %q, next %v", st.failed["down"], st.next["down"])
	}
	host := Host(s.URL)
	if len(st.logs) != 1 || st.logs[0] != "|feeds||"+host+" · 4 fetches" {
		t.Fatalf("log %q", st.logs)
	}
	for _, l := range st.logs {
		if strings.Contains(l, "token") || strings.Contains(l, "/ok") || strings.Contains(l, "News") {
			t.Errorf("the audit names more than host and count: %q", l)
		}
	}
}

// A tenant with the module off is not asked for anything and nothing of it is fetched.
func TestNothingIsFetchedWhileTheModuleIsOff(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer s.Close()
	st := newStore(db.FeedSource{ID: "a", URL: s.URL + "/"})
	j := Job{Store: st, Client: loopbackClient(t, s), On: func(context.Context) bool { return false }, Log: quiet()}
	if err := j.Round(context.Background()); err != nil || st.asked != 0 || hits.Load() != 0 || len(st.logs) != 0 {
		t.Fatalf("%v, asked %d, %d requests, logs %q", err, st.asked, hits.Load(), st.logs)
	}
}

// At most Parallel fetches run at once, and one host is fetched one at a time.
func TestFetchesRunFourAtOnceAndOnePerHost(t *testing.T) {
	var now, most atomic.Int32
	perHost := map[string]*atomic.Int32{}
	var mu sync.Mutex
	var servers []*httptest.Server
	// Each server listens on a loopback address of its own, so each is a host of its own.
	for i := range 6 {
		l, err := net.Listen("tcp", "127.0.0."+strconv.Itoa(i+1)+":0")
		if err != nil {
			t.Fatal(err)
		}
		s := httptest.NewUnstartedServer(nil)
		_ = s.Listener.Close()
		s.Listener = l
		servers = append(servers, s)
	}
	for _, s := range servers {
		s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			host, _, _ := net.SplitHostPort(r.Host)
			c, ok := perHost[host]
			if !ok {
				c = &atomic.Int32{}
				perHost[host] = c
			}
			mu.Unlock()
			if c.Add(1) > 1 {
				t.Errorf("two fetches of %s at once", r.Host)
			}
			n := now.Add(1)
			for {
				m := most.Load()
				if n <= m || most.CompareAndSwap(m, n) {
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
			now.Add(-1)
			c.Add(-1)
			_, _ = w.Write([]byte(rss))
		})
		s.Start()
		defer s.Close()
	}
	var sources []db.FeedSource
	for i, s := range servers {
		for k := range 3 {
			sources = append(sources, db.FeedSource{ID: string(rune('a'+i)) + string(rune('0'+k)), URL: s.URL + "/" + string(rune('0'+k))})
		}
	}
	st := newStore(sources...)
	j := Job{Store: st, Client: loopbackClient(t, servers...), On: func(context.Context) bool { return true }, Log: quiet()}
	if err := j.Round(context.Background()); err != nil {
		t.Fatal(err)
	}
	if most.Load() != Parallel || len(st.fetched) != len(sources) || len(st.logs) != len(servers) {
		t.Fatalf("at most %d at once, %d fetched, logs %q", most.Load(), len(st.fetched), st.logs)
	}
}
