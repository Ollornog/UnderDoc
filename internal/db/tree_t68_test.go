// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
)

// TestTreeIsDecidedAsForEachObject holds object_tree_denied, which decides a whole tree for one account at once (T-68),
// to the one check: for trees rooted at the top, in the middle and at the bottom of randomly built trees, for every
// account (an unknown one included), every action, as a person and as an agent, with and without what lies in the trash,
// it names exactly the objects of the tree on which object_may says no. The trees mix what decides: owners, private
// levels, breaks of the inheritance, entries of persons, groups (nested, archived, taken over from the sign-in, with and
// without subgroups) and the tenant, allow and deny, entries of agents, an archived space, the rules page, links of every
// mode (expired or not, made by makers who may or may not share), locked accounts, service accounts and their limits.
func TestTreeIsDecidedAsForEachObject(t *testing.T) {
	actions := []string{ActRead, ActComment, ActCreate, ActWrite, ActDelete, ActShare, ActManage}
	var total [3]int     // decisions compared, of them denied, of them allowed through a link
	var modeTotal [3]int // decisions refused by the mode of a place, as a person, as an agent, reviewing (T-187)
	// What counts as refused by the mode: reviewing, only a place of agents only (service accounts are agents anyway).
	counted := [3][]string{{ViaPeopleOnly, ViaAgentsOnly}, {ViaPeopleOnly, ViaAgentsOnly}, {ViaAgentsOnly}}
	for seed := range uint64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			db, ctx := setup(t)
			rng := rand.New(rand.NewPCG(seed, 68))
			accounts, spaces, inner, _ := randomTree(t, db, ctx, rng)
			pick := func(list []string) string { return list[rng.IntN(len(list))] }
			roots := append([]string{}, spaces...)
			for range 2 {
				roots = append(roots, pick(inner))
			}
			// Every account and action at once per tree: the objects denied set-based and one by one, and what differs.
			viewers := append(append([]string{}, accounts...), "nobody", "")
			// A person, an agent, and a person reviewing (T-187), whom a place of agents only does not refuse.
			for agent, as := range []context.Context{asPerson(anna), asAgent(anna), reviewing(asPerson(anna))} {
				// With the mode, and for the person also without it (object_may_rights), as whoever gives rights asks it.
				modes := []bool{true}
				if agent == 0 {
					modes = append(modes, false)
				}
				for _, root := range roots {
					for _, alive := range []bool{true, false} {
						for _, mode := range modes {
							var onlySet, onlyOne []string
							var pairs, denied, links, byMode int
							if err := db.pool.QueryRow(as, `WITH RECURSIVE down AS (
									SELECT id FROM objects WHERE id = $1
									UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE NOT $4 OR c.deleted_at IS NULL
								), va AS (
									SELECT v, a FROM unnest($2::text[]) v CROSS JOIN unnest($3::text[]) a
								), got AS (
									SELECT va.v, va.a, x FROM va, LATERAL object_tree_denied($1, va.v, va.a, $4, $6) x
								), want AS (
									SELECT va.v, va.a, d.id AS x FROM va, down d
									WHERE NOT CASE WHEN $6 THEN object_may(d.id, va.v, va.a) ELSE object_may_rights(d.id, va.v, va.a) END
								), link AS (
									SELECT va.v, va.a, d.id AS x FROM va, down d WHERE $5 AND (object_decide(d.id, va.v, va.a, request_agent(), true)).via = 'link'
								), moded AS (
									SELECT va.v, va.a, d.id AS x FROM va, down d
									WHERE $6 AND (object_decide(d.id, va.v, va.a, request_agent(), true)).via = ANY ($7::text[])
								) SELECT
									(SELECT coalesce(array_agg(format('%s %s %s', v, a, x) ORDER BY v, a, x), '{}') FROM (TABLE got EXCEPT TABLE want) e),
									(SELECT coalesce(array_agg(format('%s %s %s', v, a, x) ORDER BY v, a, x), '{}') FROM (TABLE want EXCEPT TABLE got) e),
									(SELECT count(*) FROM va CROSS JOIN down), (SELECT count(*) FROM want), (SELECT count(*) FROM link),
									(SELECT count(*) FROM moded)`,
								root, viewers, actions, alive, agent == 0 && !alive && mode, mode, counted[agent]).Scan(&onlySet, &onlyOne, &pairs, &denied, &links, &byMode); err != nil {
								t.Fatal(err)
							}
							if len(onlySet) > 0 || len(onlyOne) > 0 {
								t.Errorf("the tree of %s (as %d, alive %v, mode %v): denied only set-based %v, only one by one %v",
									root, agent, alive, mode, onlySet, onlyOne)
							}
							total[0], total[1], total[2] = total[0]+pairs, total[1]+denied, total[2]+links
							modeTotal[agent] += byMode
						}
					}
				}
			}
		})
	}
	// The comparison means something only where both answers and the links occur.
	if total[1] == 0 || total[1] == total[0] || total[2] == 0 {
		t.Errorf("of %d decisions %d denied and %d allowed through a link: the trees do not mix what decides", total[0], total[1], total[2])
	}
	// The mode refuses people and agents somewhere, and never a person who reviews.
	if modeTotal[0] == 0 || modeTotal[1] == 0 || modeTotal[2] != 0 {
		t.Errorf("refused by the mode: %d as a person, %d as an agent, %d reviewing; want some, some, none", modeTotal[0], modeTotal[1], modeTotal[2])
	}
	t.Logf("%d decisions compared, %d denied, %d allowed through a link; by the mode %v", total[0], total[1], total[2], modeTotal)
}

// TestDeletionDecidesTheTreeAtOnce: deleting or moving away a tree goes when the viewer may delete everything alive in
// it and is refused when one object deep inside shuts them out, whatever lies in the trash below (T-68); deleting for
// good counts what lies in the trash as well.
func TestDeletionDecidesTheTreeAtOnce(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	folder, _ := db.CreateFolder(ctx, anna, "Folder", space.ID)
	inner, _ := db.CreateFolder(ctx, anna, "Inner", folder.ID)
	deep, _ := db.CreatePage(ctx, anna, "Deep", inner.ID)
	gone, _ := db.CreatePage(ctx, anna, "Gone", inner.ID)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, bob.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, gone.ID, admin, ToPerson, bob.ID, entries(ActDelete, Deny), true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = now(), deleted_by = owner WHERE id = $1", gone.ID); err != nil {
		t.Fatal(err)
	}
	if err := mayTakeAll(ctx, db.pool, folder.ID, bob.ID, true); err != nil {
		t.Errorf("bob deleting a tree he may delete all alive of: %v", err)
	}
	if err := mayTakeAll(ctx, db.pool, folder.ID, bob.ID, false); !errors.Is(err, ErrHeldBelow) {
		t.Errorf("bob deleting for good a tree with a page in the trash shut to him: %v, want ErrHeldBelow", err)
	}
	// On one level a deny of the person beats an allow of the whole tenant.
	if _, err := db.pool.Exec(ctx, `INSERT INTO grants (object, kind, who, action, value) VALUES
		($1, 'tenant', '', 'delete', 'allow'), ($1, 'person', $2, 'delete', 'deny')`, deep.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(asPerson(bob), folder.ID, bob.ID); !errors.Is(err, ErrHeldBelow) {
		t.Errorf("bob deleting a tree with a page deep inside shut to him: %v, want ErrHeldBelow", err)
	}
	if err := mayTakeAll(asAgent(anna), db.pool, folder.ID, anna.ID, true); err != nil {
		t.Errorf("an agent of the owner deleting the tree: %v", err)
	}
	if _, err := db.pool.Exec(ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'agents', '', 'delete', 'deny')", space.ID); err != nil {
		t.Fatal(err)
	}
	if err := mayTakeAll(asAgent(anna), db.pool, folder.ID, anna.ID, true); !errors.Is(err, ErrHeldBelow) {
		t.Errorf("an agent of the owner deleting a tree its agents may not delete: %v, want ErrHeldBelow", err)
	}
	if err := mayTakeAll(asPerson(anna), db.pool, folder.ID, anna.ID, true); err != nil {
		t.Errorf("the owner herself deleting the tree: %v", err)
	}
	if err := db.Delete(asPerson(anna), folder.ID, anna.ID); err != nil {
		t.Errorf("the owner deleting the tree: %v", err)
	}
}

// randomTree builds the random trees of TestTreeIsDecidedAsForEachObject in db: accounts (persons, service accounts, one
// locked, groups of the sign-in, limits of agents), nested local and taken over groups (one archived), two spaces with
// folders and pages three levels deep (other owners, breaks of the inheritance, private levels, objects in the trash, an
// archived space, the rules page), entries of every kind, and links of every mode. It returns the accounts, the spaces,
// the objects inside them and every object.
func randomTree(t *testing.T, db *DB, ctx context.Context, rng *rand.Rand) (accounts, spaces, inner, objects []string) {
	t.Helper()
	actions := []string{ActRead, ActComment, ActCreate, ActWrite, ActDelete, ActShare, ActManage}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	pick := func(list []string) string { return list[rng.IntN(len(list))] }
	// Accounts: persons, two service accounts, one locked, some with groups from the sign-in, some with limits.
	for i := range 10 {
		id := fmt.Sprintf("t%d", i)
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
	for _, a := range []string{"t8", pick(accounts[:8]), bob.ID} {
		var limits []string
		for _, x := range []string{ActRead, ActComment, ActCreate, ActWrite, ActDelete} {
			if rng.IntN(2) == 0 {
				limits = append(limits, x)
			}
		}
		exec("INSERT INTO agent_limits (account, actions) VALUES ($1, $2) ON CONFLICT DO NOTHING", a, nonNil(limits))
	}
	// Groups: four local, two taken over; nested without cycles; one or two archived.
	var groups []string
	for i := range 6 {
		id := fmt.Sprintf("99999993%02d", i)
		groups = append(groups, id)
		source, name := "local", fmt.Sprintf("Local%d", i)
		if i >= 4 {
			source, name = "synced", fmt.Sprintf("Sync%d", i-4)
		}
		exec("INSERT INTO groups (id, name, source) VALUES ($1, $2, $3)", id, name, source)
		if source == "local" {
			for _, a := range accounts {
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
	// Objects: two spaces, folders three levels deep with pages on each level.
	for s := range 2 {
		space, err := db.CreateCollection(ctx, anna, fmt.Sprintf("Space %d", s), "")
		if err != nil {
			t.Fatal(err)
		}
		objects, spaces = append(objects, space.ID), append(spaces, space.ID)
		parents := []string{space.ID}
		for depth := range 3 {
			var next []string
			for _, p := range parents {
				for k := range 2 {
					folder, err := db.CreateFolder(ctx, anna, fmt.Sprintf("Folder %d.%d", depth, k), p)
					if err != nil {
						t.Fatal(err)
					}
					page, err := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d.%d", depth, k), p)
					if err != nil {
						t.Fatal(err)
					}
					objects, inner, next = append(objects, folder.ID, page.ID), append(inner, folder.ID, page.ID), append(next, folder.ID)
				}
			}
			parents = next[:2]
		}
	}
	for _, o := range objects {
		if rng.IntN(3) == 0 {
			exec("UPDATE objects SET owner = $2 WHERE id = $1", o, pick(accounts))
		}
		if rng.IntN(4) == 0 {
			exec("UPDATE objects SET inherit = false WHERE id = $1", o)
		}
		// Who writes here (T-187): a mode on some, the nearest decides.
		if rng.IntN(3) == 0 {
			exec("UPDATE objects SET writing = $2 WHERE id = $1", o, pick([]string{WritingPeople, WritingTogether, WritingAgents}))
		}
	}
	for range 2 {
		if rng.IntN(2) == 0 {
			exec("UPDATE objects SET private = true WHERE id = $1", pick(inner))
		}
	}
	for range 4 {
		exec("UPDATE objects SET deleted_at = now(), deleted_by = owner WHERE id = $1", pick(inner))
	}
	if rng.IntN(2) == 0 {
		exec("UPDATE objects SET archived = now() WHERE id = $1", pick(spaces))
	}
	if rng.IntN(2) == 0 {
		exec("INSERT INTO agent_settings (rules_page) VALUES ($1)", pick(inner))
	}
	// Entries: of every kind and action, allow and deny; agents kept out of an action now and then.
	var entered []string
	for range 30 {
		o, action, value := pick(objects), pick(actions), pick([]string{"allow", "deny"})
		entered = append(entered, o)
		switch rng.IntN(7) {
		case 0, 1:
			exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', $2, $3, $4) ON CONFLICT DO NOTHING", o, pick(accounts), action, value)
		case 2, 3:
			exec("INSERT INTO grants (object, kind, who, action, value, subgroups) VALUES ($1, 'group', $2, $3, $4, $5) ON CONFLICT DO NOTHING",
				o, pick(groups), action, value, rng.IntN(2) == 0)
		case 4, 5:
			exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', $2, $3) ON CONFLICT DO NOTHING", o, action, value)
		default:
			exec("INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'agents', '', $2, 'deny') ON CONFLICT DO NOTHING", o, action)
		}
	}
	// Links: every mode, some expired, made by anyone (often the owner, who may share), taken by some.
	for i := range 6 {
		id := fmt.Sprintf("99999994%02d", i)
		expires := map[int]string{0: "NULL", 1: "now() - interval '1 hour'", 2: "now() + interval '1 hour'"}[rng.IntN(3)]
		o, maker := pick(objects), pick(accounts)
		if rng.IntN(2) == 0 {
			o = pick(entered)
		}
		if rng.IntN(2) == 0 {
			maker = anna.ID
		}
		exec(fmt.Sprintf("INSERT INTO share_links (id, object, token, mode, expires, created_by) VALUES ($1, $2, decode(repeat('%02d', 32), 'hex'), $3, %s, $4)", 40+i, expires),
			id, o, pick([]string{"read", "comment", "edit", "edit", "upload"}), maker)
		for _, a := range accounts {
			if rng.IntN(3) == 0 {
				exec("INSERT INTO share_link_users (link, account) VALUES ($1, $2)", id, a)
			}
		}
	}
	return accounts, spaces, inner, objects
}

// openUpEach is how mayOpenUp decided before T-81, object by object with object_may: whether an action of $3 is shut to
// $2 on $1 or below it where the inheritance goes, and whether all of those lie in the trash. What one holds to give is
// what the rights allow (right_allowed): the mode of a place (T-187) says who writes there, it takes no right away.
const openUpEach = `WITH RECURSIVE down AS (
		SELECT id, deleted_at, 0 AS depth FROM objects WHERE id = $1
		UNION ALL SELECT c.id, c.deleted_at, down.depth + 1 FROM objects c JOIN down ON c.parent = down.id
			WHERE c.inherit AND NOT c.private AND down.depth < 200
	), shut AS (
		SELECT DISTINCT down.id, down.deleted_at FROM down CROSS JOIN unnest($3::text[]) a WHERE NOT right_allowed(object_decide(down.id, $2, a, request_agent(), true))
	) SELECT EXISTS (SELECT 1 FROM shut), NOT EXISTS (SELECT 1 FROM shut WHERE deleted_at IS NULL)`

// TestOpeningUpIsDecidedAsForEachObject holds mayOpenUp, which decides the tree below an entry at once since T-81, to
// what it said object by object: on the random trees of TestTreeIsDecidedAsForEachObject, for every account (an
// unknown one included), every single action and all of them together, as a person and as an agent, on spaces, folders
// and pages (private ones, breaks of the inheritance, the trash and an archived space among them), it refuses exactly
// where the old check refused, with the same reason; an administrator is never refused.
func TestOpeningUpIsDecidedAsForEachObject(t *testing.T) {
	actions := []string{ActRead, ActComment, ActCreate, ActWrite, ActDelete, ActShare, ActManage}
	sets := [][]string{actions}
	for _, a := range actions {
		sets = append(sets, []string{a})
	}
	outcomes := map[string]int{}
	for seed := range uint64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			db, ctx := setup(t)
			rng := rand.New(rand.NewPCG(seed, 81))
			accounts, spaces, inner, _ := randomTree(t, db, ctx, rng)
			roots := append([]string{}, spaces...)
			for range 4 {
				roots = append(roots, inner[rng.IntN(len(inner))])
			}
			viewers := append(append([]string{}, accounts...), "nobody")
			for agent, as := range []context.Context{asPerson(anna), asAgent(anna)} {
				for _, root := range roots {
					for _, v := range viewers {
						for _, set := range sets {
							var shut, inTrash bool
							if err := db.pool.QueryRow(as, openUpEach, root, v, set).Scan(&shut, &inTrash); err != nil {
								t.Fatal(err)
							}
							var want error
							switch {
							case shut && inTrash:
								want = ErrWidenTrash
							case shut:
								want = ErrWiden
							}
							got := db.mayOpenUp(as, db.pool, Object{ID: root}, Actor{ID: v}, set)
							if !errors.Is(got, want) || (want == nil && got != nil) {
								t.Errorf("%s opening %v on %s (agent %v): %v, object by object %v", v, set, root, agent == 1, got, want)
							}
							outcomes[fmt.Sprint(want)]++
							if err := db.mayOpenUp(as, db.pool, Object{ID: root}, Actor{ID: v, Admin: true}, set); err != nil {
								t.Errorf("an administrator %s opening %v on %s: %v", v, set, root, err)
							}
						}
					}
				}
			}
		})
	}
	// The comparison means something only where every answer occurs.
	if len(outcomes) != 3 {
		t.Errorf("the trees do not give every answer: %v", outcomes)
	}
	t.Logf("answers compared: %v", outcomes)
}
