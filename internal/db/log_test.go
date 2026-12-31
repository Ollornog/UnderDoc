// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestTheLog: opening is kept once an hour, changes of rights each time; administrators read all of it, everyone else
// what they did and what happened to what they manage; what lies in private notes shows to its owner alone (ADR-29).
func TestTheLog(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if err := db.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	team, _ := db.createShared(ctx, anna, "Team")
	notes, _ := db.Collections(ctx, anna.ID)
	on := DefaultLogSettings()
	on.AccessOn, on.AccessConfirmed = true, "u-carl"
	if err := db.SetLogSettings(ctx, on); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := db.Log(ctx, bob.ID, LogOpen, team.ID, ""); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := db.Log(ctx, anna.ID, LogGrant, team.ID, "person u-bob read"); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Log(ctx, anna.ID, LogOpen, notes[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, carl.ID, LogOpen, "", ""); err != nil {
		t.Fatal(err)
	}
	// The reads of others only the auditor reads (T-186).
	all, err := db.LogEntries(ctx, Actor{ID: carl.ID, Auditor: true}, LogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	// anna's two grants are two, carl's own line; anna's notes stay hers. The auditor reads the others under their
	// pseudonyms (T-133), and bob's openings, one line, not at all without a release (T-201).
	if len(all) != 3 || all[0].Actor != carl.ID || all[len(all)-1].ActorName != pseudonymOf(t, db, ctx, anna.ID) || all[len(all)-1].ObjectTitle != "Team" ||
		slices.ContainsFunc(all, func(e Entry) bool { return e.Action == LogOpen && e.Actor != carl.ID }) {
		t.Fatalf("an auditor reads the log without anna's notes: %+v", all)
	}
	mine, _ := db.LogEntries(ctx, Actor{ID: anna.ID}, LogFilter{})
	if len(mine) != 3 {
		t.Errorf("anna reads what she did and her notes, and of Team, which she owns, not bob's read: %d", len(mine))
	}
	bobs, _ := db.LogEntries(ctx, Actor{ID: bob.ID}, LogFilter{})
	if len(bobs) != 1 || bobs[0].Action != LogOpen {
		t.Errorf("bob reads what he did: %+v", bobs)
	}
	if only, _ := db.LogEntries(ctx, Actor{ID: anna.ID}, LogFilter{Object: team.ID, Actor: anna.ID}); len(only) != 2 {
		t.Errorf("narrowed to anna on Team: %d", len(only))
	}
	if page, _ := db.LogEntries(ctx, Actor{ID: carl.ID, Auditor: true}, LogFilter{Before: all[1].ID, Limit: 1}); len(page) != 1 || page[0].ID != all[2].ID {
		t.Errorf("the next page: %+v", page)
	}
}

// TestTheLogKeepsItsDays: each class of the log keeps its entries its own number of days, each tenant its own; versions
// and audit a year by default, reads 90 days; the job that empties the trash deletes what is older, only in the tenant it
// is older for, and logs what it deleted (ADR-29, T-44). The time is staged: entries are dated back from now; the expiry
// counts on the clock of the database (T-157), so two years on is the log aged by two years.
func TestTheLogKeepsItsDays(t *testing.T) {
	db := open(t)
	ctx := inMain()
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	if s, err := db.LogSettingsOf(ctx); err != nil || s.AuditDays != 365 || s.VersionsDays != 365 || s.AccessDays != 90 || s.AccessOn {
		t.Fatalf("a year for versions and audit, 90 days for reads, reads off by default: %+v %v", s, err)
	}
	set := func(c context.Context, versions, audit, access int) error {
		s, err := db.LogSettingsOf(c)
		if err != nil {
			t.Fatal(err)
		}
		s.VersionsDays, s.AuditDays, s.AccessDays = versions, audit, access
		return db.SetLogSettings(c, s)
	}
	for _, bad := range [][3]int{{29, 365, 90}, {3651, 365, 90}, {365, 29, 90}, {365, 3651, 90}, {365, 365, 6}, {365, 365, 366}, {0, 0, 0}} {
		if err := set(ctx, bad[0], bad[1], bad[2]); !errors.Is(err, ErrLogKeep) {
			t.Errorf("%v days: %v", bad, err)
		}
	}
	// One entry of each class in each tenant at each age, in days.
	now := time.Now()
	ages := []int{10, 100, 364, 366, 4000}
	actions := map[string]string{LogClassVersions: LogChange, LogClassAudit: LogGrant, LogClassAccess: LogOpen}
	for _, c := range []context.Context{ctx, acme} {
		for _, action := range actions {
			for _, age := range ages {
				if _, err := db.pool.Exec(c, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', $1, $2, $3)",
					action, strconv.Itoa(age), now.AddDate(0, 0, -age)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	// The age of the class audit counts from when an entry joined its chain (M12): as if each had joined at its time.
	for _, c := range []context.Context{ctx, acme} {
		rewriteChain(t, db, c, func(_ int64, at, _ time.Time) time.Time { return at })
	}
	left := func(c context.Context, class string) string {
		t.Helper()
		rows, err := db.pool.Query(c, "SELECT detail FROM audit_log WHERE class = $1 AND action <> $2 ORDER BY at DESC", class, LogExpired)
		if err != nil {
			t.Fatal(err)
		}
		kept, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(kept, " ")
	}
	expired := func(c context.Context) string {
		t.Helper()
		rows, err := db.pool.Query(c, "SELECT detail FROM audit_log WHERE action = $1 AND class = 'audit' ORDER BY id", LogExpired)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(lines, "; ")
	}
	if gone, err := db.ExpireLog(ctx); err != nil || gone != 8 {
		t.Errorf("a year, a year, 90 days: %d gone, %v", gone, err)
	}
	for class, want := range map[string]string{LogClassVersions: "10 100 364", LogClassAudit: "10 100 364", LogClassAccess: "10"} {
		if got := left(ctx, class); got != want {
			t.Errorf("main, %s: %q left, want %q", class, got, want)
		}
	}
	if got := expired(ctx); got != "versions: 2 entries older than 365 days; audit: 2 entries older than 365 days; access: 4 entries older than 90 days" {
		t.Errorf("the expiry logs what it deleted, per class: %q", got)
	}
	if left(acme, LogClassAccess) != "10 100 364 366 4000" || expired(acme) != "" {
		t.Errorf("acme lost entries through main: %q %q", left(acme, LogClassAccess), expired(acme))
	}
	if err := set(acme, 30, 3650, 7); err != nil {
		t.Fatal(err)
	}
	if s, _ := db.LogSettingsOf(ctx); s.AuditDays != 365 {
		t.Errorf("main keeps its year when acme sets its own: %+v", s)
	}
	if gone, err := db.ExpireLog(acme); err != nil || gone != 4+1+5 {
		t.Errorf("acme keeps versions 30 days, audit ten years, reads 7 days: %d gone, %v", gone, err)
	}
	for class, want := range map[string]string{LogClassVersions: "10", LogClassAudit: "10 100 364 366", LogClassAccess: ""} {
		if got := left(acme, class); got != want {
			t.Errorf("acme, %s: %q left, want %q", class, got, want)
		}
	}
	// Nothing left to expire: no entry about nothing.
	if gone, err := db.ExpireLog(ctx); err != nil || gone != 0 || strings.Count(expired(ctx), ";") != 2 {
		t.Errorf("a second expiry deletes and logs nothing: %d %q %v", gone, expired(ctx), err)
	}
	// The job of the trash does it by itself: a read dated back more than 90 days goes, one of today stays.
	if err := set(acme, 365, 365, 90); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(acme, "INSERT INTO audit_log (actor, action, detail, at) VALUES ('', 'open', 'old', now() - interval '100 days'), ('', 'open', 'new', now())"); err != nil {
		t.Fatal(err)
	}
	keep, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { db.KeepTrash(keep, 10*time.Millisecond, nil, func(err error) { t.Error(err) }); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && strings.Contains(left(acme, LogClassAccess), "old") {
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	<-done
	if got := left(acme, LogClassAccess); got != "new" {
		t.Errorf("the job deletes reads older than 90 days: %q", got)
	}
	// Two years on, everything of main expires. The entries of the expiry are not counted with their class, and they go
	// too, once old, all but the last: it says what went before.
	ageLog(t, db, ctx, 730)
	if gone, err := db.ExpireLog(ctx); err != nil || gone != 3+3+1 {
		t.Errorf("two years on, the entries of main go, not those of the expiry: %d gone, %v", gone, err)
	}
	if got := expired(ctx); got != "versions: 3 entries older than 365 days; audit: 3 entries older than 365 days; access: 1 entries older than 90 days" {
		t.Errorf("the old entries of the expiry go, those just written stay: %q", got)
	}
	ageLog(t, db, ctx, 730)
	if gone, err := db.ExpireLog(ctx); err != nil || gone != 0 {
		t.Errorf("nothing left of main: %d gone, %v", gone, err)
	}
	if got := expired(ctx); got != "access: 1 entries older than 90 days" {
		t.Errorf("the last entry of the expiry stays, alone: %q", got)
	}
}

// TestTheLogIsMinimalByDefault: reads of people are not logged until the tenant switches the access class on with a
// confirmation; an agent's action is audit and shows the person and the agent; an agent's read is never an entry (T-44).
func TestTheLogIsMinimalByDefault(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	classes := func() string {
		t.Helper()
		rows, err := db.pool.Query(ctx, "SELECT action || '/' || class || '/' || via FROM audit_log ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(got, " ")
	}
	for _, step := range []func() error{
		func() error { return db.Log(ctx, bob.ID, LogOpen, team.ID, "") },
		func() error { return db.Log(ctx, bob.ID, LogChange, team.ID, "PUT pages") },
		func() error { return db.Log(ctx, anna.ID, LogGrant, team.ID, "person u-bob read") },
		func() error { return db.LogAgent(ctx, anna.ID, LogOpen, team.ID, "") },
		func() error { return db.LogAgent(ctx, anna.ID, LogChange, team.ID, "PUT pages") },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	if got := classes(); got != "change/versions/ grant/audit/ change/audit/agent" {
		t.Errorf("reads off, an agent's change is audit, an agent's read is none: %q", got)
	}
	on := DefaultLogSettings()
	on.AccessOn = true
	if err := db.SetLogSettings(ctx, on); !errors.Is(err, ErrLogConfirm) {
		t.Errorf("reads on without a confirmation: %v", err)
	}
	on.AccessConfirmed = "  "
	if err := db.SetLogSettings(ctx, on); !errors.Is(err, ErrLogConfirm) {
		t.Errorf("reads on with a blank confirmation: %v", err)
	}
	on.AccessConfirmed = "u-carl 2027-03-01"
	if err := db.SetLogSettings(ctx, on); err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, bob.ID, LogOpen, team.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.LogAgent(ctx, anna.ID, LogOpen, team.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := classes(); !strings.HasSuffix(got, " change/audit/agent open/access/") {
		t.Errorf("reads on: a person's read is logged, an agent's still not: %q", got)
	}
	entries, err := db.LogEntries(ctx, Actor{ID: carl.ID, Admin: true}, LogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(entries, func(e Entry) bool {
		return e.Agent && e.Actor == anna.ID && e.Class == LogClassAudit && e.Action == LogChange
	}) {
		t.Errorf("the entry of an agent names the person and the agent: %+v", entries)
	}
	off := on
	off.AccessOn = false
	if err := db.SetLogSettings(ctx, off); err != nil {
		t.Fatal(err)
	}
	if s, _ := db.LogSettingsOf(ctx); s.AccessOn || s.AccessConfirmed != "" {
		t.Errorf("switched off, the confirmation goes: %+v", s)
	}
	if err := db.Log(ctx, carl.ID, LogOpen, team.ID, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Count(classes(), "open/access/") != 1 {
		t.Errorf("reads off again: %q", classes())
	}
}
