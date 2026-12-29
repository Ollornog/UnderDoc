// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The subscriptions of the module News go through UnderDoc's own backup: each comes back to the person of its login,
// with its title, the entries and what was read; one of a person who has no account here stays out, and is named
// without the query of its address. The web zip carries none.
func TestFeedsThroughBackup(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	carl := account.User{ID: "u-carl", Login: "carl", Name: "Carl"}
	if err := first.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	must[db.Object](t)(first.CreateCollection(ctx, anna, "Team", ""))
	annas := must[db.FeedSubscription](t)(first.Subscribe(ctx, anna.ID, "https://news.example.com/feed", "Anna's news"))
	must[db.FeedSubscription](t)(first.Subscribe(ctx, bob.ID, "https://news.example.com/feed", ""))
	must[db.FeedSubscription](t)(first.Subscribe(ctx, carl.ID, "https://carl.example.com/feed?token=secret", ""))
	due, err := first.DueFeeds(ctx, time.Now(), 10)
	if err != nil || len(due) != 2 {
		t.Fatalf("%v, %v", due, err)
	}
	for _, f := range due {
		f.Title = "Feed"
		if err := first.FeedFetched(ctx, f, []db.FeedItem{
			{ID: "1", Title: "One", Link: "https://news.example.com/1", Summary: "first", Published: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
			{ID: "2", Title: "Two"},
		}, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := first.MarkFeedRead(ctx, anna.ID, annas.ID, []string{"1"}, false, true); err != nil {
		t.Fatal(err)
	}
	type seen struct {
		Title  string
		Unread int
		Read   []string
	}
	state := func(database *db.DB, u account.User) []seen {
		t.Helper()
		subs, err := database.Subscriptions(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		var out []seen
		for _, s := range subs {
			entries, err := database.FeedEntries(ctx, u.ID, s.ID, 10)
			if err != nil {
				t.Fatal(err)
			}
			v := seen{Title: s.Title, Unread: s.Unread}
			for _, e := range entries {
				if e.Read {
					v.Read = append(v.Read, e.ID+" "+e.Title+" "+e.Link)
				}
			}
			out = append(out, v)
		}
		return out
	}
	before := map[string][]seen{"anna": state(first, anna), "bob": state(first, bob)}
	if len(before["anna"]) != 1 || before["anna"][0].Unread != 1 || len(before["anna"][0].Read) != 1 || before["bob"][0].Unread != 2 {
		t.Fatalf("before: %+v", before)
	}
	if zip := backupFS(t, first, false); zip[FeedsFile] != nil {
		t.Fatal("the web zip carries the subscriptions")
	}
	files := backupFS(t, first, true)
	if files[FeedsFile] == nil {
		t.Fatal("the backup carries no subscriptions")
	}
	var file feedsFile
	if err := json.Unmarshal(files[FeedsFile].Data, &file); err != nil || len(file.Feeds) != 3 {
		t.Fatalf("%v, %d subscriptions", err, len(file.Feeds))
	}
	// carl has no account where the backup comes back.
	second := open(t)
	restored, err := Restore(ctx, second, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if restored.Feeds != 2 {
		t.Fatalf("%d subscriptions came back", restored.Feeds)
	}
	for _, u := range []account.User{anna, bob} {
		if after := state(second, u); !slices.EqualFunc(after, before[u.Login], func(a, b seen) bool {
			return a.Title == b.Title && a.Unread == b.Unread && slices.Equal(a.Read, b.Read)
		}) {
			t.Errorf("%s after the restore %+v, before %+v", u.Login, after, before[u.Login])
		}
	}
	warned := strings.Join(restored.Warnings, "\n")
	if !strings.Contains(warned, "carl") || !strings.Contains(warned, "https://carl.example.com/feed") || strings.Contains(warned, "secret") {
		t.Fatalf("warnings %q", restored.Warnings)
	}
	if due, _ := second.DueFeeds(ctx, time.Now(), 10); len(due) != 1 {
		t.Fatalf("the restored source is not due at once: %+v", due)
	}
}

// A backup whose file of subscriptions names a script as an address or as the link of an entry brings neither.
func TestABackupBringsNoScriptAsAFeed(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	must[db.Object](t)(first.CreateCollection(ctx, anna, "Team", ""))
	files := backupFS(t, first, true)
	data, _ := json.Marshal(feedsFile{Feeds: []db.FeedOut{
		{Login: "anna", URL: "javascript:alert(1)"},
		{Login: "bob", URL: "https://ok.example.com/feed", Entries: []db.FeedEntryOut{{ID: "x", Link: "javascript:alert(1)", Seen: time.Now()}}},
	}})
	files[FeedsFile].Data = data
	second := open(t)
	restored, err := Restore(ctx, second, files, "anna")
	if err != nil || restored.Feeds != 1 {
		t.Fatalf("%v, %d", err, restored.Feeds)
	}
	subs, _ := second.Subscriptions(ctx, bob.ID)
	entries, _ := second.FeedEntries(ctx, bob.ID, subs[0].ID, 10)
	if len(entries) != 1 || entries[0].Link != "" {
		t.Fatalf("%+v", entries)
	}
	if annas, _ := second.Subscriptions(ctx, anna.ID); len(annas) != 0 {
		t.Fatalf("anna got %+v", annas)
	}
}
