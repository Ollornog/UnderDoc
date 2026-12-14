// SPDX-License-Identifier: MIT

package searchtest

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/search"
)

// testMark: the mark of an index is read back as it was set, is gone with the index or with its record, and no query finds
// it, not even one without text that counts by type (T-23).
func testMark(t *testing.T, ctx context.Context, engine search.Engine, tenant string) {
	if mark, err := engine.Mark(ctx, tenant); err != nil || mark != "" {
		t.Fatalf("a new index has no mark: %q %v", mark, err)
	}
	Load(t, ctx, engine, tenant, search.Key{Source: "object", Key: "open"}, page("open", "Kassenhandbuch", "", "Kartenzahlung."))
	if err := engine.SetMark(ctx, tenant, "m1"); err != nil {
		t.Fatal(err)
	}
	if err := engine.SetMark(ctx, tenant, "m2"); err != nil {
		t.Fatal(err)
	}
	if mark, err := engine.Mark(ctx, tenant); err != nil || mark != "m2" {
		t.Fatalf("the mark is read back as set last: %q %v", mark, err)
	}
	if rebuild, err := engine.Prepare(ctx, tenant); err != nil || rebuild {
		t.Errorf("a mark changes nothing about the index: rebuild=%v %v", rebuild, err)
	}
	for _, q := range []search.Query{
		{Readers: []string{search.Everyone, search.ReaderAccount("anna")}, Limit: 50, Facets: true},
		{Readers: []string{search.Everyone}, Text: "m2", Limit: 50},
		{Readers: []string{search.Everyone}, Text: search.MarkID, Limit: 50},
		{Readers: []string{search.Everyone}, Filters: search.Filters{Types: []string{search.MarkSource}}, Limit: 50},
		{Readers: []string{search.Everyone}, Filters: search.Filters{Objects: []string{search.MarkID}}, Limit: 50},
	} {
		answer, err := engine.Search(ctx, tenant, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range answer.Found {
			if f.Doc.Source == search.MarkSource {
				t.Errorf("a query found the mark: %+v", q)
			}
		}
		if q.Facets && (answer.Total != 1 || answer.Facets[search.FacetType][search.MarkSource] != 0) {
			t.Errorf("the mark counts nowhere: total %d, facets %v", answer.Total, answer.Facets)
		}
	}
	// Emptied: the record that holds the mark is gone like every other.
	if err := engine.Replace(ctx, tenant, []search.Key{{Source: search.MarkSource, Key: "m2"}}, nil); err != nil {
		t.Fatal(err)
	}
	if mark, err := engine.Mark(ctx, tenant); err != nil || mark != "" {
		t.Errorf("an emptied index has no mark: %q %v", mark, err)
	}
	if err := engine.SetMark(ctx, tenant, "m3"); err != nil {
		t.Fatal(err)
	}
	if err := engine.Drop(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	if mark, err := engine.Mark(ctx, tenant); err != nil || mark != "" {
		t.Errorf("a dropped index has no mark, and that is no error: %q %v", mark, err)
	}
}

// testLostWhileRunning: the index is dropped under a running indexer, and is full again without a restart; then it is set
// back to an older state, with a page missing and an older mark, and is full again too (T-23).
func testLostWhileRunning(t *testing.T, ctx context.Context, engine search.Engine, tenant string) {
	queue := &memoryQueue{versions: map[string]string{}}
	source := pagesSource{"a": "Kassenhandbuch", "b": "Lagerplan"}
	logged := &lockedBuffer{}
	ix := search.NewIndexer(engine, queue, tenant, slog.New(slog.NewTextHandler(logged, nil)), source)
	ix.Poll, ix.Watch = 20*time.Millisecond, 100*time.Millisecond
	running, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		ix.Run(running)
		close(done)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
	waitFull(t, ctx, engine, tenant, "the index is built")
	if err := engine.Drop(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	waitFull(t, ctx, engine, tenant, "a dropped index is full again without a restart")
	if !strings.Contains(logged.String(), "search index lost or reset") {
		t.Errorf("the rebuild is told in the log: %s", logged.String())
	}
	if err := engine.Replace(ctx, tenant, []search.Key{{Source: "object", Key: "b"}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := engine.SetMark(ctx, tenant, "older"); err != nil {
		t.Fatal(err)
	}
	waitFull(t, ctx, engine, tenant, "an index of an older state is full again")
}

// waitFull waits until both pages of testLostWhileRunning are found, at most half a minute.
func waitFull(t *testing.T, ctx context.Context, engine search.Engine, tenant, what string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	var got []string
	for time.Now().Before(deadline) {
		got = nil
		answer, err := engine.Search(ctx, tenant, search.Query{Readers: []string{search.Everyone}, Limit: 10})
		if err == nil {
			for _, f := range answer.Found {
				got = append(got, f.Doc.Object)
			}
			if sameSet(got, "a", "b") {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s: found %v", what, got)
}

// pagesSource is a source of one page per key, read by everyone.
type pagesSource map[string]string

func (p pagesSource) Name() string { return "object" }
func (p pagesSource) Keys(context.Context) ([]string, error) {
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys, nil
}
func (p pagesSource) Docs(_ context.Context, key string) ([]search.Doc, error) {
	title, ok := p[key]
	if !ok {
		return nil, nil
	}
	return page(key, title, "", "Text der Seite "+title+"."), nil
}

// memoryQueue is a queue in memory that a running indexer and a test may use at once.
type memoryQueue struct {
	mu       sync.Mutex
	keys     []search.Key
	versions map[string]string
}

func (q *memoryQueue) Claim(_ context.Context, n int) ([]search.Key, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	n = min(n, len(q.keys))
	out := slices.Clone(q.keys[:n])
	q.keys = q.keys[n:]
	return out, nil
}

func (q *memoryQueue) Retry(ctx context.Context, keys []search.Key, _ time.Duration) error {
	return q.Enqueue(ctx, keys)
}

func (q *memoryQueue) Enqueue(_ context.Context, keys []search.Key) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, k := range keys {
		if !slices.Contains(q.keys, k) {
			q.keys = append(q.keys, k)
		}
	}
	return nil
}

func (q *memoryQueue) Version(_ context.Context, index string) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.versions[index], nil
}

func (q *memoryQueue) SetVersion(_ context.Context, index, version string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.versions[index] = version
	return nil
}

// lockedBuffer is a log a running indexer writes while a test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
