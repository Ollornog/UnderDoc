// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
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
	if err := read(Actor{ID: bob.ID}, LogFilter{Actor: anna.ID}); err != nil {
		t.Errorf("bob, who reads only his own, asks by anna: %v", err)
	}
	if got, want := logReads(t, db, ctx, anna.ID), []string{"all", "all", "all", "actor " + bob.ID + ": a complaint of bob, case 12"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the readings of anna logged: %q, want %q", got, want)
	}
	if got := logReads(t, db, ctx, bob.ID); len(got) != 0 {
		t.Errorf("bob reads only what is his and what he manages, and it was logged: %q", got)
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
}
