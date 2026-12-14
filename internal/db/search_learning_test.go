// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

func learned(t *testing.T, db *DB, ctx context.Context) map[string]string {
	t.Helper()
	list, err := db.LearnedList(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, l := range list {
		out[l.Kind+":"+l.A+">"+l.B] = l.State
	}
	return out
}

func seen(t *testing.T, db *DB, ctx context.Context, who string, q string, found, opened bool) {
	t.Helper()
	if err := db.LearnSearch(ctx, who, SearchSeen{Query: q, Found: found, Opened: opened}); err != nil {
		t.Fatal(err)
	}
}

// TestSearchLearnsWhatSeveralPeopleDid: a reformulation, searches of one session and a search without hits are learned
// once LearnPeople different people did them, never from one person however often, and nothing names who (T-25).
func TestSearchLearnsWhatSeveralPeopleDid(t *testing.T) {
	db := open(t)
	ctx := inMain()
	reformulate := func(who string) {
		seen(t, db, ctx, who, "kasse", true, false)
		seen(t, db, ctx, who, "kassa", true, true)
	}
	// One person, many times: nothing.
	for range 5 {
		reformulate("u-anna")
	}
	seen(t, db, ctx, "u-anna", "fahrtenbuch", false, false)
	if got := learned(t, db, ctx); len(got) != 0 {
		t.Fatalf("what one person did is never shown: %v", got)
	}
	reformulate("u-bob")
	if got := learned(t, db, ctx); len(got) != 0 {
		t.Fatalf("two people are not enough: %v", got)
	}
	reformulate("u-carl")
	seen(t, db, ctx, "u-bob", "fahrtenbuch", false, false)
	seen(t, db, ctx, "u-carl", "fahrtenbuch", false, false)
	got := learned(t, db, ctx)
	if got["synonym:kasse>kassa"] != LearnLearned || got["related:kassa>kasse"] != LearnLearned || got["nohits:fahrtenbuch>"] != LearnLearned {
		t.Fatalf("three people make it learned: %v", got)
	}
	if _, wrong := got["synonym:kassa>kasse"]; wrong {
		t.Errorf("a synonym goes from what found nothing to open to what did: %v", got)
	}
	// Nothing names a person: no account ID in any table, and the hashes of who did it are gone once learned.
	var named, people int
	_ = db.pool.QueryRow(ctx, `SELECT count(*) FROM search_events WHERE searcher LIKE '%anna%' OR searcher LIKE '%bob%' OR searcher = 'u-carl'`).Scan(&named)
	_ = db.pool.QueryRow(ctx, `SELECT count(*) FROM search_learned_people p JOIN search_learned l USING (tenant, kind, a, b) WHERE l.state <> 'seen'`).Scan(&people)
	if named != 0 || people != 0 {
		t.Errorf("searches carry no names (%d), and what is learned keeps no hashes of people (%d)", named, people)
	}
	synonyms, err := db.LearnedSynonyms(ctx, []string{"kasse"})
	if err != nil || len(synonyms) != 1 || synonyms[0].To != "kassa" || synonyms[0].Checked {
		t.Errorf("the synonym is in effect, not checked: %+v %v", synonyms, err)
	}
	related, err := db.RelatedSearches(ctx, "kassa", 5)
	if err != nil || !slices.Contains(related, "kasse") {
		t.Errorf("searched together, both ways: %v %v", related, err)
	}
	// Confirmed, discarded, deleted.
	if err := db.SetLearnedState(ctx, LearnSynonym, "kasse", "kassa", LearnConfirmed); err != nil {
		t.Fatal(err)
	}
	if synonyms, _ := db.LearnedSynonyms(ctx, []string{"kasse"}); len(synonyms) != 1 || !synonyms[0].Checked {
		t.Errorf("a confirmed synonym is checked: %+v", synonyms)
	}
	if err := db.SetLearnedState(ctx, LearnSynonym, "kasse", "kassa", LearnSeen); err == nil {
		t.Error("an administrator confirms or discards, nothing else")
	}
	if err := db.SetLearnedState(ctx, LearnSynonym, "kasse", "kassa", LearnDiscarded); err != nil {
		t.Fatal(err)
	}
	reformulate("u-dora")
	if synonyms, _ := db.LearnedSynonyms(ctx, []string{"kasse"}); len(synonyms) != 0 {
		t.Errorf("a discarded synonym is not in effect, and not learned again: %+v", synonyms)
	}
	if err := db.DeleteLearned(ctx, LearnSynonym, "kasse", "kassa"); err != nil {
		t.Fatal(err)
	}
	if got := learned(t, db, ctx); got["synonym:kasse>kassa"] != "" {
		t.Errorf("a deleted entry is gone: %v", got)
	}
	// Nothing that was only seen can be changed or deleted by its key.
	seen(t, db, ctx, "u-anna", "geheimprojekt", false, false)
	if err := db.DeleteLearned(ctx, LearnNoHits, "geheimprojekt", ""); err == nil {
		t.Error("what was only seen is not there for an administrator")
	}
}

// TestNotEveryPairIsASynonym: a search that opened a hit, one too long before, a code, and a query that only goes on
// typing are no reformulations.
func TestNotEveryPairIsASynonym(t *testing.T) {
	db := open(t)
	ctx := inMain()
	for _, who := range []string{"u-1", "u-2", "u-3"} {
		// The first search opened a hit already.
		seen(t, db, ctx, who, "drucker", true, true)
		seen(t, db, ctx, who, "printer", true, true)
		// Typing on.
		seen(t, db, ctx, who, "scan", true, false)
		seen(t, db, ctx, who, "scanner", true, true)
		// A code stays exact.
		seen(t, db, ctx, who, "e-1042", false, false)
		seen(t, db, ctx, who, "terminal", true, true)
	}
	for key := range learned(t, db, ctx) {
		if strings.HasPrefix(key, "synonym:") || (!strings.HasPrefix(key, "nohits:") && strings.Contains(key, "e-1042")) {
			t.Errorf("not learned: %s", key)
		}
	}
	if learned(t, db, ctx)["nohits:e-1042>"] != LearnLearned {
		t.Error("a code without hits is still one for the administrators")
	}
	// Too long ago: the search before is older than LearnReformulation.
	for _, who := range []string{"u-4", "u-5", "u-6"} {
		seen(t, db, ctx, who, "kasse", true, false)
		if _, err := db.pool.Exec(ctx, "UPDATE search_events SET at = at - interval '4 minutes'"); err != nil {
			t.Fatal(err)
		}
		seen(t, db, ctx, who, "kassa", true, true)
	}
	if got := learned(t, db, ctx); got["synonym:kasse>kassa"] != "" {
		t.Errorf("a search minutes before is no reformulation: %v", got)
	}
}

// TestSearchesExpire: a search is kept LearnKeep, the key of the hashes LearnSaltDays; with the key go every hash and
// what was seen but not learned. What was learned stays. Each tenant keeps its own.
func TestSearchesExpire(t *testing.T) {
	db := open(t)
	ctx := inMain()
	for _, who := range []string{"u-1", "u-2", "u-3"} {
		seen(t, db, ctx, who, "fahrtenbuch", false, false)
	}
	seen(t, db, ctx, "u-1", "geheim", false, false)
	count := func(table string) int {
		var n int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := db.ExpireSearches(ctx, time.Now()); err != nil || count("search_events") != 4 {
		t.Fatalf("fresh searches stay: %d %v", count("search_events"), err)
	}
	if err := db.ExpireSearches(ctx, time.Now().Add(LearnKeep+time.Minute)); err != nil || count("search_events") != 0 {
		t.Fatalf("a search goes after LearnKeep: %d %v", count("search_events"), err)
	}
	// geheim, and geheim with fahrtenbuch, were seen by one person only.
	if count("search_learned_people") != 2 || count("search_salts") != 1 {
		t.Fatalf("the hash of what was only seen waits for the key: %d", count("search_learned_people"))
	}
	if err := db.ExpireSearches(ctx, time.Now().AddDate(0, 0, LearnSaltDays+1)); err != nil {
		t.Fatal(err)
	}
	if count("search_learned_people") != 0 || count("search_salts") != 0 || count("search_learned WHERE state = 'seen'") != 0 {
		t.Errorf("with the key go the hashes and what was only seen")
	}
	if learned(t, db, ctx)["nohits:fahrtenbuch>"] != LearnLearned {
		t.Errorf("what was learned stays: %v", learned(t, db, ctx))
	}
	if err := db.ForgetSearches(ctx); err != nil || count("search_learned") != 0 {
		t.Errorf("forgetting deletes all of it: %v", err)
	}
}

// TestLearningInParallel: many people learning the same at once count once each, and it is learned exactly once.
func TestLearningInParallel(t *testing.T) {
	db := open(t)
	ctx := inMain()
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			who := fmt.Sprintf("u-%d", i)
			for _, q := range []string{"lager", "lagerplan"} {
				if err := db.LearnSearch(tenant.With(context.Background(), tenant.Main), who, SearchSeen{Query: q, Found: false}); err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	var people, times int
	var state string
	if err := db.pool.QueryRow(ctx, "SELECT people, times, state FROM search_learned WHERE kind = 'nohits' AND a = 'lager'").Scan(&people, &times, &state); err != nil {
		t.Fatal(err)
	}
	if people != LearnPeople || times != 20 || state != LearnLearned {
		t.Errorf("counted once each until learned: people %d, times %d, %s", people, times, state)
	}
}

// TestEachTenantLearnsForItself: what people of one tenant searched teaches another nothing, and the same person counts
// under another hash there.
func TestEachTenantLearnsForItself(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	for _, who := range []string{"u-1", "u-2", "u-3"} {
		seen(t, db, ctx, who, "kasse", true, false)
		seen(t, db, ctx, who, "kassa", true, true)
	}
	if synonyms, err := db.LearnedSynonyms(acme, []string{"kasse"}); err != nil || len(synonyms) != 0 {
		t.Errorf("acme does not get what Main learned: %+v %v", synonyms, err)
	}
	if got := learned(t, db, acme); len(got) != 0 {
		t.Errorf("nor sees it: %v", got)
	}
	if err := db.DeleteLearned(acme, LearnSynonym, "kasse", "kassa"); err == nil {
		t.Error("nor deletes it")
	}
	if err := db.ForgetSearches(acme); err != nil {
		t.Fatal(err)
	}
	if got := learned(t, db, ctx); got["synonym:kasse>kassa"] != LearnLearned {
		t.Errorf("forgetting in acme leaves Main as it was: %v", got)
	}
	seen(t, db, acme, "u-1", "kasse", true, false)
	var main, other string
	_ = db.pool.QueryRow(ctx, "SELECT salt::text FROM search_salts").Scan(&main)
	_ = db.pool.QueryRow(acme, "SELECT salt::text FROM search_salts").Scan(&other)
	if main == "" || main == other {
		t.Error("each tenant has a key of its own")
	}
}
