// SPDX-License-Identifier: MIT

package db

import (
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// TestImportPutsNoGroupIntoOneHere: an import puts a group only inside a group it made itself (review of T-75). A group
// that is here already, with what it reads, takes none: neither a group of the sign-in nor a new one, also not where
// the backup names that group too, and also not as the one parent of a group of a wiki. Skipped says so for an
// administrator, and the members of the groups read nothing more than before.
func TestImportPutsNoGroupIntoOneHere(t *testing.T) {
	for _, c := range []struct {
		name   string
		groups func(member string) []ImportedGroup
	}{
		{"a group of the sign-in that is here", func(string) []ImportedGroup {
			return []ImportedGroup{{Name: "Extern", Synced: true, Parents: []string{"Board"}, Exact: true}}
		}},
		{"a new group with a member", func(member string) []ImportedGroup {
			return []ImportedGroup{{Name: "Newteam", Parents: []string{"Board"}, Members: []string{member}, Exact: true}}
		}},
		{"the backup names the group that is here too", func(member string) []ImportedGroup {
			return []ImportedGroup{{Name: "Board", Exact: true}, {Name: "Newteam", Parents: []string{"Board"}, Members: []string{member}, Exact: true}}
		}},
		{"a group of a wiki inside one that is here", func(member string) []ImportedGroup {
			return []ImportedGroup{{Name: "Wikiteam", Parent: "Board", Members: []string{member}}}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, ctx := setup(t)
			ext := account.User{ID: "u-ext", Login: "ext", Name: "Ext", Groups: []string{"Extern"}}
			if err := db.SeeAccount(ctx, ext); err != nil {
				t.Fatal(err)
			}
			board, err := db.CreateGroup(ctx, admin, "Board", "", "")
			if err != nil {
				t.Fatal(err)
			}
			space, err := db.CreateCollection(ctx, anna, "Board space", "")
			if err != nil {
				t.Fatal(err)
			}
			if err := db.SetEntries(ctx, space.ID, admin, ToGroup, board.ID, entries(ActRead, Allow), true); err != nil {
				t.Fatal(err)
			}
			if may(t, db, ctx, space.ID, ext.ID, ActRead) {
				t.Fatal("ext reads the space of the board before the import")
			}
			done, err := db.ImportAll(ctx, anna.Login, ImportSet{
				Groups: c.groups(ext.ID),
				Tops:   []Top{{Title: "Restored", Node: &Node{Object: Object{Kind: KindCollection, Title: "Restored"}}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if may(t, db, ctx, space.ID, ext.ID, ActRead) {
				t.Errorf("the import put a group into the group Board that was here, ext reads its space now (skipped: %v)", done.Skipped)
			}
			if !slices.ContainsFunc(done.Skipped, func(s string) bool { return strings.Contains(s, `inside the group "Board" that is here already`) }) {
				t.Errorf("skipped %q", done.Skipped)
			}
		})
	}
	// Inside a group the import made itself it does put one.
	db, ctx := setup(t)
	if _, err := db.ImportAll(ctx, anna.Login, ImportSet{
		Groups: []ImportedGroup{{Name: "Outer"}, {Name: "Inner", Parent: "Outer"}, {Name: "Third", Parents: []string{"Outer"}}},
		Tops:   []Top{{Title: "R", Node: &Node{Object: Object{Kind: KindCollection, Title: "R"}}}},
	}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.pool.QueryRow(ctx, `SELECT count(*) FROM group_groups gg JOIN groups p ON p.id = gg.grp WHERE p.name = 'Outer'`).Scan(&n); err != nil || n != 2 {
		t.Errorf("groups inside Outer: %d, %v", n, err)
	}
}
