// SPDX-License-Identifier: MIT

package db

import "testing"

// TestThePersonIsToldWhereTheirAgentPutAMaster (B-82): a new master chosen by an agent is told to its person, also for a
// page of their own; what they choose themselves is not.
func TestThePersonIsToldWhereTheirAgentPutAMaster(t *testing.T) {
	db, ctx := setup(t)
	_, src, first, second := source(t, db, ctx)
	use := embedding(t, db, ctx, anna, src.ID+"#"+first.ID, src.ID+"#"+second.ID)
	master := func(block, at string) map[string]Way {
		return map[string]Way{"*": {Way: WayMaster, Master: use.ID + "#" + at}}
	}
	masters := func() []Notice {
		t.Helper()
		in, err := db.InboxOf(asPerson(anna), anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		var out []Notice
		for _, n := range in.Notices {
			if n.Kind == "master" {
				out = append(out, n)
			}
		}
		return out
	}
	if err := db.DeleteBlockWays(ctx, src.ID, first.ID, anna.ID, master(first.ID, "b1")); err != nil {
		t.Fatal(err)
	}
	if got := masters(); len(got) != 0 {
		t.Fatalf("what anna did herself is not told: %+v", got)
	}
	if err := db.DeleteBlockWays(asAgent(anna), src.ID, second.ID, anna.ID, master(second.ID, "b2")); err != nil {
		t.Fatal(err)
	}
	got := masters()
	if len(got) != 1 || !got[0].Agent || got[0].Page != use.ID {
		t.Fatalf("anna: want the master her agent chose, got %+v", got)
	}
	if want := "an agent for Anna Berg moved " + got[0].Ref + " into Notes of anna, which you own"; got[0].String() != want {
		t.Errorf("want %q, got %q", want, got[0].String())
	}
}
