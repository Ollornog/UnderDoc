// SPDX-License-Identifier: MIT

//go:build measure

package web

import (
	"slices"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestMeasureTheTreeOfALargeGeneratedTree measures GET /api/state on a large generated tree (T-211): nested local
// groups that the readers are in, entries of those groups on the spaces, and rules on paths in most of them (a folder
// only a group and a person read, a folder a person may not read, a folder closed to Agents for writing). It
// runs only under the build tag measure (go test -tags measure -run TestMeasureTheTreeOfALargeGeneratedTree -v
// ./internal/web) and prints the median of seven requests for each reader, with and without fresh statistics.
func TestMeasureTheTreeOfALargeGeneratedTree(t *testing.T) {
	ti := withImport(t, 20, 260, 900, 16)
	ctx, ivo, admin := inMain(), db.Actor{ID: ti.ivo.ID}, db.Actor{ID: ti.anna, Admin: true}
	// staff ⊃ team ⊃ juniors; bob is a junior, anna is in the team.
	staff, err := ti.db.CreateGroup(ctx, admin, "Staff", "", "")
	if err != nil {
		t.Fatal(err)
	}
	team, err := ti.db.CreateGroup(ctx, admin, "Team", "", staff.ID)
	if err != nil {
		t.Fatal(err)
	}
	juniors, err := ti.db.CreateGroup(ctx, admin, "Juniors", "", team.ID)
	if err != nil {
		t.Fatal(err)
	}
	for group, member := range map[string]string{juniors.ID: ti.bob, team.ID: ti.anna} {
		if err := ti.db.SetMember(ctx, admin, group, member, true); err != nil {
			t.Fatal(err)
		}
	}
	for i, space := range ti.spaces {
		if space.ID == ti.archived {
			continue
		}
		if err := ti.db.SetEntries(ctx, space.ID, ivo, db.ToGroup, staff.ID, map[string]string{"read": db.Allow, "comment": db.Allow}, true); err != nil {
			t.Fatal(err)
		}
		folders := ti.folders[space.ID]
		// The fourth space has a folder in the trash (withImport).
		if len(folders) < 3 || i == 3 {
			continue
		}
		only := folders[0].ID
		if err := ti.db.SetInherit(ctx, only, ivo, false); err != nil {
			t.Fatal(err)
		}
		if err := ti.db.SetEntries(ctx, only, ivo, db.ToGroup, team.ID, map[string]string{"read": db.Allow, "write": db.Allow}, true); err != nil {
			t.Fatal(err)
		}
		if err := ti.db.SetEntries(ctx, only, ivo, db.ToPerson, ti.bob, map[string]string{"read": db.Allow}, true); err != nil {
			t.Fatal(err)
		}
		if err := ti.db.SetEntries(ctx, folders[1].ID, ivo, db.ToPerson, ti.anna, map[string]string{"read": db.Deny}, true); err != nil {
			t.Fatal(err)
		}
		if err := ti.db.SetEntries(ctx, folders[2].ID, ivo, db.ToAgents, "", map[string]string{"write": db.Deny}, true); err != nil {
			t.Fatal(err)
		}
		if i%4 == 0 {
			if err := ti.db.SetEntries(ctx, folders[2].ID, ivo, db.ToGroup, juniors.ID, map[string]string{"write": db.Deny}, false); err != nil {
				t.Fatal(err)
			}
		}
	}
	objects := ti.n
	measure := func(label string) {
		all := readers()
		for _, r := range []reader{all[0], all[2], all[3], all[5]} {
			state, queries, _ := ti.state(t, r)
			var took []time.Duration
			for range 7 {
				start := time.Now()
				ti.state(t, r)
				took = append(took, time.Since(start))
			}
			slices.Sort(took)
			t.Logf("%s, %s: %d nodes of %d objects, %d statements, median %v (%v to %v)", label, r.name, countNodes(state.Collections),
				objects, queries, took[3], took[0], took[6])
		}
	}
	measure("statistics before the entries")
	if err := ti.db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	measure("statistics after the entries")
}
