// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// readsOf is what a reader gets of the class access of others, by the detail of each entry, with whether it shows its
// actor by name; and whether any entry of the answer stands under a pseudonym.
func readsOf(t *testing.T, db *DB, ctx context.Context, who Actor, f LogFilter) (map[string]bool, bool) {
	t.Helper()
	got, err := db.LogEntries(ctx, who, f)
	if err != nil {
		t.Fatal(err)
	}
	out, pseudonyms := map[string]bool{}, false
	for _, e := range got {
		if e.Pseudonym != "" || strings.HasPrefix(e.Actor, "p-") {
			pseudonyms = true
		}
		if e.Class == LogClassAccess && e.Actor != who.ID {
			out[e.Detail] = !e.Masked && e.Pseudonym == "" && !strings.HasPrefix(e.Actor, "p-")
		}
	}
	return out, pseudonyms
}

// answer is what a reader gets of the log, without the readings of the log, which each reading adds: action, actor,
// object and detail of each entry, in order.
func answer(t *testing.T, db *DB, ctx context.Context, who Actor, f LogFilter) []string {
	t.Helper()
	got, err := db.LogEntries(ctx, who, f)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range got {
		if e.Action != LogRead {
			out = append(out, e.Action+"|"+e.Actor+"|"+e.Object+"|"+e.Detail)
		}
	}
	return out
}

// TestTheAuditorReadsTheReadsOfOthersOnlyWithinARelease: the class access of others, who read what, the auditor reads
// only within a release a second person decided, in its time span, on the objects kept at its decision and of its
// pseudonym, by name; outside one not at all, under no pseudonym, in no number and on no page (T-201, the maintainer's
// option C of 2026-12-31). The case of the finding: an administrator who is an auditor too read the opening of a page
// under a pseudonym and its change by name, and the two tied the pseudonym to the person; now the opening does not
// show. The other classes stay as they were, and their own reads everyone reads.
func TestTheAuditorReadsTheReadsOfOthersOnlyWithinARelease(t *testing.T) {
	db, ctx := setup(t)
	on := DefaultLogSettings()
	on.AccessOn, on.AccessConfirmed = true, "the works agreement of 2026-12-31"
	if err := db.SetLogSettings(ctx, on); err != nil {
		t.Fatal(err)
	}
	auditor, both := Actor{ID: carl.ID, Auditor: true}, Actor{ID: carl.ID, Admin: true, Auditor: true}
	second, admin := Actor{ID: dora.ID, Auditor: true}, Actor{ID: dora.ID, Admin: true}
	place, err := db.CreateCollection(ctx, anna, "Place", "")
	if err != nil {
		t.Fatal(err)
	}
	inside, err := db.CreatePage(ctx, anna, "Inside", place.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateCollection(ctx, anna, "Other", "")
	if err != nil {
		t.Fatal(err)
	}
	later, err := db.CreatePage(ctx, anna, "Later", other.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The other classes: bob changes the page and grants on it (the details name nobody, so that they read the same
	// under a pseudonym); carl, the auditor, reads it himself.
	if err := db.Log(ctx, bob.ID, LogChange, inside.ID, "a change"); err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, bob.ID, LogGrant, inside.ID, "a grant"); err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, carl.ID, LogOpen, inside.ID, "carl read"); err != nil {
		t.Fatal(err)
	}
	readers := map[string]Actor{"the auditor": auditor, "an administrator who is the auditor": both}
	filters := func() []LogFilter {
		return []LogFilter{{Limit: 500}, {Object: inside.ID, Limit: 500}, {Actor: bob.ID, Reason: "a complaint", Limit: 500},
			{Actor: bob.Login, Reason: "a complaint", Limit: 500}, {Actor: pseudonymOf(t, db, ctx, bob.ID), Reason: "a complaint", Limit: 500},
			{Before: 1 << 30, Limit: 500}}
	}
	// What each reader gets before anyone else read anything.
	before := map[string][]string{}
	for name, who := range readers {
		for i, f := range filters() {
			before[name+string(rune('a'+i))] = answer(t, db, ctx, who, f)
		}
	}

	// The reads of others, each with a moment of its own (the hourly line would join them otherwise): within the time
	// span of a release to come and outside it, on the place, below it, elsewhere and on a page moved below it after
	// the decision.
	now := time.Now()
	for _, r := range []struct {
		who, object, detail string
		ago                 time.Duration
	}{
		{bob.ID, inside.ID, "bob inside", 30 * time.Minute},
		{bob.ID, place.ID, "bob at the place", 40 * time.Minute},
		{bob.ID, other.ID, "bob elsewhere", 30 * time.Minute},
		{bob.ID, inside.ID, "bob before", 3 * time.Hour},
		{bob.ID, inside.ID, "bob after", 5 * time.Minute},
		{bob.ID, later.ID, "bob later", 30 * time.Minute},
		{anna.ID, inside.ID, "anna inside", 35 * time.Minute},
	} {
		if _, err := db.pool.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail, via, at) VALUES ($1, $2, $3, $4, '', $5)`,
			r.who, LogOpen, r.object, r.detail, now.Add(-r.ago)); err != nil {
			t.Fatal(err)
		}
	}
	none := map[string]bool{}
	check := func(when string, who Actor, want map[string]bool) {
		t.Helper()
		for _, f := range filters() {
			got, pseudonyms := readsOf(t, db, ctx, who, f)
			if f.Object == inside.ID || f.Actor != "" {
				// Narrowed, the answer holds what the filter meets of want and no more.
				if len(want) == 0 && len(got) != 0 {
					t.Errorf("%s, %+v with %+v: %v", when, who, f, got)
				}
				for d := range got {
					if !want[d] {
						t.Errorf("%s, %+v with %+v reads %q", when, who, f, d)
					}
				}
			} else if !maps.Equal(got, want) {
				t.Errorf("%s, %+v with %+v: %v, want %v", when, who, f, got, want)
			}
			if who.Admin && pseudonyms {
				t.Errorf("%s, an administrator who is the auditor reads a pseudonym with %+v", when, f)
			}
		}
	}
	for name, who := range readers {
		check("without a release, "+name, who, none)
		// The answer is the one without the reads of others: no number, no short page, no entry more.
		for i, f := range filters() {
			if got := answer(t, db, ctx, who, f); !slices.Equal(got, before[name+string(rune('a'+i))]) {
				t.Errorf("without a release %s reads with %+v\n%q\nwant, as before the reads of others,\n%q", name, f, got, before[name+string(rune('a'+i))])
			}
		}
	}
	// Page by page, one entry each, the auditor reads the whole answer: no page comes short of what it hides.
	for name, who := range readers {
		whole := answerEntries(t, db, ctx, who)
		for k := 1; k < len(whole); k++ {
			page, err := db.LogEntries(ctx, who, LogFilter{Before: whole[k-1].ID, Limit: 1})
			if err != nil {
				t.Fatal(err)
			}
			if len(page) != 1 || page[0].ID != whole[k].ID || page[0].Class == LogClassAccess && page[0].Actor != carl.ID {
				t.Errorf("%s, the page before %d: %+v, want entry %d", name, whole[k-1].ID, page, whole[k].ID)
			}
		}
	}
	// The case of the finding: the change shows by name, the opening of the same page not at all.
	all, err := db.LogEntries(ctx, both, LogFilter{Object: inside.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(all, func(e Entry) bool { return e.Action == LogChange && byName(e, bob.ID) }) ||
		slices.ContainsFunc(all, func(e Entry) bool { return e.Action == LogOpen && e.Actor != carl.ID }) {
		t.Errorf("an administrator who is the auditor on the page: %+v", all)
	}
	// Their own read everyone reads.
	for name, who := range readers {
		if !slices.Contains(answer(t, db, ctx, who, LogFilter{Object: inside.ID, Limit: 500}), LogOpen+"|"+carl.ID+"|"+inside.ID+"|carl read") {
			t.Errorf("%s no longer reads his own read", name)
		}
	}
	// The auditor reads the other classes as before: under the pseudonym, and the administrator by name.
	if e := entryOf(t, db, ctx, auditor, "a grant"); e.Pseudonym != pseudonymOf(t, db, ctx, bob.ID) {
		t.Errorf("the auditor reads the grant of bob: %+v", e)
	}
	if e := entryOf(t, db, ctx, both, "a grant"); !byName(e, bob.ID) {
		t.Errorf("an administrator who is the auditor reads the grant of bob: %+v", e)
	}

	// Asked, the release shows nothing yet; released by a second person, its time span and objects by name.
	asked := LogReleaseAsk{Reason: "a complaint, case 7", Since: now.Add(-time.Hour), Until: now.Add(-15 * time.Minute), Object: place.ID}
	id, err := db.AskLogRelease(ctx, auditor, asked)
	if err != nil {
		t.Fatal(err)
	}
	for name, who := range readers {
		check("asked, "+name, who, none)
	}
	if err := db.DecideLogRelease(ctx, admin, id, true); err != nil {
		t.Fatal(err)
	}
	// A page moved below the place after the decision stays outside (B-30).
	if _, err := db.Move(ctx, later.ID, anna.ID, place.ID, ""); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"bob inside": true, "bob at the place": true, "anna inside": true}
	for name, who := range readers {
		check("released, "+name, who, want)
	}
	// Nobody else reads by the release of carl.
	for name, who := range map[string]Actor{"another auditor": second, "an administrator": admin, "bob": {ID: bob.ID}} {
		check("released, "+name, who, none)
	}
	// Withdrawn, it shows nothing.
	if err := db.WithdrawLogRelease(ctx, auditor, id); err != nil {
		t.Fatal(err)
	}
	for name, who := range readers {
		check("withdrawn, "+name, who, none)
	}

	// A release of a pseudonym shows the reads of its person in its time span, on every object, and nobody else's.
	of, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "bob, case 8", Since: asked.Since, Until: asked.Until,
		Pseudonym: pseudonymOf(t, db, ctx, bob.ID)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DecideLogRelease(ctx, second, of, true); err != nil {
		t.Fatal(err)
	}
	want = map[string]bool{"bob inside": true, "bob at the place": true, "bob elsewhere": true, "bob later": true}
	check("bob released", auditor, want)
	// Run out, on the clock of the database, it shows nothing.
	if _, err := asWriter(t, db).pool.Exec(ctx, "UPDATE log_releases SET expires_at = now() - interval '1 second' WHERE id = $1", of); err != nil {
		t.Fatal(err)
	}
	check("run out", auditor, none)

	// The self-disclosure of the auditor holds his own read and none of others.
	mine, err := db.Disclosure(ctx, carl.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range mine {
		if e.Class == LogClassAccess && e.Actor != carl.ID {
			t.Errorf("the self-disclosure of the auditor holds a read of another: %+v", e)
		}
	}
	// Nothing was deleted: the reads are all still there, for the retention to take.
	var kept int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE class = $1", LogClassAccess).Scan(&kept); err != nil || kept != 8 {
		t.Errorf("the reads kept: %d, %v", kept, err)
	}
}

// TestTheExpiryOfReadsNamesNoNumber: the entry the expiry writes for the class access tells that reads went, not how
// many, to every reader of the log: a count of the reads that went is a count of the reads of an hour, outside any
// release (T-201). The entry itself keeps its number, in the chain of the class audit; the other classes keep theirs.
func TestTheExpiryOfReadsNamesNoNumber(t *testing.T) {
	db, ctx := setup(t)
	for _, r := range []struct{ action, detail string }{{LogOpen, "old read"}, {LogOpen, "older read"}, {LogChange, "old change"}} {
		if _, err := db.pool.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail, via, at) VALUES ($1, $2, '', $3, '', now() - interval '400 days')`,
			bob.ID, r.action, r.detail); err != nil {
			t.Fatal(err)
		}
	}
	if gone, err := db.ExpireLog(ctx); err != nil || gone != 3 {
		t.Fatalf("the expiry: %d gone, %v", gone, err)
	}
	var stored []string
	rows, err := db.pool.Query(ctx, "SELECT detail FROM audit_log WHERE action = $1 ORDER BY id", LogExpired)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		stored = append(stored, d)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored, []string{"versions: 1 entries older than 365 days", "access: 2 entries older than 90 days"}) {
		t.Errorf("the entries of the expiry as stored: %q", stored)
	}
	for name, who := range map[string]Actor{"the auditor": {ID: carl.ID, Auditor: true}, "an administrator who is the auditor": {ID: carl.ID, Admin: true, Auditor: true},
		"an administrator": {ID: dora.ID, Admin: true}} {
		var read []string
		for _, e := range answerEntries(t, db, ctx, who) {
			if e.Action == LogExpired {
				read = append(read, e.Detail)
			}
		}
		if !slices.Equal(read, []string{"access: entries older than 90 days", "versions: 1 entries older than 365 days"}) {
			t.Errorf("%s reads the expiry as %q", name, read)
		}
	}
}

// answerEntries is the log as a reader gets it, without a filter.
func answerEntries(t *testing.T, db *DB, ctx context.Context, who Actor) []Entry {
	t.Helper()
	got, err := db.LogEntries(ctx, who, LogFilter{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	return got
}
