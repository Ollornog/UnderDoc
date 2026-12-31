// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// logReads are the details of the entries "log read" of an account, oldest first.
func logReads(t *testing.T, db *DB, ctx context.Context, who string) []string {
	t.Helper()
	rows, err := db.pool.Query(ctx, "SELECT detail FROM audit_log WHERE action = $1 AND actor = $2 ORDER BY id", LogRead, who)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

// Reading the log of others is logged (T-44): an administrator's reading of the whole log, by object or by person;
// by person only with a reason. What someone reads of their own log is not.
func TestReadingTheLogOfOthersIsLogged(t *testing.T) {
	db, ctx := setup(t)
	if err := db.Log(ctx, bob.ID, LogGrant, "", "something"); err != nil {
		t.Fatal(err)
	}
	read := func(actor Actor, f LogFilter) error {
		t.Helper()
		_, err := db.LogEntries(ctx, actor, f)
		return err
	}
	if err := read(admin, LogFilter{}); err != nil {
		t.Fatal(err)
	}
	// The reading is not in its own answer, but in the next one of an administrator.
	again, err := db.LogEntries(ctx, admin, LogFilter{})
	if err != nil || len(again) == 0 || again[0].Action != LogRead {
		t.Errorf("the next reading of the administrator shows the first: %+v, %v", again, err)
	}
	for _, e := range again {
		if e.Action == LogRead && e.ID > again[0].ID {
			t.Errorf("a reading is in its own answer: %+v", e)
		}
	}
	// Bob manages a space; anna reads its log. Bob reads what happened to it, not that anna read its log.
	space, err := db.CreateCollection(ctx, bob, "Bob's space", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := read(admin, LogFilter{Object: space.ID}); err != nil {
		t.Fatal(err)
	}
	bobs, err := db.LogEntries(ctx, Actor{ID: bob.ID}, LogFilter{Object: space.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range bobs {
		if e.Action == LogRead {
			t.Errorf("bob, who manages the space, reads that anna read its log: %+v", e)
		}
	}
	if err := read(admin, LogFilter{Actor: bob.ID}); !errors.Is(err, ErrLogReason) {
		t.Errorf("the log of bob without a reason: %v", err)
	}
	if err := read(admin, LogFilter{Actor: bob.ID, Reason: strings.Repeat("x", 201)}); !errors.Is(err, ErrLogReason) {
		t.Errorf("a reason of 201 characters: %v", err)
	}
	if err := read(admin, LogFilter{Actor: bob.ID, Reason: " a complaint of bob, case 12 "}); err != nil {
		t.Fatal(err)
	}
	if err := read(admin, LogFilter{Actor: anna.ID}); err != nil {
		t.Errorf("anna reads her own log: %v", err)
	}
	// By person it needs a reason also of whoever reads only their own and what they manage (review of T-44).
	if err := read(Actor{ID: bob.ID}, LogFilter{Actor: anna.ID}); !errors.Is(err, ErrLogReason) {
		t.Errorf("bob, who reads only his own, asks by anna without a reason: %v", err)
	}
	if err := read(Actor{ID: bob.ID}, LogFilter{Actor: bob.ID}); err != nil {
		t.Errorf("bob asks by himself: %v", err)
	}
	if got, want := logReads(t, db, ctx, anna.ID), []string{"all", "all", "all", "actor " + bob.ID + ": a complaint of bob, case 12"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the readings of anna logged: %q, want %q", got, want)
	}
	if got := logReads(t, db, ctx, bob.ID); len(got) != 0 {
		t.Errorf("bob read only his own, and it was logged: %q", got)
	}
	// The entry is audit, kept as long as the class audit.
	var class string
	if err := db.pool.QueryRow(ctx, "SELECT class FROM audit_log WHERE action = $1 LIMIT 1", LogRead).Scan(&class); err != nil || class != LogClassAudit {
		t.Errorf("a reading of the log is of the class %q: %v", class, err)
	}
}

// Without its entry there is no reading (T-44): where the entry "log read" cannot be written, the administrator gets
// no answer, so no one reads the log of others unlogged.
func TestNoReadingOfTheLogWithoutItsEntry(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	for _, sql := range []string{
		`CREATE FUNCTION t44_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'no entry'; END $$`,
		`CREATE TRIGGER t44_fail BEFORE INSERT ON audit_log FOR EACH ROW WHEN (NEW.action = 'log read') EXECUTE FUNCTION t44_fail()`,
	} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if err := db.Log(ctx, bob.ID, LogGrant, "", "something"); err != nil {
		t.Fatal(err)
	}
	if entries, err := db.LogEntries(ctx, admin, LogFilter{}); err == nil || entries != nil {
		t.Errorf("the log was read without its entry: %d entries, %v", len(entries), err)
	}
	if entries, err := db.LogEntries(ctx, Actor{ID: bob.ID}, LogFilter{}); err != nil || len(entries) != 1 {
		t.Errorf("bob reads his own entries, which writes none: %d, %v", len(entries), err)
	}
	if entries, err := db.LogEntries(ctx, Actor{ID: bob.ID}, LogFilter{Actor: anna.ID, Reason: "a complaint"}); err == nil || entries != nil {
		t.Errorf("bob read by person without its entry: %d entries, %v", len(entries), err)
	}
}

// Whoever manages an object reads the entries of others about it, and by person only with a reason, which is logged
// like the reading of an administrator (review of T-44): the person read about learns of it, the managers of the
// object do not, and without the entry there is no answer.
func TestAManagerReadsByPersonOnlyWithAReason(t *testing.T) {
	db, ctx := setup(t)
	space, err := db.CreateCollection(ctx, bob, "Bob's space", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, anna.ID, LogChange, space.ID, "made"); err != nil {
		t.Fatal(err)
	}
	manager := Actor{ID: bob.ID}
	for _, f := range []LogFilter{{Actor: anna.ID}, {Actor: anna.ID, Object: space.ID}, {Actor: anna.ID, Reason: "  "}, {Actor: anna.ID, Reason: strings.Repeat("x", 201)}} {
		if entries, err := db.LogEntries(ctx, manager, f); !errors.Is(err, ErrLogReason) || entries != nil {
			t.Errorf("bob reads anna's entries %+v: %d, %v", f, len(entries), err)
		}
	}
	entries, err := db.LogEntries(ctx, manager, LogFilter{Actor: anna.ID, Object: space.ID, Reason: "a page went missing"})
	if err != nil || len(entries) != 1 || entries[0].Actor != anna.ID {
		t.Fatalf("bob reads anna's entries on his space with a reason: %+v, %v", entries, err)
	}
	if got := logReads(t, db, ctx, bob.ID); strings.Join(got, "|") != "actor "+anna.ID+": a page went missing" {
		t.Errorf("the reading of bob logged: %q", got)
	}
	// Carl, who manages the space too, does not read that bob read anna's entries; anna learns of it.
	if err := db.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, space.ID, Actor{ID: bob.ID}, "person", carl.ID, "manage"); err != nil {
		t.Fatal(err)
	}
	carls, err := db.LogEntries(ctx, Actor{ID: carl.ID}, LogFilter{Object: space.ID})
	if err != nil || !slices.ContainsFunc(carls, func(e Entry) bool { return e.Action == LogChange && e.Masked && e.Actor == "" }) {
		t.Fatalf("carl reads the log of the space, without who: %+v, %v", carls, err)
	}
	if slices.ContainsFunc(carls, func(e Entry) bool { return e.Action == LogRead }) {
		t.Errorf("carl reads that bob read anna's entries: %+v", carls)
	}
	disclosed, err := db.Disclosure(ctx, anna.ID)
	if err != nil || !slices.ContainsFunc(disclosed, func(e Entry) bool {
		return e.Action == LogRead && e.Detail == "your entries were read" && e.Actor == ""
	}) {
		t.Errorf("anna learns that her entries were read: %+v, %v", disclosed, err)
	}
}

// Without ?actor= whoever only manages reads what happened to what they manage, not who did it (review round 5 of
// T-44): the entries of others lose actor and detail, on every page and for one object too, and no reading is logged;
// their own entries stay whole. Administrators and auditors read them whole, and that is logged.
func TestAManagerReadsWhatHappenedNotWho(t *testing.T) {
	db, ctx := setup(t)
	if err := db.SeeAccount(ctx, carl); err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, bob, "Bob's space", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range [][2]string{{carl.ID, "carl made it"}, {anna.ID, "anna made it"}, {bob.ID, "bob made it"}} {
		if err := db.Log(ctx, e[0], LogGrant, space.ID, e[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.LogAgent(ctx, carl.ID, LogChange, space.ID, "carl's agent made it"); err != nil {
		t.Fatal(err)
	}
	newest, err := db.LogEntries(ctx, Actor{ID: bob.ID}, LogFilter{Limit: 1})
	if err != nil || len(newest) != 1 {
		t.Fatal(newest, err)
	}
	for _, who := range []Actor{{ID: bob.ID}, {ID: bob.ID, Delegate: true}} {
		for _, f := range []LogFilter{{}, {Object: space.ID}, {Before: newest[0].ID + 1}, {Object: space.ID, Reason: "no person, no reason needed"}} {
			got, err := db.LogEntries(ctx, who, f)
			if err != nil {
				t.Fatal(err)
			}
			others, own := 0, 0
			for _, e := range got {
				switch {
				case e.Actor == bob.ID:
					if e.Masked {
						t.Errorf("%+v %+v: bob's own entry masked: %+v", who, f, e)
					}
					if e.Detail == "bob made it" {
						own++
					}
				case e.Actor != "" || e.Detail != "" || e.ActorName != MaskedSomeone || !e.Masked || strings.Contains(e.ActorName+e.Detail, "carl"):
					t.Errorf("%+v %+v: an entry of another with who: %+v", who, f, e)
				default:
					others++
				}
			}
			if others < 3 || own != 1 {
				t.Errorf("%+v %+v: %d entries of others, want what happened in them; %d own whole, want 1", who, f, others, own)
			}
		}
	}
	if reads := logReads(t, db, ctx, bob.ID); len(reads) != 0 {
		t.Errorf("reading what happened is logged: %q", reads)
	}
	// The administrator reads them whole, the auditor under the pseudonym of carl (T-133).
	ofCarl := pseudonymOf(t, db, ctx, carl.ID)
	for _, who := range []Actor{{ID: anna.ID, Admin: true}, {ID: anna.ID, Auditor: true}} {
		got, err := db.LogEntries(ctx, who, LogFilter{Object: space.ID})
		whole := func(e Entry) bool { return e.Actor == carl.ID && e.Detail == "carl made it" && !e.Masked }
		if who.Auditor {
			whole = func(e Entry) bool { return e.Actor == ofCarl && e.Pseudonym == ofCarl && e.Masked }
		}
		if err != nil || !slices.ContainsFunc(got, whole) {
			t.Errorf("%+v reads the entries: %+v %v", who, got, err)
		}
	}
	if reads := logReads(t, db, ctx, anna.ID); len(reads) != 2 {
		t.Errorf("the readings of the administrator and the auditor: %q", reads)
	}
}
