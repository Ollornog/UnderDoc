// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The roles of many objects in one pass (T-211, migration 179): object_roles gives for each object what object_role gives
// for it alone, so the tree of the workspace can take all roles from one statement.

// passTree is a generated tree with the corners of the one check in it, and the accounts that look at it.
type passTree struct {
	ids     []string // every object of the tenant Main, in the order made
	foreign []string // objects of another tenant
	viewers []string // accounts of every kind, an unknown one and none
	deep    string   // an object at the bottom of the deepest way
	lent    string   // a folder where share links lend more than the entries give
	acme    string   // an account of the other tenant
}

// setupSQL runs a statement of the setup on the pool in the tenant of ctx.
func setupSQL(t *testing.T, db *DB, ctx context.Context, sql string, args ...any) {
	t.Helper()
	if _, err := db.pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// generatedTree builds, from a fixed seed, a tree of spaces, folders and pages with deep inheritance, broken
// inheritance, private trees of one account inside the spaces of others, an archived space, objects in the trash, modes
// of writing, a space whose files are a folder deeper down, the rules page of agents with pages below it in a place of
// agents only, and entries for single actions of persons, groups with and without subgroups, the tenant and Agents,
// allowing and denying. Its accounts: members of nested groups, of a group taken over from the sign-in and of an
// archived group, a service account, a locked account, a group admin, an administrator, a person who limits their agents,
// holders of share links whose maker may or may not still share, an account of another tenant, an unknown account and
// none.
func generatedTree(t *testing.T, db *DB, objects int, seed uint64) passTree {
	t.Helper()
	ctx := inMain()
	r := rand.New(rand.NewPCG(seed, 2110))
	people := []account.User{
		{ID: "u-eve", Login: "eve", Name: "Eve"},
		{ID: "u-finn", Login: "finn", Name: "Finn"},
		{ID: "u-gus", Login: "gus", Name: "Gus"},
		{ID: "u-hal", Login: "hal", Name: "Hal"},
		{ID: "u-ida", Login: "ida", Name: "Ida"},
		{ID: "u-jon", Login: "jon", Name: "Jon", Groups: []string{"ops"}},
		{ID: "u-kim", Login: "kim", Name: "Kim"},
	}
	for _, u := range people {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	accounts := []string{anna.ID, bob.ID, carl.ID, dora.ID}
	for _, u := range people {
		accounts = append(accounts, u.ID)
	}
	// finn is a service account, gus is locked, dora administers, ida lets her agents read and comment only.
	setupSQL(t, db, ctx, "UPDATE accounts SET service = true WHERE id = 'u-finn'")
	setupSQL(t, db, ctx, "UPDATE accounts SET locked = now() WHERE id = 'u-gus'")
	setupSQL(t, db, ctx, "UPDATE accounts SET admin = true WHERE id = $1", dora.ID)
	setupSQL(t, db, ctx, "INSERT INTO agent_limits (account, actions) VALUES ('u-ida', ARRAY['read', 'comment'])")

	// Local groups writers ⊃ juniors ⊃ interns, an archived group old, and the group ops of the sign-in of anna and jon.
	groups := map[string]string{"writers": "g000000001", "juniors": "g000000002", "interns": "g000000003", "old": "g000000004"}
	for name, id := range groups {
		setupSQL(t, db, ctx, "INSERT INTO groups (id, name, source) VALUES ($1, $2, 'local')", id, name)
	}
	setupSQL(t, db, ctx, "INSERT INTO group_groups (grp, member) VALUES ('g000000001', 'g000000002'), ('g000000002', 'g000000003')")
	for grp, who := range map[string][]string{"g000000001": {bob.ID}, "g000000002": {carl.ID}, "g000000003": {"u-eve", "u-finn"}, "g000000004": {"u-kim", "u-eve"}} {
		for _, a := range who {
			setupSQL(t, db, ctx, "INSERT INTO group_members (grp, account) VALUES ($1, $2)", grp, a)
		}
	}
	setupSQL(t, db, ctx, "UPDATE groups SET archived = now() WHERE id = 'g000000004'")
	setupSQL(t, db, ctx, "INSERT INTO group_admins (grp, account) VALUES ('g000000002', 'u-hal')")
	var ops string
	if err := db.pool.QueryRow(ctx, "SELECT id FROM groups WHERE name = 'ops' AND source = 'synced'").Scan(&ops); err != nil {
		t.Fatal(err)
	}
	groupIDs := []string{groups["writers"], groups["juniors"], groups["interns"], groups["old"], ops}

	var tree passTree
	n := 0
	newID := func() string {
		n++
		return fmt.Sprintf("r%09d", n)
	}
	pick := func(list []string) string { return list[r.IntN(len(list))] }
	type made struct {
		id, parent string
		depth      int
		container  bool
	}
	var all []made
	var containers []made
	add := func(kind, parent, owner string, depth int, private bool) made {
		id := newID()
		var p any
		if parent != "" {
			p = parent
		}
		setupSQL(t, db, ctx, `INSERT INTO objects (id, kind, title, owner, parent, position, area, private) VALUES ($1, $2, $3, $4, $5, $6, 'docs', $7)`,
			id, kind, "Object "+id, owner, p, n, private)
		m := made{id: id, parent: parent, depth: depth, container: kind != KindPage}
		all = append(all, m)
		if m.container {
			containers = append(containers, m)
		}
		tree.ids = append(tree.ids, id)
		return m
	}
	// Eight spaces of different owners, then objects below whatever was made lately, so the ways get deep.
	for range 8 {
		add(KindCollection, "", pick(accounts), 0, false)
	}
	for len(all) < objects {
		window := containers[max(0, len(containers)-12):]
		parent := window[r.IntN(len(window))]
		kind := KindPage
		if r.IntN(10) < 4 {
			kind = KindFolder
		}
		add(kind, parent.id, pick(accounts), parent.depth+1, r.IntN(25) == 0)
	}
	for _, m := range all {
		if m.depth > 0 && r.IntN(10) == 0 {
			setupSQL(t, db, ctx, "UPDATE objects SET inherit = false WHERE id = $1", m.id)
		}
		if r.IntN(12) == 0 {
			setupSQL(t, db, ctx, "UPDATE objects SET writing = $2 WHERE id = $1", m.id, pick([]string{"people", "together", "agents"}))
		}
		if m.depth > 0 && r.IntN(20) == 0 {
			setupSQL(t, db, ctx, "UPDATE objects SET deleted_at = now(), deleted_by = owner WHERE id = $1", m.id)
		}
	}
	// Entries, mostly for one action each, so no action hides behind a preset.
	actions := []string{ActRead, ActComment, ActCreate, ActWrite, ActDelete, ActShare, ActManage}
	for _, m := range all {
		for range r.IntN(4) {
			action, value := pick(actions), pick([]string{Allow, Allow, Deny})
			switch k := r.IntN(20); {
			case k < 10:
				setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', $2, $3, $4) ON CONFLICT DO NOTHING",
					m.id, pick(accounts), action, value)
			case k < 16:
				setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value, subgroups) VALUES ($1, 'group', $2, $3, $4, $5) ON CONFLICT DO NOTHING",
					m.id, pick(groupIDs), action, value, r.IntN(3) > 0)
			case k < 18:
				setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', $2, $3) ON CONFLICT DO NOTHING",
					m.id, action, value)
			default:
				setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'agents', '', $2, 'deny') ON CONFLICT DO NOTHING",
					m.id, action)
			}
		}
		// Whole presets now and then, as the rights dialog sets them.
		if r.IntN(8) == 0 {
			who := pick(accounts)
			for _, a := range preset(pick([]string{RoleRead, RoleComment, RoleEdit, RoleManage})) {
				setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', $2, $3, 'allow') ON CONFLICT DO NOTHING", m.id, who, a)
			}
		}
	}
	// Every account reads every space, so the entries below decide, and the tenant reads the first one.
	for _, m := range all[:8] {
		for _, a := range accounts {
			setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', $2, 'read', 'allow') ON CONFLICT DO NOTHING", m.id, a)
		}
	}
	setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', 'comment', 'allow') ON CONFLICT DO NOTHING", all[0].id)

	// The corners: bob's page in anna's private folder inside carl's space, a private folder of anna in the archived
	// space, a space whose files are a folder further down, the rules page of agents with pages below it in a place of
	// agents only.
	space := add(KindCollection, "", carl.ID, 0, false)
	setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', 'read', 'allow'), ($1, 'tenant', '', 'write', 'allow')", space.id)
	private := add(KindFolder, space.id, anna.ID, 1, true)
	add(KindPage, private.id, bob.ID, 2, false)
	add(KindPage, add(KindFolder, private.id, anna.ID, 2, false).id, anna.ID, 3, false)
	// A mode of writing around private notes holds not in them: agents only around anna's, people only around dora's.
	setupSQL(t, db, ctx, "UPDATE objects SET writing = 'agents' WHERE id = $1", space.id)
	byPeople := add(KindFolder, space.id, carl.ID, 1, false)
	setupSQL(t, db, ctx, "UPDATE objects SET writing = 'people' WHERE id = $1", byPeople.id)
	add(KindPage, add(KindFolder, byPeople.id, dora.ID, 2, true).id, dora.ID, 3, false)
	archived := add(KindCollection, "", anna.ID, 0, false)
	setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', 'read', 'allow'), ($1, 'tenant', '', 'write', 'allow')", archived.id)
	inArchive := add(KindFolder, archived.id, anna.ID, 1, true)
	add(KindPage, inArchive.id, anna.ID, 2, false)
	add(KindPage, add(KindFolder, archived.id, bob.ID, 1, false).id, carl.ID, 2, false)
	setupSQL(t, db, ctx, "UPDATE objects SET archived = now(), archived_by = $2 WHERE id = $1", archived.id, anna.ID)
	files := add(KindCollection, "", bob.ID, 0, false)
	setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', 'read', 'allow')", files.id)
	for _, a := range preset(RoleEdit) {
		setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', $2, 'allow') ON CONFLICT DO NOTHING", files.id, a)
	}
	root := add(KindFolder, add(KindFolder, files.id, bob.ID, 1, false).id, bob.ID, 2, false)
	below := add(KindPage, root.id, carl.ID, 3, false)
	for _, s := range []string{all[1].id, all[2].id} {
		setupSQL(t, db, ctx, "UPDATE objects SET writing = $2 WHERE id = $1", s, pick([]string{"people", "agents"}))
	}
	setupSQL(t, db, ctx, "UPDATE objects SET writing = '' WHERE id IN ($1, $2, $3)", files.id, root.id, below.id)
	setupSQL(t, db, ctx, "INSERT INTO space_files (space, root) VALUES ($1, $2), ($3, $4)", all[1].id, root.id, all[2].id, containers[len(containers)/2].id)
	agentsOnly := add(KindFolder, files.id, bob.ID, 1, false)
	setupSQL(t, db, ctx, "UPDATE objects SET writing = 'agents' WHERE id = $1", agentsOnly.id)
	rules := add(KindPage, agentsOnly.id, bob.ID, 2, false)
	add(KindPage, add(KindPage, rules.id, carl.ID, 3, false).id, bob.ID, 4, false)
	add(KindPage, agentsOnly.id, carl.ID, 2, false)
	var settings int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM agent_settings").Scan(&settings); err != nil {
		t.Fatal(err)
	}
	if settings == 0 {
		setupSQL(t, db, ctx, "INSERT INTO agent_settings (rules_page) VALUES ($1)", rules.id)
	} else {
		setupSQL(t, db, ctx, "UPDATE agent_settings SET rules_page = $1", rules.id)
	}
	// Share links in a space everyone only reads: jon's to comment on a folder, whose maker bob owns the space; ida's to
	// edit the same folder from carl, who may share and edit there but not write below it; an expired one of kim; one to
	// read of hal, which lends nothing to an account; and a few at random.
	shared := add(KindCollection, "", bob.ID, 0, false)
	setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', 'read', 'allow')", shared.id)
	lent := add(KindFolder, shared.id, bob.ID, 1, false)
	add(KindPage, lent.id, bob.ID, 2, false)
	narrow := add(KindFolder, lent.id, bob.ID, 2, false)
	add(KindPage, narrow.id, bob.ID, 3, false)
	for _, a := range append(preset(RoleEdit), ActShare) {
		setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', $2, $3, 'allow')", shared.id, carl.ID, a)
	}
	setupSQL(t, db, ctx, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'person', $2, 'write', 'deny')", narrow.id, carl.ID)
	tree.lent = lent.id
	link := func(object, mode, maker, holder string, expired bool) {
		id := newID()
		expires := "NULL"
		if expired {
			expires = "now() - interval '1 day'"
		}
		setupSQL(t, db, ctx, "INSERT INTO share_links (id, object, token, mode, expires, created_by) VALUES ($1, $2, sha256(convert_to($1, 'UTF8')), $3, "+
			expires+", $4)", id, object, mode, maker)
		setupSQL(t, db, ctx, "INSERT INTO share_link_users (link, account) VALUES ($1, $2)", id, holder)
	}
	link(lent.id, "comment", bob.ID, "u-jon", false)
	link(lent.id, "edit", carl.ID, "u-ida", false)
	link(files.id, "edit", carl.ID, "u-ida", false)
	link(all[3].id, "edit", pick(accounts), "u-kim", true)
	link(all[4].id, "read", pick(accounts), "u-hal", false)
	for range 4 {
		m := all[r.IntN(len(all))]
		link(m.id, pick([]string{"comment", "edit"}), pick(accounts), pick(accounts), false)
	}
	deepest := all[0]
	for _, m := range all {
		if m.depth > deepest.depth {
			deepest = m
		}
	}
	tree.deep = deepest.id

	// Another tenant, with an account and a space of its own.
	if _, err := db.CreateTenant(context.Background(), "acme", "Acme Ltd"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	tree.acme = "u-zoe"
	if err := db.SeeAccount(acme, account.User{ID: tree.acme, Login: "zoe", Name: "Zoe"}); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		id := fmt.Sprintf("x%09d", i+1)
		setupSQL(t, db, acme, "INSERT INTO objects (id, kind, title, owner, area) VALUES ($1, 'collection', 'Elsewhere', $2, 'docs')", id, tree.acme)
		tree.foreign = append(tree.foreign, id)
	}
	setupSQL(t, db, acme, "INSERT INTO grants (object, kind, who, action, value) VALUES ($1, 'tenant', '', 'read', 'allow')", tree.foreign[0])
	tree.viewers = append(slices.Clone(accounts), tree.acme, "u-nobody", "")
	if err := db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	return tree
}

// preset is the actions of a role of ADR-29.
func preset(role string) []string {
	switch role {
	case RoleRead:
		return []string{ActRead}
	case RoleComment:
		return []string{ActRead, ActComment}
	case RoleEdit:
		return []string{ActRead, ActComment, ActCreate, ActWrite, ActDelete}
	}
	return []string{ActRead, ActComment, ActCreate, ActWrite, ActDelete, ActShare, ActManage}
}

// rankRow is one answer: an object and its rank.
type rankRow struct {
	object string
	rank   int
}

func ranks(t *testing.T, db *DB, ctx context.Context, sql, viewer string, ids []string) []rankRow {
	t.Helper()
	rows, err := db.pool.Query(ctx, sql, viewer, ids)
	if err != nil {
		t.Fatal(err)
	}
	var out []rankRow
	var row rankRow
	if _, err := pgx.ForEachRow(rows, []any{&row.object, &row.rank}, func() error {
		out = append(out, row)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

const (
	oneByOne = "SELECT obj, object_role(obj, $1) FROM unnest($2::text[]) WITH ORDINALITY AS t(obj, n) ORDER BY n"
	onePass  = "SELECT object, role FROM object_roles($1, $2)"
)

// passModes are the ways a request reaches the check (underdoc.agent off, on, review): a person at work, an agent, a
// person reviewing what agents did.
func passModes(base context.Context, viewer string) map[string]context.Context {
	person := account.User{ID: viewer, AuthKind: account.AuthSession}
	agent := account.User{ID: viewer, AuthKind: account.AuthOAuth}
	return map[string]context.Context{
		"person":    account.With(base, person),
		"agent":     account.With(base, agent),
		"reviewing": reviewing(account.With(base, person)),
	}
}

// TestTheRolesInOnePassAreThoseOneByOne: over a generated tree with every corner of the one check, object_roles gives
// each account in each way of asking exactly the role object_role gives object by object, also for objects of another
// tenant, unknown objects and duplicates, and whether the objects are asked all at once, shuffled or one alone (T-211).
// The tree reaches every role and every way object_decide decides by, or the comparison proves little.
func TestTheRolesInOnePassAreThoseOneByOne(t *testing.T) {
	db, _ := setup(t)
	tree := generatedTree(t, db, 260, 211)
	r := rand.New(rand.NewPCG(211, 47))
	ids := append(slices.Clone(tree.ids), tree.foreign...)
	ids = append(ids, "rzzzzzzzzz", tree.ids[5], tree.deep)
	shuffled := slices.Clone(ids)
	r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	seen := map[int]int{}
	mismatches := 0
	for _, base := range []struct {
		name    string
		ctx     context.Context
		viewers []string
	}{{"main", inMain(), tree.viewers}, {"acme", tenant.With(context.Background(), "acme"), []string{tree.acme, anna.ID, ""}}} {
		for _, viewer := range base.viewers {
			for mode, ctx := range passModes(base.ctx, viewer) {
				asks := [][]string{ids}
				if mode == "person" {
					asks = append(asks, shuffled, []string{tree.deep})
				}
				for _, asked := range asks {
					want, got := ranks(t, db, ctx, oneByOne, viewer, asked), ranks(t, db, ctx, onePass, viewer, asked)
					if len(got) != len(asked) {
						t.Fatalf("%s %s %q: %d answers for %d objects", base.name, mode, viewer, len(got), len(asked))
					}
					for i := range want {
						seen[want[i].rank]++
						if got[i] != want[i] {
							mismatches++
							if mismatches <= 20 {
								t.Errorf("%s, %s %q, %s: one pass %+v, one by one %+v", base.name, mode, viewer, asked[i], got[i], want[i])
							}
						}
					}
				}
				// A list keeps its rows by "role at least reading" (pagequery.go): that is object_may 'read' (B-51).
				rows, err := db.pool.Query(ctx, `SELECT object FROM object_roles($1, $2)
					WHERE (role >= 1) IS DISTINCT FROM coalesce(object_may(object, $1, 'read'), false)`, viewer, ids)
				if err != nil {
					t.Fatal(err)
				}
				apart, err := pgx.CollectRows(rows, pgx.RowTo[string])
				if err != nil {
					t.Fatal(err)
				}
				if len(apart) > 0 {
					t.Errorf("%s, %s %q: role at least reading and object_may read differ on %v", base.name, mode, viewer, apart)
				}
			}
		}
	}
	if mismatches > 0 {
		t.Errorf("%d roles differ", mismatches)
	}
	for rank := range 6 {
		if seen[rank] == 0 {
			t.Errorf("no object has the rank %d: the tree misses a corner (%v)", rank, seen)
		}
	}
	t.Logf("ranks compared: %v", seen)
	// Links decide roles in the tree, or the comparison of the objects below them proves little.
	for viewer, want := range map[string]string{"u-jon": RoleComment, "u-ida": RoleEdit, carl.ID: RoleEdit} {
		if got := role(t, db, tree.lent, viewer); got != want {
			t.Errorf("%s holds %s on the folder of the links, want %s", viewer, got, want)
		}
	}
	// Every way object_decide decides by occurs in the tree, allowing and refusing, for persons and agents.
	var vias []string
	for _, agent := range []bool{false, true} {
		for _, viewer := range tree.viewers {
			rows, err := db.pool.Query(inMain(), `SELECT DISTINCT d.via || ' ' || d.allowed FROM unnest($2::text[]) o,
				unnest(ARRAY['read', 'comment', 'create', 'write', 'delete', 'share', 'manage']) a,
				LATERAL object_decide(o, $1, a, $3, true) d`, viewer, tree.ids, agent)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			vias = append(vias, got...)
		}
	}
	slices.Sort(vias)
	vias = slices.Compact(vias)
	for _, want := range []string{"owner true", "owner above true", "entry true", "entry false", "link true", "private true", "private false",
		"none false", "agents false", "agents default false", "agents own false", "unknown false", "locked false", "archived false",
		"rules page false", "people only false", "agents only false"} {
		if !slices.Contains(vias, want) {
			t.Errorf("no decision by %q in the tree: %s", want, strings.Join(vias, ", "))
		}
	}
}

// TestTheRolesInOnePassRunAsTheCaller: object_roles runs with the rights of the role of the pool, as object_role does
// (T-157): no function of its owner, the search path of the session, and the pool may call it and nothing else of it.
// Row-level security so holds inside it: the objects of another tenant are none.
func TestTheRolesInOnePassRunAsTheCaller(t *testing.T) {
	db, ctx := setup(t)
	var user string
	var definer, execute, owns bool
	var config, oneConfig string
	if err := db.pool.QueryRow(ctx, `SELECT current_user, p.prosecdef, has_function_privilege(current_user, p.oid, 'EXECUTE'),
		pg_has_role(current_user, p.proowner, 'USAGE'), coalesce(array_to_string(p.proconfig, ','), ''),
		(SELECT coalesce(array_to_string(q.proconfig, ','), '') FROM pg_proc q WHERE q.oid = 'object_role(text,text)'::regprocedure)
		FROM pg_proc p WHERE p.oid = 'object_roles(text,text[])'::regprocedure`).Scan(&user, &definer, &execute, &owns, &config, &oneConfig); err != nil {
		t.Fatal(err)
	}
	if user != pgtest.App || definer || !execute || owns {
		t.Errorf("object_roles as %s: definer %v, execute %v, owner's rights %v", user, definer, execute, owns)
	}
	if strings.Contains(config, "search_path") || strings.Contains(oneConfig, "search_path") || config != "jit=off" {
		t.Errorf("object_roles sets %q, object_role %q", config, oneConfig)
	}
	space, err := db.createShared(ctx, anna, "Team")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateTenant(context.Background(), "acme", "Acme Ltd"); err != nil {
		t.Fatal(err)
	}
	acme := account.With(tenant.With(context.Background(), "acme"), account.User{ID: anna.ID, AuthKind: account.AuthSession})
	if got := ranks(t, db, acme, onePass, anna.ID, []string{space.ID}); len(got) != 1 || got[0].rank != 0 {
		t.Errorf("asked in another tenant, anna holds %+v on her space of Main", got)
	}
	if got := ranks(t, db, asPerson(anna), onePass, anna.ID, []string{space.ID}); len(got) != 1 || got[0].rank != 5 {
		t.Errorf("anna owns the space: %+v", got)
	}
}
