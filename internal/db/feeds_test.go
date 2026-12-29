// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// A subscription is the person's alone: the other sees none of it, can read none of its entries and end none; the
// address is fetched once for both.
func TestFeedsAreEachPersonsOwn(t *testing.T) {
	db := open(t)
	ctx := inMain()
	a, err := db.Subscribe(ctx, anna.ID, "https://news.example.com/feed", "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := db.Subscribe(ctx, anna.ID, "https://news.example.com/feed", "other")
	if err != nil || again.ID != a.ID {
		t.Fatalf("a second subscription: %+v, %v", again, err)
	}
	b, err := db.Subscribe(ctx, bob.ID, "https://news.example.com/feed", "Bob's news")
	if err != nil || b.ID == a.ID || b.Title != "Bob's news" {
		t.Fatalf("%+v, %v", b, err)
	}
	due, err := db.DueFeeds(ctx, time.Now(), 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("one source for both: %+v, %v", due, err)
	}
	if err := db.FeedFetched(ctx, FeedSource{ID: due[0].ID, Title: "News", Site: "https://news.example.com/", ETag: `"1"`},
		[]FeedItem{{ID: "1", Title: "One", Link: "https://news.example.com/1", Summary: "first"}, {ID: "2", Title: "Two"}},
		time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	mine, _ := db.Subscriptions(ctx, anna.ID)
	if len(mine) != 1 || mine[0].Title != "News" || mine[0].Unread != 2 || mine[0].Fetched.IsZero() {
		t.Fatalf("%+v", mine)
	}
	if _, err := db.FeedEntries(ctx, bob.ID, a.ID, 10); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bob reads anna's entries: %v", err)
	}
	if err := db.MarkFeedRead(ctx, bob.ID, a.ID, nil, true, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bob marks anna's entries: %v", err)
	}
	if err := db.Unsubscribe(ctx, bob.ID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bob ends anna's subscription: %v", err)
	}
	if err := db.MarkFeedRead(ctx, anna.ID, a.ID, []string{"1", "gone"}, false, true); err != nil {
		t.Fatal(err)
	}
	entries, err := db.FeedEntries(ctx, anna.ID, a.ID, 10)
	if err != nil || len(entries) != 2 {
		t.Fatalf("%+v, %v", entries, err)
	}
	read := map[string]bool{}
	for _, e := range entries {
		read[e.ID] = e.Read
	}
	if !read["1"] || read["2"] {
		t.Fatalf("read %v", read)
	}
	if bobs, _ := db.Subscriptions(ctx, bob.ID); bobs[0].Unread != 2 {
		t.Fatalf("anna's reading counts for bob: %+v", bobs)
	}
	if err := db.MarkFeedRead(ctx, anna.ID, a.ID, nil, true, true); err != nil {
		t.Fatal(err)
	}
	if mine, _ := db.Subscriptions(ctx, anna.ID); mine[0].Unread != 0 {
		t.Fatalf("all read: %+v", mine)
	}
	if err := db.MarkFeedRead(ctx, anna.ID, a.ID, []string{"2"}, false, false); err != nil {
		t.Fatal(err)
	}
	if mine, _ := db.Subscriptions(ctx, anna.ID); mine[0].Unread != 1 {
		t.Fatalf("one unread again: %+v", mine)
	}
	// Ending the last subscription removes the source with its entries.
	if err := db.Unsubscribe(ctx, anna.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if due, _ := db.DueFeeds(ctx, time.Now().Add(2*time.Hour), 10); len(due) != 1 {
		t.Fatalf("bob's source went: %+v", due)
	}
	if err := db.Unsubscribe(ctx, bob.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM feed_sources) + (SELECT count(*) FROM feed_entries)`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d rows left, %v", left, err)
	}
}

// A feed that is down keeps its entries; an answer "not modified" keeps them and the title; a source keeps its newest
// MaxFeedEntriesKept entries.
func TestAFeedThatIsDownKeepsItsEntries(t *testing.T) {
	db := open(t)
	ctx := inMain()
	s, err := db.Subscribe(ctx, anna.ID, "https://down.example.com/feed", "")
	if err != nil {
		t.Fatal(err)
	}
	due, _ := db.DueFeeds(ctx, time.Now(), 10)
	f := due[0]
	f.Title = "Down"
	if err := db.FeedFetched(ctx, f, []FeedItem{{ID: "a", Title: "A"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := db.FeedFailed(ctx, f.ID, "the feed cannot be reached", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	mine, _ := db.Subscriptions(ctx, anna.ID)
	if mine[0].Problem != "the feed cannot be reached" || mine[0].Unread != 1 || mine[0].Title != "Down" {
		t.Fatalf("%+v", mine)
	}
	if due, _ := db.DueFeeds(ctx, time.Now(), 10); len(due) != 0 {
		t.Fatalf("due again at once: %+v", due)
	}
	f.Title = ""
	if err := db.FeedFetched(ctx, f, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	mine, _ = db.Subscriptions(ctx, anna.ID)
	if mine[0].Problem != "" || mine[0].Title != "Down" || mine[0].Unread != 1 {
		t.Fatalf("not modified: %+v", mine)
	}
	items := make([]FeedItem, MaxFeedEntriesKept+5)
	base := time.Now().Add(time.Hour) // newer than "a", which counts from when it was first seen
	for i := range items {
		items[i] = FeedItem{ID: fmt.Sprint("n", i), Title: "x", Published: base.Add(time.Duration(i) * time.Hour)}
	}
	if err := db.FeedFetched(ctx, f, items, time.Now()); err != nil {
		t.Fatal(err)
	}
	entries, _ := db.FeedEntries(ctx, anna.ID, s.ID, 2*MaxFeedEntriesKept)
	if len(entries) != MaxFeedEntriesKept || entries[0].ID != fmt.Sprint("n", MaxFeedEntriesKept+4) {
		t.Fatalf("%d entries, newest %s", len(entries), entries[0].ID)
	}
}

// A person subscribes to MaxFeedsPerAccount feeds at most; another tenant sees nothing of them.
func TestFeedsHaveALimitAndATenant(t *testing.T) {
	db := open(t)
	ctx := inMain()
	for i := range MaxFeedsPerAccount {
		if _, err := db.Subscribe(ctx, anna.ID, fmt.Sprintf("https://f%d.example.com/", i), ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Subscribe(ctx, anna.ID, "https://one-more.example.com/", ""); !errors.Is(err, ErrFeedLimit) {
		t.Fatalf("over the limit: %v", err)
	}
	if _, err := db.Subscribe(ctx, anna.ID, "https://f0.example.com/", ""); err != nil {
		t.Fatalf("one there already: %v", err)
	}
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	other := tenant.With(context.Background(), "acme")
	if due, err := db.DueFeeds(other, time.Now(), 1000); err != nil || len(due) != 0 {
		t.Fatalf("another tenant sees %d sources, %v", len(due), err)
	}
}
