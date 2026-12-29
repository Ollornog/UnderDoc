// SPDX-License-Identifier: MIT

package feeds

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The schedule of the fetch (ADR-40).
const (
	Interval   = 30 * time.Minute // a feed is fetched at most this often
	MaxBackoff = 24 * time.Hour   // a feed that keeps failing is tried at least this often
	Parallel   = 4                // fetches at once; one host is fetched one at a time
	PerRound   = 100              // sources of a tenant taken in one round
)

// Store is what the fetch needs of the database (package db).
type Store interface {
	ForEachTenant(ctx context.Context, job func(context.Context) error) error
	DueFeeds(ctx context.Context, now time.Time, limit int) ([]db.FeedSource, error)
	FeedFetched(ctx context.Context, f db.FeedSource, items []db.FeedItem, due time.Time) error
	FeedFailed(ctx context.Context, sourceID, problem string, due time.Time) error
	Log(ctx context.Context, actor, action, objectID, detail string) error
}

// Job fetches the feeds that are due, in every tenant that has the module on.
type Job struct {
	Store  Store
	Client *http.Client               // the client of the feed targets (connector.Targets.Client)
	On     func(context.Context) bool // whether the module is on for the tenant of the context
	Log    *slog.Logger               // where the reasons of failures go
	Now    func() time.Time           // time.Now when nil
}

// Backoff is how long a feed waits after its failures-th failure in a row: an hour, doubling, at most MaxBackoff.
func Backoff(failures int) time.Duration {
	d := time.Hour
	for i := 1; i < failures && d < MaxBackoff; i++ {
		d *= 2
	}
	return min(d, MaxBackoff)
}

// Run runs a round every minute until ctx ends.
func (j Job) Run(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		if err := j.Round(ctx); err != nil && ctx.Err() == nil {
			j.Log.Error("fetching feeds failed", slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Round fetches what is due, tenant by tenant. A tenant with the module off is passed over, and nothing of it is
// fetched.
func (j Job) Round(ctx context.Context) error {
	return j.Store.ForEachTenant(ctx, func(ctx context.Context) error {
		if !j.On(ctx) {
			return nil
		}
		return j.tenant(ctx)
	})
}

func (j Job) now() time.Time {
	if j.Now != nil {
		return j.Now()
	}
	return time.Now()
}

func (j Job) tenant(ctx context.Context) error {
	now := j.now()
	due, err := j.Store.DueFeeds(ctx, now, PerRound)
	if err != nil || len(due) == 0 {
		return err
	}
	byHost := map[string][]db.FeedSource{}
	for _, f := range due {
		h := Host(f.URL)
		byHost[h] = append(byHost[h], f)
	}
	var (
		mu     sync.Mutex
		failed error
		counts = map[string]int{}
		wg     sync.WaitGroup
		slots  = make(chan struct{}, Parallel)
	)
	for host, sources := range byHost {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			for _, f := range sources {
				err := j.fetch(ctx, f, now)
				mu.Lock()
				counts[host]++
				failed = errors.Join(failed, err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	hosts := make([]string, 0, len(counts))
	for h := range counts {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	for _, h := range hosts {
		failed = errors.Join(failed, j.Store.Log(ctx, "", db.LogFeeds, "", h+" · "+strconv.Itoa(counts[h])+" fetches"))
	}
	return failed
}

// fetch fetches one source and records what came of it. Only an error of the database is returned; a feed that fails
// is recorded as failed and its reason logged.
func (j Job) fetch(ctx context.Context, f db.FeedSource, now time.Time) error {
	res, err := Fetch(ctx, j.Client, f.URL, f.ETag, f.LastModified)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		reason := err
		if res.Reason != nil {
			reason = res.Reason
		}
		j.Log.Info("a feed could not be fetched", slog.String("feed", LogURL(f.URL)), slog.String("reason", reason.Error()))
		return j.Store.FeedFailed(ctx, f.ID, err.Error(), now.Add(max(Backoff(f.Failures+1), res.RetryAfter)))
	}
	next := now.Add(max(Interval, res.RetryAfter))
	f.ETag, f.LastModified = res.ETag, res.LastModified
	if res.NotModified {
		f.Title, f.Site = "", ""
		err = j.Store.FeedFetched(ctx, f, nil, next)
	} else {
		f.Title, f.Site = res.Feed.Title, res.Feed.Link
		items := make([]db.FeedItem, len(res.Feed.Entries))
		for i, e := range res.Feed.Entries {
			items[i] = db.FeedItem{ID: e.ID, Title: e.Title, Link: e.Link, Summary: e.Summary, Published: e.Published}
		}
		err = j.Store.FeedFetched(ctx, f, items, next)
	}
	if errors.Is(err, db.ErrNotFound) {
		return nil // nobody subscribes any longer
	}
	return err
}
