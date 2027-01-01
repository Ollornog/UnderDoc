// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The tree of the workspace (B-44): GET /api/state builds every collection a person sees with what lies in it. It comes
// from a fixed number of queries, whatever the number of objects, and shows exactly what the walk object by object
// showed: the roles, names and rights of each.

// ivoOnly is the account that imported the team wiki: it owns every space and shares some of them.
var ivoOnly = merged2(bobOnly, map[string]string{"Remote-User": "ivo", "Remote-Id": "1100", "Remote-Name": "Ivo Sand"})

// queryProbe counts the statements of one request and keeps the last context that carried its account, so the walk
// object by object can run as that same request did.
type queryProbe struct {
	mu      sync.Mutex
	queries int
	last    context.Context
	// stop is called before the statement with the number stopAt, if set (B-45).
	stopAt int
	stop   func()
}

func (p *queryProbe) hook(ctx context.Context, _ string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queries++
	if _, ok := account.From(ctx); ok {
		p.last = ctx
	}
	if p.stop != nil && p.queries == p.stopAt {
		p.stop()
	}
}

// serve sends a GET with the probe in its context.
func (s *site) serve(ctx context.Context, target string, headers map[string]string) *httptest.ResponseRecorder {
	s.t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	if host := request.Header.Get("Host"); host != "" {
		request.Host = host
	}
	s.http.ServeHTTP(recorder, request)
	return recorder
}

// teamImport is an invented team wiki with one space per area, owned by the account that imported it.
type teamImport struct {
	s        *site
	db       *db.DB
	options  Options
	ivo      account.User
	anna     string
	bob      string
	spaces   []db.Object
	folders  map[string][]db.Object
	archived string
	denied   string
	noAgents string
	deepest  string
	bookmark string
	n        int
}

// grow adds spaces, folders and pages: every folder after the second of a space lies in the one before it, a fifth of
// the pages lie in a space itself, the others in the folders in turn.
func (ti *teamImport) grow(t *testing.T, spaces, folders, pages int) []db.Object {
	t.Helper()
	ctx := inMain()
	var made []db.Object
	for range spaces {
		ti.n++
		space, err := ti.db.CreateCollection(ctx, ti.ivo, fmt.Sprintf("Area %d", ti.n), "")
		if err != nil {
			t.Fatal(err)
		}
		made = append(made, space)
	}
	var inside []db.Object
	for j := range folders {
		space := made[j%len(made)]
		parent := space.ID
		if in := ti.folders[space.ID]; len(in) >= 2 {
			parent = in[len(in)-1].ID
		}
		ti.n++
		f, err := ti.db.CreateFolder(ctx, ti.ivo, fmt.Sprintf("Topic %d", ti.n), parent)
		if err != nil {
			t.Fatal(err)
		}
		ti.folders[space.ID] = append(ti.folders[space.ID], f)
		inside = append(inside, f)
	}
	for k := range pages {
		parent := made[k%len(made)].ID
		if k%5 != 0 && len(inside) > 0 {
			parent = inside[k%len(inside)].ID
		}
		ti.n++
		if _, err := ti.db.CreatePage(ctx, ti.ivo, fmt.Sprintf("Note %d", ti.n), parent); err != nil {
			t.Fatal(err)
		}
	}
	ti.spaces = append(ti.spaces, made...)
	return made
}

// share grants Anna edit and Bob read on spaces.
func (ti *teamImport) share(t *testing.T, spaces []db.Object, bob bool) {
	t.Helper()
	for _, space := range spaces {
		if err := ti.db.SetGrant(inMain(), space.ID, db.Actor{ID: ti.ivo.ID}, db.ToPerson, ti.anna, db.RoleEdit); err != nil {
			t.Fatal(err)
		}
		if bob {
			if err := ti.db.SetGrant(inMain(), space.ID, db.Actor{ID: ti.ivo.ID}, db.ToPerson, ti.bob, db.RoleRead); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// withImport builds the import: spaces, folders and pages, shared spaces of which Anna sees shared and Bob two thirds,
// and in them what the rights make of a tree: a deny on a folder for Bob, a folder that breaks the inheritance, a deny on
// Agents, a grant to Bob deep in a space he does not read, something in the trash, a chain deeper than the tree goes, a
// bookmark Bob hides, an archived space, Anna's private notes, and a space of another tenant.
func withImport(t *testing.T, spaces, folders, pages, shared int) *teamImport {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	if _, err := database.CreateTenant(context.Background(), "acme", "Acme Ltd"); err != nil {
		t.Fatal(err)
	}
	// With the module Bookmarks, so the tree asks which kinds a person hides.
	options := Options{DB: database, Tenants: tenant.ModeMany, TenantDomain: tenantDomain, Modules: bookmarksOn(t)}
	s := newSite(t, options, sample)
	for _, who := range []map[string]string{at(mainHost), at(mainHost, bobOnly), at(mainHost, ivoOnly), at(acmeHost)} {
		if got := s.getWith("/api/state", who); got.Code != http.StatusOK {
			t.Fatalf("the first request: %d %s", got.Code, got.Body.String())
		}
	}
	accountOf := func(remote string) string {
		a, err := database.AccountByRemoteID(inMain(), remote)
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	ti := &teamImport{s: s, db: database, options: options, ivo: account.User{ID: accountOf(ivoOnly["Remote-Id"])}, anna: accountOf(gateHeaders["Remote-Id"]),
		bob: accountOf(bob["Remote-Id"]), folders: map[string][]db.Object{}}
	ti.grow(t, spaces, folders, pages)
	ti.share(t, ti.spaces[:shared*2/3], true)
	ti.share(t, ti.spaces[shared*2/3:shared], false)
	ctx, ivo := inMain(), db.Actor{ID: ti.ivo.ID}

	// Bob may not read the first folder of the first space, the folder of the second space breaks the inheritance,
	// Agents may not read the folder of the third.
	ti.denied = ti.folders[ti.spaces[0].ID][0].ID
	if err := database.SetEntries(ctx, ti.denied, ivo, db.ToPerson, ti.bob, map[string]string{"read": db.Deny}, true); err != nil {
		t.Fatal(err)
	}
	broken := ti.folders[ti.spaces[1].ID][0].ID
	if err := database.SetInherit(ctx, broken, ivo, false); err != nil {
		t.Fatal(err)
	}
	below, err := database.CreatePage(ctx, ti.ivo, "Below the break", broken)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetGrant(ctx, below.ID, ivo, db.ToPerson, ti.bob, db.RoleRead); err != nil {
		t.Fatal(err)
	}
	ti.noAgents = ti.folders[ti.spaces[2].ID][0].ID
	if err := database.SetEntries(ctx, ti.noAgents, ivo, db.ToAgents, "", map[string]string{"read": db.Deny}, true); err != nil {
		t.Fatal(err)
	}
	// Bob reads a page deep in a space he does not read: it is no part of his tree.
	hidden := ti.folders[ti.spaces[shared].ID]
	deep, err := database.CreatePage(ctx, ti.ivo, "Deep grant", hidden[len(hidden)-1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.SetGrant(ctx, deep.ID, ivo, db.ToPerson, ti.bob, db.RoleEdit); err != nil {
		t.Fatal(err)
	}
	// In the trash.
	if err := database.Delete(ctx, ti.folders[ti.spaces[3].ID][1].ID, ti.ivo.ID); err != nil {
		t.Fatal(err)
	}
	// Twelve folders inside each other, deeper than the tree goes.
	parent := ti.spaces[0].ID
	for i := range 12 {
		f, err := database.CreateFolder(ctx, ti.ivo, fmt.Sprintf("Level %d", i+1), parent)
		if err != nil {
			t.Fatal(err)
		}
		parent = f.ID
	}
	ti.deepest = parent
	mark, err := database.CreateBookmark(ctx, ti.ivo, ti.spaces[0].ID, "Reference", "https://example.com/", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	ti.bookmark = mark.ID
	if err := database.SetHiddenModules(ctx, ti.bob, []string{module.Bookmarks}); err != nil {
		t.Fatal(err)
	}
	ti.archived = ti.spaces[4].ID
	if got := s.send(http.MethodPut, "/api/objects/"+ti.archived+"/archive", `{"archived":true}`, at(mainHost, ivoOnly)); got.Code != http.StatusNoContent {
		t.Fatalf("archiving: %d %s", got.Code, got.Body.String())
	}
	state := decode[apiState](t, s.getWith("/api/state", at(mainHost)))
	if _, err := database.CreatePage(ctx, account.User{ID: ti.anna}, "Private plan", state.Collections[0].ID); err != nil {
		t.Fatal(err)
	}
	s.sharedCollection(`{"title":"Elsewhere"}`, at(acmeHost))
	if err := database.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	return ti
}

// reader is one person asking for the tree.
type reader struct {
	name    string
	headers map[string]string
	query   string
	// hidden are the kinds the person hides.
	hidden []string
}

func readers() []reader {
	return []reader{
		{name: "administrator", headers: at(mainHost)},
		{name: "administrator with the archive", headers: at(mainHost), query: "?archive=1"},
		{name: "reader with rules on paths", headers: at(mainHost, bobOnly), hidden: []string{db.KindBookmark}},
		{name: "agent", headers: at(mainHost, map[string]string{"Remote-Auth": "oauth"})},
		{name: "another tenant", headers: at(acmeHost)},
		{name: "owner who does not administer", headers: at(mainHost, ivoOnly)},
	}
}

// state asks for the tree as a reader and returns it, the number of statements and the context of the request.
func (ti *teamImport) state(t *testing.T, r reader) (apiState, int, context.Context) {
	t.Helper()
	probe := &queryProbe{}
	got := ti.s.serve(db.WithQueryHook(context.Background(), probe.hook), "/api/state"+r.query, r.headers)
	if got.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", r.name, got.Code, got.Body.String())
	}
	return decode[apiState](t, got), probe.queries, probe.last
}

// walked is the tree as the walk object by object built it before B-44: the role, the children and the name of the
// owner asked for each object, and whether the viewer may archive for each space.
func walked(t *testing.T, database *db.DB, ctx context.Context, r reader, archive bool) []apiNode {
	t.Helper()
	ctx = db.WithQueryHook(context.WithoutCancel(ctx), nil)
	user, _ := account.From(ctx)
	actor := db.Actor{ID: user.ID, Admin: user.Admin, Role: user.AdminRole, Delegate: user.Has(account.PermArchiveGroups) && !user.Admin,
		Auditor: user.Has(account.PermAudit)}
	var node func(o db.Object, depth int) apiNode
	node = func(o db.Object, depth int) apiNode {
		n := apiNode{ID: o.ID, Title: o.Title, Kind: o.Kind, Private: o.Private, Owner: database.AccountName(ctx, o.Owner),
			Access: o.Access, Breaks: o.Breaks, Mine: o.Owner == user.ID, Tags: o.Tags, Width: o.Width, Contents: o.Contents, Template: o.Template,
			Archived: o.Archived, PageKind: o.PageKind, Kids: []apiNode{}}
		if depth == 0 && o.Parent == "" && o.Kind == db.KindCollection && !o.Private {
			may, err := database.MayArchive(ctx, o.ID, actor)
			if err != nil {
				t.Fatal(err)
			}
			n.Archive = may
		}
		role, err := database.Role(ctx, o.ID, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		n.Role = role
		if depth > 8 {
			return n
		}
		children, err := database.Children(ctx, o.ID, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range children {
			if !slices.Contains(r.hidden, c.Kind) {
				n.Kids = append(n.Kids, node(c, depth+1))
			}
		}
		return n
	}
	tops, err := database.Collections(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if archive {
		archived, err := database.ArchivedSpaces(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		tops = append(tops, slices.DeleteFunc(archived, func(o db.Object) bool { return o.Area != db.AreaDocs })...)
	}
	out := []apiNode{}
	for _, o := range tops {
		out = append(out, node(o, 0))
	}
	return out
}

// fromDatabase are the collections of the database in a state, without those of the folder source after them.
func fromDatabase(nodes []apiNode) []apiNode {
	return slices.DeleteFunc(slices.Clone(nodes), func(n apiNode) bool { return strings.HasPrefix(n.ID, "f:") })
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func countNodes(nodes []apiNode) int {
	n := len(nodes)
	for _, c := range nodes {
		n += countNodes(c.Kids)
	}
	return n
}

// TestTheTreeIsTheWalkObjectByObject: for an administrator, with the archive, a reader with rules on paths, an agent and
// someone of another tenant, the tree of /api/state is the one the walk object by object built, node by node with roles,
// owners and the right to archive; and the rights show in it (B-44).
func TestTheTreeIsTheWalkObjectByObject(t *testing.T) {
	ti := withImport(t, 12, 30, 120, 8)
	trees := map[string]string{}
	for _, r := range readers() {
		state, _, ctx := ti.state(t, r)
		got, want := fromDatabase(state.Collections), walked(t, ti.db, ctx, r, r.query != "")
		if g, w := asJSON(t, got), asJSON(t, want); g != w {
			t.Errorf("%s: the tree is not the walk object by object\n got %d nodes\nwant %d nodes\n%s", r.name, countNodes(got), countNodes(want), firstDifference(g, w))
		}
		trees[r.name] = asJSON(t, got)
		switch r.name {
		case "administrator":
			if findNode(got, ti.bookmark) == nil || findNode(got, ti.denied) == nil || findNode(got, ti.noAgents) == nil || findNode(got, ti.archived) != nil {
				t.Errorf("the administrator sees the bookmark and both folders, not the archive")
			}
			if n := findNode(got, ti.spaces[0].ID); n == nil || n.Role != db.RoleEdit || n.Owner != "Ivo Sand" || n.Mine || !n.Archive {
				t.Errorf("a shared space for the administrator: %+v", n)
			}
		case "administrator with the archive":
			if findNode(got, ti.archived) == nil {
				t.Error("the archive is asked for and missing")
			}
		case "reader with rules on paths":
			if findNode(got, ti.bookmark) != nil || findNode(got, ti.denied) != nil || findNode(got, ti.spaces[0].ID) == nil {
				t.Error("Bob sees the first space without the denied folder and the hidden bookmark")
			}
			if n := findNode(got, ti.spaces[0].ID); n == nil || n.Role != db.RoleRead || n.Archive {
				t.Errorf("a shared space for a reader: %+v", n)
			}
		case "agent":
			if findNode(got, ti.noAgents) != nil || findNode(got, ti.spaces[0].ID) == nil {
				t.Error("the agent sees the folder closed to Agents")
			}
		case "another tenant":
			if len(got) == 0 || findNode(got, ti.spaces[0].ID) != nil {
				t.Errorf("another tenant: %d collections", len(got))
			}
		case "owner who does not administer":
			if n := findNode(got, ti.spaces[0].ID); n == nil || n.Role != db.RoleOwner || !n.Mine || !n.Archive {
				t.Errorf("a space for its owner: %+v", n)
			}
		}
	}
	if trees["administrator"] == trees["reader with rules on paths"] || trees["administrator"] == trees["agent"] {
		t.Error("the trees of different readers are the same")
	}
	// The chain ends at the depth the tree goes to: the tenth level has no children.
	state, _, _ := ti.state(t, readers()[0])
	chain := findNode(state.Collections, ti.spaces[0].ID)
	depth := 0
	for chain != nil {
		next := slices.IndexFunc(chain.Kids, func(n apiNode) bool { return strings.HasPrefix(n.Title, "Level ") })
		if next < 0 {
			break
		}
		chain, depth = &chain.Kids[next], depth+1
	}
	if depth != 9 || len(chain.Kids) != 0 {
		t.Errorf("the chain goes %d levels deep", depth)
	}
}

// firstDifference shows where two texts part.
func firstDifference(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(la), len(lb)) {
		if la[i] != lb[i] {
			return fmt.Sprintf("line %d: got %s, want %s", i+1, la[i], lb[i])
		}
	}
	return fmt.Sprintf("lengths %d and %d", len(la), len(lb))
}

// TestTheTreeOfALargeImportTakesFewQueries: a large team wiki (42 spaces, 115 folders, 578 pages; the person sees 15
// of the spaces) costs the same number of statements as after it grew by a third, and few of them; the time is logged
// (B-44).
func TestTheTreeOfALargeImportTakesFewQueries(t *testing.T) {
	ti := withImport(t, 42, 115, 578, 15)
	for _, r := range readers()[:3] {
		state, queries, _ := ti.state(t, r)
		start := time.Now()
		for range 3 {
			ti.state(t, r)
		}
		t.Logf("%s: %d nodes, %d statements, %v per request", r.name, countNodes(state.Collections), queries, time.Since(start)/3)
	}
	// Each count comes right after a request that fills what the handler keeps, so a cache that ran out in between
	// does not count.
	ti.state(t, readers()[0])
	_, before, _ := ti.state(t, readers()[0])
	more := ti.grow(t, 14, 40, 190)
	ti.share(t, more[:5], true)
	ti.state(t, readers()[0])
	state, after, _ := ti.state(t, readers()[0])
	t.Logf("after growing: %d nodes, %d statements", countNodes(state.Collections), after)
	if before != after {
		t.Errorf("the tree took %d statements, and %d after it grew: it costs per object", before, after)
	}
	if after > 30 {
		t.Errorf("the tree took %d statements", after)
	}
}
