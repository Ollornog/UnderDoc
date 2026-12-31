// SPDX-License-Identifier: MIT

package db

import (
	"testing"
)

// TestOnlyTheAuditorReadsWhoReadWhat: the class access, who read which object, is the auditor's alone (T-186, the
// maintainer's option B): an administrator, a delegated administrator and whoever manages the object read the other
// classes and none of the reads of others, by object, by person and on every page; everyone reads their own; the
// auditor reads them all, and an administrator who is also the auditor too.
func TestOnlyTheAuditorReadsWhoReadWhat(t *testing.T) {
	db, ctx := setup(t)
	on := DefaultLogSettings()
	on.AccessOn, on.AccessConfirmed = true, "the works agreement of 2026-12-30"
	if err := db.SetLogSettings(ctx, on); err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, bob, "Bob's space", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct{ who, action, detail string }{
		{carl.ID, LogOpen, ""}, {dora.ID, LogOpen, ""}, {bob.ID, LogOpen, ""},
		{carl.ID, LogGrant, "carl granted"}, {carl.ID, LogChange, "carl changed"},
	} {
		if err := db.Log(ctx, e.who, e.action, space.ID, e.detail); err != nil {
			t.Fatal(err)
		}
	}
	// classes counts the entries a reader gets of each class, and of the class access those of others.
	classes := func(who Actor, f LogFilter) (map[string]int, int) {
		t.Helper()
		got, err := db.LogEntries(ctx, who, f)
		if err != nil {
			t.Fatal(err)
		}
		n, others := map[string]int{}, 0
		for _, e := range got {
			n[e.Class]++
			if e.Class == LogClassAccess && e.Actor != who.ID {
				others++
			}
		}
		return n, others
	}
	filters := []LogFilter{{}, {Object: space.ID}, {Actor: carl.ID, Reason: "a complaint"}, {Before: 1 << 30}}
	for _, who := range []Actor{{ID: anna.ID, Admin: true}, {ID: anna.ID, Admin: true, Role: true}, {ID: dora.ID, Delegate: true}, {ID: bob.ID}} {
		for _, f := range filters {
			n, others := classes(who, f)
			if others != 0 {
				t.Errorf("%+v %+v reads %d reads of others", who, f, others)
			}
			if f.Actor == "" && (who.Admin || who.ID == bob.ID) && (n[LogClassAudit] == 0 || n[LogClassVersions] == 0) {
				t.Errorf("%+v %+v no longer reads the other classes: %v", who, f, n)
			}
		}
	}
	// Bob and Dora read their own reads.
	for _, who := range []Actor{{ID: bob.ID}, {ID: dora.ID, Delegate: true}} {
		if n, _ := classes(who, LogFilter{Actor: who.ID}); n[LogClassAccess] != 1 {
			t.Errorf("%s reads %d own reads, want 1", who.ID, n[LogClassAccess])
		}
	}
	// The auditor reads the reads of others under pseudonyms, and by the pseudonym of carl his (T-133).
	for _, who := range []Actor{{ID: anna.ID, Auditor: true}, {ID: anna.ID, Admin: true, Auditor: true}} {
		for _, f := range filters {
			want := 3
			if f.Actor == carl.ID {
				f.Actor, want = pseudonymOf(t, db, ctx, carl.ID), 1
			}
			if n, others := classes(who, f); n[LogClassAccess] != want || others != want {
				t.Errorf("%+v %+v: the auditor reads %d reads (%d of others), want %d", who, f, n[LogClassAccess], others, want)
			}
		}
	}
}
