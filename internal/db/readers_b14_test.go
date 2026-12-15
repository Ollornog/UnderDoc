// SPDX-License-Identifier: MIT

package db

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// TestReadersAreDecidedAsForEachAccount holds object_readers, which decides for every account at once (B-14), to the one
// check: for every object of randomly built trees, its readers are exactly the accounts object_decide lets read it with
// links. The trees mix what decides: owners, private levels, breaks of the inheritance, entries of persons, groups (nested,
// archived, taken over from the sign-in, with and without subgroups) and the tenant, allow and deny, entries of agents,
// entries of other actions, links of every mode, expired or not, whose makers may or may not share, locked accounts,
// service accounts and their limits.
func TestReadersAreDecidedAsForEachAccount(t *testing.T) {
	for seed := range uint64(24) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			db, ctx := setup(t)
			rng := rand.New(rand.NewPCG(seed, 14))
			exec := func(sql string, args ...any) {
				t.Helper()
				if _, err := db.pool.Exec(ctx, sql, args...); err != nil {
					t.Fatalf("%s: %v", sql, err)
				}
			}
			pick := func(list []string) string { return list[rng.IntN(len(list))] }
			// Accounts: persons, two service accounts, one locked, some with groups from the sign-in.
			var accounts []string
			for i := range 10 {
				id := fmt.Sprintf("r%d", i)
				accounts = append(accounts, id)
				var synced []string
				if rng.IntN(2) == 0 {
					synced = append(synced, "Sync0")
				}
				if rng.IntN(3) == 0 {
					synced = append(synced, "Sync1")
				}
				exec("INSERT INTO accounts (id, login, name, service, groups) VALUES ($1, $1, $1, $2, $3)", id, i >= 8, nonNil(synced))
			}
			accounts = append(accounts, anna.ID, bob.ID, carl.ID, dora.ID)
			exec("UPDATE accounts SET locked = now() WHERE id = $1", pick(accounts[:8]))
			exec("INSERT INTO agent_limits (account, actions) VALUES ('r8', $1)", map[bool][]string{true: {"read"}, false: {"write"}}[rng.IntN(2) == 0])
			// Groups: four local, two taken over; nested without cycles; one or two archived.
			var groups []string
			for i := range 6 {
				id := fmt.Sprintf("99999990%02d", i)
				groups = append(groups, id)
				source, name := "local", fmt.Sprintf("Local%d", i)
				if i >= 4 {
					source, name = "synced", fmt.Sprintf("Sync%d", i-4)
				}
				exec("INSERT INTO groups (id, name, source) VALUES ($1, $2, $3)", id, name, source)
				if source == "local" {
					for _, a := range accounts[:10] {
						if rng.IntN(3) == 0 {
							exec("INSERT INTO group_members (grp, account) VALUES ($1, $2)", id, a)
						}
					}
				}
			}
			for i := range 4 {
				for j := range 6 {
					if j > i && rng.IntN(3) == 0 {
						exec("INSERT INTO group_groups (grp, member) VALUES ($1, $2)", groups[i], groups[j])
					}
				}
			}
			exec("UPDATE groups SET archived = now() WHERE id = $1", pick(groups))
			if rng.IntN(2) == 0 {
				exec("UPDATE groups SET archived = now() WHERE id = $1", pick(groups))
			}
			// Objects: two spaces with folders and pages, other owners, some private, some breaking the inheritance.
			var objects, spaces []string
			for s := range 2 {
				space, err := db.CreateCollection(ctx, anna, fmt.Sprintf("Space %d", s), "")
				if err != nil {
					t.Fatal(err)
				}
				objects = append(objects, space.ID)
				spaces = append(spaces, space.ID)
				for f := range 2 {
					folder, err := db.CreateFolder(ctx, anna, fmt.Sprintf("Folder %d", f), space.ID)
					if err != nil {
						t.Fatal(err)
					}
					objects = append(objects, folder.ID)
					sub, err := db.CreateFolder(ctx, anna, "Inner", folder.ID)
					if err != nil {
						t.Fatal(err)
					}
					objects = append(objects, sub.ID)
					for p := range 2 {
						parent := folder.ID
						if p == 1 {
							parent = sub.ID
						}
						page, err := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d", p), parent)
						if err != nil {
							t.Fatal(err)
						}
						objects = append(objects, page.ID)
					}
				}
			}
			for _, o := range objects {
				if rng.IntN(3) == 0 {
					exec("UPDATE objects SET owner = $2 WHERE id = $1", o, pick(accounts))
				}
				if rng.IntN(4) == 0 {
					exec("UPDATE objects SET inherit = false WHERE id = $1", o)
				}
			}
			for range 2 {
				if rng.IntN(2) == 0 {
					exec("UPDATE objects SET private = true WHERE id = $1", pick(objects[1:]))
				}
			}
			// Entries: of every kind, mostly on reading; a service account reads somewhere, agents are kept out of reading
			// a space now and then.
			actions := []string{"read", "read", "read", "write", "share"}
			var entered []string
			exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', 'r9', 'read', 'allow')", pick(objects))
			exec("INSERT INTO group_members (grp, account) VALUES ($1, 'r8') ON CONFLICT DO NOTHING", groups[rng.IntN(4)])
			if rng.IntN(2) == 0 {
				exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'agents', '', 'read', 'deny')", pick(spaces))
			}
			for range 18 {
				o, action, value := pick(objects), pick(actions), pick([]string{"allow", "deny"})
				entered = append(entered, o)
				switch rng.IntN(6) {
				case 0:
					exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', $2, $3, $4) ON CONFLICT DO NOTHING", o, pick(accounts), action, value)
				case 1, 2:
					exec("INSERT INTO grants (object, kind, who, action, value, subgroups) VALUES ($1, 'group', $2, $3, $4, $5) ON CONFLICT DO NOTHING",
						o, pick(groups), action, value, rng.IntN(2) == 0)
				case 3:
					exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', $2, $3) ON CONFLICT DO NOTHING", o, action, value)
				default:
					exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'agents', '', $2, 'deny') ON CONFLICT DO NOTHING", o, action)
				}
			}
			// Links: every mode, some expired, made by anyone (mostly the owner, who may share), taken by some, often where
			// an entry decides too.
			for i := range 6 {
				id := fmt.Sprintf("99999991%02d", i)
				expires := map[int]string{0: "NULL", 1: "now() - interval '1 hour'", 2: "now() + interval '1 hour'"}[rng.IntN(3)]
				o, maker := pick(objects), pick(accounts)
				if rng.IntN(2) == 0 {
					o = pick(entered)
				}
				switch rng.IntN(3) {
				case 0:
					maker = anna.ID
				case 1:
					// A maker who reads it but may not share it.
					exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', $2, 'read', 'allow') ON CONFLICT DO NOTHING", o, maker)
				}
				exec(fmt.Sprintf("INSERT INTO share_links (id, object, token, mode, expires, created_by) VALUES ($1, $2, decode(repeat('%02d', 32), 'hex'), $3, %s, $4)", i, expires),
					id, o, pick([]string{"read", "comment", "edit", "upload"}), maker)
				for _, a := range accounts[:10] {
					if rng.IntN(3) == 0 {
						exec("INSERT INTO share_link_users (link, account) VALUES ($1, $2)", id, a)
					}
				}
			}
			for _, o := range objects {
				var got, want []string
				if err := db.pool.QueryRow(ctx, "SELECT object_readers($1)", o).Scan(&got); err != nil {
					t.Fatal(err)
				}
				if err := db.pool.QueryRow(ctx, `SELECT coalesce(array_agg(a.id ORDER BY a.id), '{}') FROM accounts a
					WHERE (object_decide($1, a.id, 'read', false, true)).allowed`, o).Scan(&want); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(got, want) {
					t.Errorf("readers of %s: %v, but decided one by one %v", o, got, want)
				}
			}
		})
	}
}

// TestReadersInTheCorners holds object_readers to the one check where random trees rarely go (B-14): an allow does not
// pass through an archived group inside the group it names, and a deny of a group taken over from the sign-in holds for
// a service account in it, whose allow of the same kind would not.
func TestReadersInTheCorners(t *testing.T) {
	db, ctx := setup(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec("INSERT INTO accounts (id, login, name, service, groups) VALUES ('c1', 'c1', 'c1', false, '{}'), ('c2', 'c2', 'c2', false, '{}'), ('c3', 'c3', 'c3', true, '{Robots}')")
	exec("INSERT INTO groups (id, name, source) VALUES ('9999999201', 'Outer', 'local'), ('9999999202', 'Inner', 'local'), ('9999999203', 'Robots', 'synced')")
	exec("INSERT INTO group_members (grp, account) VALUES ('9999999201', 'c1'), ('9999999202', 'c2')")
	exec("INSERT INTO group_groups (grp, member) VALUES ('9999999201', '9999999202')")
	exec("UPDATE groups SET archived = now() WHERE id = '9999999202'")
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Page", space.ID)
	exec("INSERT INTO grants (object, kind, who, action, value, subgroups) VALUES ($1, 'group', '9999999201', 'read', 'allow', true)", space.ID)
	exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', 'c3', 'read', 'allow')", space.ID)
	exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'group', '9999999203', 'read', 'deny')", page.ID)
	for o, want := range map[string][]string{space.ID: {anna.ID, "c1", "c3"}, page.ID: {anna.ID, "c1"}} {
		var got, decided []string
		if err := db.pool.QueryRow(ctx, "SELECT object_readers($1)", o).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if err := db.pool.QueryRow(ctx, `SELECT coalesce(array_agg(a.id ORDER BY a.id), '{}') FROM accounts a
			WHERE (object_decide($1, a.id, 'read', false, true)).allowed`, o).Scan(&decided); err != nil {
			t.Fatal(err)
		}
		slices.Sort(want)
		if !slices.Equal(got, want) || !slices.Equal(decided, want) {
			t.Errorf("readers of %s: %v, decided one by one %v, want %v", o, got, decided, want)
		}
	}
}

// TestReadersOfCountsTheMembersWhoRead: a group that reads an object counts only those of its persons who read it, a
// person shut out by a deny not, and whoever reads it outside any such group counts as other (B-14, counted in Go).
func TestReadersOfCountsTheMembersWhoRead(t *testing.T) {
	db, ctx := setup(t)
	team, err := db.CreateGroup(ctx, admin, "Team", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{bob.ID, carl.ID, dora.ID} {
		if err := db.SetMember(ctx, admin, team.ID, u, true); err != nil {
			t.Fatal(err)
		}
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	if err := db.SetGrant(ctx, space.ID, admin, ToGroup, team.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToPerson, dora.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	r, err := db.ReadersOf(ctx, space.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Groups) != 1 || r.Groups[0] != (GroupReaders{Name: "Team", Count: 2}) || r.Others != 1 {
		t.Errorf("readers: groups %v, others %d; want Team (2) and anna as one other", r.Groups, r.Others)
	}
}

// TestReadersOfNamesNestedReadersByTheirGroup: whoever reads through a group inside the group of an entry that holds for
// subgroups counts for that group, at any depth and through a group taken over from the sign-in, once (T-69). Not through
// an archived group, and not where the entry holds for the group itself only: such a person reads by an entry of their
// own and counts as other.
func TestReadersOfNamesNestedReadersByTheirGroup(t *testing.T) {
	db, ctx := setup(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO accounts (id, login, name, groups) VALUES ('n1', 'n1', 'n1', '{}'), ('n2', 'n2', 'n2', '{}'),
		('n3', 'n3', 'n3', '{DeepSync}'), ('n4', 'n4', 'n4', '{}'), ('n5', 'n5', 'n5', '{}'), ('n6', 'n6', 'n6', '{}')`)
	exec(`INSERT INTO groups (id, name, source) VALUES ('9999999401', 'Outer', 'local'), ('9999999402', 'Inner', 'local'),
		('9999999403', 'DeepSync', 'synced'), ('9999999404', 'Old', 'local'), ('9999999405', 'Flat', 'local'), ('9999999406', 'FlatSub', 'local')`)
	exec(`INSERT INTO group_members (grp, account) VALUES ('9999999401', 'n1'), ('9999999401', 'n2'), ('9999999402', 'n2'),
		('9999999404', 'n4'), ('9999999405', 'n5'), ('9999999406', 'n6')`)
	exec(`INSERT INTO group_groups (grp, member) VALUES ('9999999401', '9999999402'), ('9999999402', '9999999403'),
		('9999999401', '9999999404'), ('9999999405', '9999999406')`)
	exec("UPDATE groups SET archived = now() WHERE id = '9999999404'")
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Page", space.ID)
	exec("INSERT INTO grants (object, kind, who, action, value, subgroups) VALUES ($1, 'group', '9999999401', 'read', 'allow', true)", space.ID)
	exec("INSERT INTO grants (object, kind, who, action, value, subgroups) VALUES ($1, 'group', '9999999405', 'read', 'allow', false)", page.ID)
	exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', 'n4', 'read', 'allow'), ($1, 'person', 'n6', 'read', 'allow')", page.ID)
	r, err := db.ReadersOf(ctx, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []GroupReaders{{Name: "Outer", Count: 3}, {Name: "Flat", Count: 1}}
	if !slices.Equal(r.Groups, want) || r.Others != 3 || len(r.IDs) != 7 {
		t.Errorf("readers %v: groups %v, others %d; want %v and anna, n4, n6 as others", r.IDs, r.Groups, r.Others, want)
	}
}

// TestReadersWithinIsContainment holds readers_within, the set difference the checks of agents compare lists of readers
// with (T-71), to <@ for random lists: empty ones, repeated ids, equal, wider and narrower ones.
func TestReadersWithinIsContainment(t *testing.T) {
	db, ctx := setup(t)
	rng := rand.New(rand.NewPCG(71, 71))
	list := func() []string {
		out := []string{}
		for range rng.IntN(6) {
			out = append(out, fmt.Sprintf("a%d", rng.IntN(5)))
		}
		return out
	}
	within := 0
	for range 300 {
		a, b := list(), list()
		var got, want bool
		if err := db.pool.QueryRow(ctx, "SELECT readers_within($1, $2), $1::text[] <@ $2::text[]", a, b).Scan(&got, &want); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("readers_within(%v, %v) = %v, <@ says %v", a, b, got, want)
		}
		if got {
			within++
		}
	}
	if within == 0 || within == 300 {
		t.Fatalf("the random lists tell nothing: %d of 300 within", within)
	}
}
