// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/jackc/pgx/v5/pgconn"
)

// pseudonymOf is the pseudonym of an account in the log of the tenant of ctx.
func pseudonymOf(t *testing.T, db *DB, ctx context.Context, id string) string {
	t.Helper()
	var p string
	if err := db.pool.QueryRow(ctx, "SELECT log_pseudonym($1)", id).Scan(&p); err != nil || !strings.HasPrefix(p, "p-") {
		t.Fatalf("the pseudonym of %s: %q, %v", id, p, err)
	}
	return p
}

// entryOf is the entry of the log with the detail, as the actor reads it; found tells whether they read it at all.
func entryOf(t *testing.T, db *DB, ctx context.Context, actor Actor, detail string) Entry {
	t.Helper()
	entries, err := db.LogEntries(ctx, actor, LogFilter{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Detail == detail || strings.HasPrefix(e.Detail, detail) {
			return e
		}
	}
	t.Fatalf("%s reads no entry %q: %+v", actor.ID, detail, entries)
	return Entry{}
}

// byName tells whether an entry shows its actor by name.
func byName(e Entry, actor string) bool { return !e.Masked && e.Actor == actor && e.Pseudonym == "" }

// TestTheAuditorReadsOthersUnderAPseudonym: the auditor reads the entries of others under a pseudonym of the account,
// the same in every reading, another in another tenant, and the detail without the names of the tenant (T-133). Their
// own entries and an administrator read by name. A filter by person meets what the reader sees: a pseudonym only the
// entries under it, a name or an ID none of them.
func TestTheAuditorReadsOthersUnderAPseudonym(t *testing.T) {
	db, ctx := setup(t)
	auditor, admin := Actor{ID: carl.ID, Auditor: true}, Actor{ID: dora.ID, Admin: true}
	both := Actor{ID: dora.ID, Admin: true, Auditor: true}
	for _, e := range []struct{ who, detail string }{
		{anna.ID, "read for person Bob (u-bob)"},
		{bob.ID, "something of bob"},
		{carl.ID, "something of carl"},
	} {
		if err := db.Log(ctx, e.who, LogGrant, "", e.detail); err != nil {
			t.Fatal(err)
		}
	}
	ofAnna, ofBob := pseudonymOf(t, db, ctx, anna.ID), pseudonymOf(t, db, ctx, bob.ID)
	if ofAnna == ofBob || ofAnna != pseudonymOf(t, db, ctx, anna.ID) {
		t.Errorf("the pseudonyms: anna %s, bob %s", ofAnna, ofBob)
	}
	e := entryOf(t, db, ctx, auditor, "read for person ")
	if e.Actor != ofAnna || e.ActorName != ofAnna || e.Pseudonym != ofAnna || !e.Masked || strings.Contains(e.Detail, "Bob") || strings.Contains(e.Detail, bob.ID) {
		t.Errorf("the auditor reads the entry of anna: %+v", e)
	}
	if e := entryOf(t, db, ctx, auditor, "something of carl"); !byName(e, carl.ID) {
		t.Errorf("the auditor reads their own entry: %+v", e)
	}
	for name, who := range map[string]Actor{"an administrator": admin, "an administrator who is an auditor": both} {
		if e := entryOf(t, db, ctx, who, "read for person Bob (u-bob)"); !byName(e, anna.ID) {
			t.Errorf("%s reads the entry of anna: %+v", name, e)
		}
	}
	filter := func(who Actor, actor string) []Entry {
		t.Helper()
		got, err := db.LogEntries(ctx, who, LogFilter{Actor: actor, Reason: "a complaint, case 7"})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := filter(auditor, ofAnna); len(got) != 1 || got[0].Actor != ofAnna {
		t.Errorf("the auditor by the pseudonym of anna: %+v", got)
	}
	for name, got := range map[string][]Entry{
		"the auditor by the ID of anna":             filter(auditor, anna.ID),
		"the auditor by the login of anna":          filter(auditor, anna.Login),
		"an administrator by the pseudonym of anna": filter(admin, ofAnna),
		"an administrator auditor by the pseudonym": filter(both, ofAnna),
		"the auditor by a pseudonym nobody has":     filter(auditor, "p-000000000000"),
	} {
		if len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// A reading by pseudonym needs a reason and is logged with it, never with whom it stands for.
	if _, err := db.LogEntries(ctx, auditor, LogFilter{Actor: ofAnna}); !errors.Is(err, ErrLogReason) {
		t.Errorf("by pseudonym without a reason: %v", err)
	}
	if got := logReads(t, db, ctx, carl.ID); !slices.Contains(got, "actor "+ofAnna+": a complaint, case 7") {
		t.Errorf("the readings of the auditor: %q", got)
	}
	// The self-disclosure of anna tells each reading of her entries, by her ID or by her pseudonym, never who read nor
	// the pseudonym; that of bob tells none of them.
	var byID, byPseudonym int
	if err := db.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE detail ~ ('^actor ' || $2 || '(,|:|$)')),
		count(*) FILTER (WHERE detail ~ ('^actor ' || $3 || '(,|:|$)')) FROM audit_log WHERE action = $1`, LogRead, anna.ID, ofAnna).Scan(&byID, &byPseudonym); err != nil {
		t.Fatal(err)
	}
	told := func(who string) (n int) {
		t.Helper()
		mine, err := db.Disclosure(ctx, who)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range mine {
			if e.Action == LogRead && e.Actor != who {
				if e.Detail != "your entries were read" || e.Actor != "" || strings.Contains(e.Detail, "p-") {
					t.Errorf("the self-disclosure of %s: %+v", who, e)
				}
				n++
			}
		}
		return n
	}
	if got := told(anna.ID); byPseudonym == 0 || got != byID+byPseudonym {
		t.Errorf("anna is told of %d readings, want %d by ID and %d by pseudonym", got, byID, byPseudonym)
	}
	if got := told(bob.ID); got != 0 {
		t.Errorf("bob is told of %d readings", got)
	}
	// In another tenant the same account has another pseudonym.
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	if p := pseudonymOf(t, db, acme, anna.ID); p == ofAnna {
		t.Errorf("anna has the pseudonym %s in both tenants", p)
	}
	// The pool reads no salt.
	var pgErr *pgconn.PgError
	if _, err := db.pool.Exec(ctx, "SELECT salt FROM log_salts"); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("the pool reads the salts: %v", err)
	}
}

// TestTwoPeopleReleaseTheAuditView: an auditor asks, a second person releases (T-133), and the auditor who asked reads by
// name the entries of the release for 24 hours: in its time span, below its object and of its pseudonym; nothing else,
// nobody else. Nobody releases what they asked, no agent asks or decides, nor a delegated administrator or a person; a
// release of another tenant shows nothing here. Withdrawn, refused or expired, it shows nothing. Each step is an
// entry of the class audit.
func TestTwoPeopleReleaseTheAuditView(t *testing.T) {
	db, ctx := setup(t)
	auditor, second, admin := Actor{ID: carl.ID, Auditor: true}, Actor{ID: bob.ID, Auditor: true}, Actor{ID: dora.ID, Admin: true}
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
	log := func(who, object, detail string) {
		t.Helper()
		if err := db.Log(ctx, who, LogGrant, object, detail); err != nil {
			t.Fatal(err)
		}
	}
	// The details name nobody, so that they read the same under a pseudonym; the last one is older than the release.
	log(anna.ID, inside.ID, "one inside")
	log(anna.ID, place.ID, "two at the place")
	log(anna.ID, other.ID, "three elsewhere")
	log(dora.ID, inside.ID, "four inside")
	if _, err := db.pool.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail, via, at) VALUES ($1, $2, $3, 'five before', '', now() - interval '3 hours')`,
		anna.ID, LogGrant, inside.ID); err != nil {
		t.Fatal(err)
	}
	ofAnna := pseudonymOf(t, db, ctx, anna.ID)
	now := time.Now()
	ask := LogReleaseAsk{Reason: "a complaint, case 7", Since: now.Add(-time.Hour), Until: now.Add(time.Hour), Object: place.ID, Pseudonym: ofAnna}

	// Who may ask.
	for name, c := range map[string]struct {
		ctx   context.Context
		actor Actor
	}{
		"an administrator":          {ctx, admin},
		"an agent of the auditor":   {asAgent(carl), auditor},
		"a delegated administrator": {ctx, Actor{ID: dora.ID, Delegate: true}},
	} {
		if _, err := db.AskLogRelease(c.ctx, c.actor, ask); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s asks for a release: %v", name, err)
		}
	}
	for name, bad := range map[string]LogReleaseAsk{
		"without a reason":        {Since: ask.Since, Until: ask.Until},
		"ending before it starts": {Reason: "x", Since: ask.Until, Until: ask.Since},
		"of an unknown object":    {Reason: "x", Since: ask.Since, Until: ask.Until, Object: "nothing"},
		"of an unknown pseudonym": {Reason: "x", Since: ask.Since, Until: ask.Until, Pseudonym: "p-000000000000"},
	} {
		if _, err := db.AskLogRelease(ctx, auditor, bad); !errors.Is(err, ErrLogReleaseAsk) {
			t.Errorf("a release %s: %v", name, err)
		}
	}
	id, err := db.AskLogRelease(ctx, auditor, ask)
	if err != nil {
		t.Fatal(err)
	}
	shown := func(who Actor) map[string]bool {
		t.Helper()
		out := map[string]bool{}
		for _, d := range []string{"one inside", "two at the place", "three elsewhere", "four inside", "five before"} {
			e := entryOf(t, db, ctx, who, d)
			out[d] = byName(e, map[bool]string{true: dora.ID, false: anna.ID}[d == "four inside"])
		}
		return out
	}
	none := map[string]bool{"one inside": false, "two at the place": false, "three elsewhere": false, "four inside": false, "five before": false}
	if got := shown(auditor); !maps.Equal(got, none) {
		t.Errorf("asked, not released: %v", got)
	}
	// Who may decide.
	for name, c := range map[string]struct {
		ctx   context.Context
		actor Actor
	}{
		"the auditor who asked":                          {ctx, auditor},
		"the auditor who asked, as an administrator too": {ctx, Actor{ID: carl.ID, Admin: true, Auditor: true}},
		"an agent of an administrator":                   {asAgent(dora), admin},
		"a delegated administrator":                      {ctx, Actor{ID: dora.ID, Delegate: true}},
		"a person":                                       {ctx, Actor{ID: anna.ID}},
	} {
		for _, release := range []bool{true, false} {
			if err := db.DecideLogRelease(c.ctx, c.actor, id, release); !errors.Is(err, ErrNotAllowed) {
				t.Errorf("%s decides (%v): %v", name, release, err)
			}
		}
		// Who asked may withdraw and list; the others may not.
		if c.actor.ID == carl.ID {
			continue
		}
		if err := db.WithdrawLogRelease(c.ctx, c.actor, id); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s withdraws: %v", name, err)
		}
		if _, err := db.LogReleases(c.ctx, c.actor); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s lists the releases: %v", name, err)
		}
	}
	// Another tenant knows no release of main, and its release shows nothing here.
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	if err := db.DecideLogRelease(acme, admin, id, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("acme releases a release of main: %v", err)
	}
	if err := db.Log(acme, anna.ID, LogGrant, "", "anna in acme"); err != nil {
		t.Fatal(err)
	}
	theirs, err := db.AskLogRelease(acme, auditor, LogReleaseAsk{Reason: "of acme", Since: ask.Since, Until: ask.Until})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DecideLogRelease(acme, admin, theirs, true); err != nil {
		t.Fatal(err)
	}
	if got := shown(auditor); !maps.Equal(got, none) {
		t.Errorf("a release of acme: %v", got)
	}

	// An administrator releases: within the release by name, outside it under the pseudonym.
	if err := db.DecideLogRelease(ctx, admin, id, true); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"one inside": true, "two at the place": true, "three elsewhere": false, "four inside": false, "five before": false}
	if got := shown(auditor); !maps.Equal(got, want) {
		t.Errorf("released: %v, want %v", got, want)
	}
	if got := shown(second); !maps.Equal(got, none) {
		t.Errorf("another auditor reads by the release of carl: %v", got)
	}
	if err := db.DecideLogRelease(ctx, second, id, false); !errors.Is(err, ErrLogReleaseClosed) {
		t.Errorf("a second decision: %v", err)
	}
	// After 24 hours, on the clock of the database, it shows nothing.
	var hours float64
	if err := db.pool.QueryRow(ctx, "SELECT extract(epoch FROM expires_at - decided_at) / 3600 FROM log_releases WHERE id = $1", id).Scan(&hours); err != nil || hours != 24 {
		t.Errorf("the release holds %v hours, %v", hours, err)
	}
	if _, err := asWriter(t, db).pool.Exec(ctx, "UPDATE log_releases SET expires_at = now() - interval '1 second' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if got := shown(auditor); !maps.Equal(got, none) {
		t.Errorf("expired: %v", got)
	}
	if err := db.WithdrawLogRelease(ctx, auditor, id); !errors.Is(err, ErrLogReleaseClosed) {
		t.Errorf("withdrawing an expired release: %v", err)
	}

	// Another auditor releases a release of the whole span; withdrawn by who asked, it shows nothing.
	whole, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "the whole span", Since: ask.Since, Until: ask.Until})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DecideLogRelease(ctx, second, whole, true); err != nil {
		t.Fatal(err)
	}
	if got := shown(auditor); !maps.Equal(got, map[string]bool{"one inside": true, "two at the place": true, "three elsewhere": true, "four inside": true, "five before": false}) {
		t.Errorf("the whole span released: %v", got)
	}
	if err := db.WithdrawLogRelease(ctx, auditor, whole); err != nil {
		t.Fatal(err)
	}
	if got := shown(auditor); !maps.Equal(got, none) {
		t.Errorf("withdrawn: %v", got)
	}
	refused, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "refused", Since: ask.Since, Until: ask.Until})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DecideLogRelease(ctx, admin, refused, false); err != nil {
		t.Fatal(err)
	}
	if got := shown(auditor); !maps.Equal(got, none) {
		t.Errorf("refused: %v", got)
	}

	// The list, with the state of each; the account behind a pseudonym is never part of it.
	list, err := db.LogReleases(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	states := map[int64]string{}
	for _, r := range list {
		states[r.ID] = r.State
		if r.ID == id && (r.Pseudonym != ofAnna || r.ObjectTitle != "Place" || r.DecidedBy != dora.ID || r.AskedByName != carl.Name) {
			t.Errorf("the release in the list: %+v", r)
		}
	}
	if !maps.Equal(states, map[int64]string{id: LogReleaseStateExpired, whole: LogReleaseStateWithdrawn, refused: LogReleaseStateRefused}) {
		t.Errorf("the states: %v", states)
	}
	// Every step is an entry of the class audit.
	rows, err := db.pool.Query(ctx, "SELECT action, class, actor FROM audit_log WHERE action LIKE 'log release%' OR action = $1 ORDER BY id", LogReleased)
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	for rows.Next() {
		var action, class, actor string
		if err := rows.Scan(&action, &class, &actor); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, action+" "+class+" "+actor)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	wantSteps := []string{
		"log release asked audit u-carl", "log released audit u-dora",
		"log release asked audit u-carl", "log released audit u-bob", "log release withdrawn audit u-carl",
		"log release asked audit u-carl", "log release refused audit u-dora",
	}
	if !slices.Equal(steps, wantSteps) {
		t.Errorf("the steps in the log:\n%q\nwant\n%q", steps, wantSteps)
	}

	// Nothing of a release ties a pseudonym to a person, for an auditor without a release: the list names who asked
	// and who decided, so the steps in the log show by name too, never under a pseudonym; no entry under a pseudonym
	// carries the ID of a release or a moment of one.
	moments := []time.Time{}
	for _, r := range list {
		moments = append(moments, r.AskedAt, r.DecidedAt, r.WithdrawnAt)
	}
	for name, who := range map[string]Actor{"the auditor who asked": auditor, "another auditor": second} {
		entries, err := db.LogEntries(ctx, who, LogFilter{Limit: 500})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if slices.Contains(releaseActions, e.Action) && (e.Masked || e.Pseudonym != "") {
				t.Errorf("%s reads a step of a release under a pseudonym: %+v", name, e)
			}
			if !e.Masked {
				continue
			}
			for _, r := range list {
				if strings.Contains(e.Detail, fmt.Sprintf("release %d", r.ID)) {
					t.Errorf("%s reads release %d under a pseudonym: %+v", name, r.ID, e)
				}
			}
			if slices.ContainsFunc(moments, func(m time.Time) bool { return !m.IsZero() && m.Equal(e.At) }) {
				t.Errorf("%s reads an entry at the moment of a step of a release under a pseudonym: %+v", name, e)
			}
		}
	}
	// The self-disclosure of the auditor holds what they asked, with the pseudonym and no person.
	mine, err := db.Disclosure(ctx, carl.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range mine {
		if strings.Contains(e.Detail, ofAnna) && (strings.Contains(e.Detail, anna.ID) || strings.Contains(e.Detail, anna.Name) || strings.Contains(e.Detail, anna.Login)) {
			t.Errorf("the self-disclosure of carl ties the pseudonym to anna: %+v", e)
		}
	}
	// Whoever manages the object of a release reads none of its steps, by person neither: the inquiry may be about them.
	for _, f := range []LogFilter{{}, {Object: place.ID}, {Actor: carl.ID, Reason: "who asks about the place"}, {Actor: dora.ID, Reason: "who decides"}} {
		entries, err := db.LogEntries(ctx, Actor{ID: anna.ID}, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if slices.Contains(releaseActions, e.Action) {
				t.Errorf("anna, who owns the place, reads a step of a release with %+v: %+v", f, e)
			}
		}
	}

	// A release goes with the retention of the class audit, on the clock of the database: closed or never decided
	// (B-34), with its reason and the account behind its pseudonym; one that shows names now stays until it runs out,
	// and one asked lately stays too.
	open, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "never decided", Since: ask.Since, Until: ask.Until, Pseudonym: ofAnna})
	if err != nil {
		t.Fatal(err)
	}
	young, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "asked lately", Since: ask.Since, Until: ask.Until})
	if err != nil {
		t.Fatal(err)
	}
	running, err := db.AskLogRelease(ctx, auditor, LogReleaseAsk{Reason: "shows names now", Since: ask.Since, Until: ask.Until})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DecideLogRelease(ctx, admin, running, true); err != nil {
		t.Fatal(err)
	}
	if _, err := asWriter(t, db).pool.Exec(ctx, "UPDATE log_releases SET asked_at = now() - interval '400 days' WHERE id = ANY($1)",
		[]int64{refused, whole, open, running}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExpireLog(ctx); err != nil {
		t.Fatal(err)
	}
	left, err := db.LogReleases(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, r := range left {
		ids = append(ids, r.ID)
	}
	if slices.Contains(ids, refused) || slices.Contains(ids, whole) || slices.Contains(ids, open) || !slices.Contains(ids, young) ||
		!slices.Contains(ids, running) || !slices.Contains(ids, id) {
		t.Errorf("after the retention: %v, want %d, %d and %d without %d, %d and %d", ids, young, running, id, refused, whole, open)
	}
	var kept int
	if err := asWriter(t, db).pool.QueryRow(ctx, "SELECT count(*) FROM log_releases WHERE id = $1", open).Scan(&kept); err != nil || kept != 0 {
		t.Errorf("the account behind the pseudonym of a release never decided is kept: %d, %v", kept, err)
	}
}
