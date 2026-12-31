// SPDX-License-Identifier: MIT

package web

import (
	"cmp"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/id"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestOldAddresses: the addresses a wiki had lead where its import put them (T-192), with 301 and never kept, to whoever
// may read where they lead. An address for one person alone leads each to their own place; a real route comes first; an
// object in the trash, one the reader may not read and an address nobody knows give the very same answer, so no old
// address tells what the reader may not see.
func TestOldAddresses(t *testing.T) {
	urls := pgtest.URL(t)
	database, err := db.Open(context.Background(), urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database}, sample)
	for _, who := range []map[string]string{nil, plain, carlOf} {
		s.send(http.MethodGet, "/api/state", "", who)
	}
	page := func(title, key string) *db.Node {
		return &db.Node{Object: db.Object{Kind: db.KindPage, Title: title}, Key: key}
	}
	filesRoot, filesFolder := id.New(), id.New()
	ctx := tenant.With(context.Background(), tenant.Main)
	done, err := database.ImportAll(ctx, "anna", db.ImportSet{
		Have: func(string) bool { return false }, // the files hold no blob
		Tops: []db.Top{
			{Title: "Old team", Node: &db.Node{Object: db.Object{Kind: db.KindCollection, Access: db.RoleRead}, Key: "team",
				Kids: []*db.Node{page("Start", "start"), page("Gone", "gone"), page("Bobs", "bobs")}}},
			{Title: "Notes of anna", Node: &db.Node{Object: db.Object{Kind: db.KindCollection, Private: true}, Key: "annas",
				Kids: []*db.Node{page("Mine", "mine")}}},
			{Title: "Shared", Node: &db.Node{Object: db.Object{Kind: db.KindCollection, Access: db.RoleRead}, Key: "shared"},
				Files: &db.FileNode{Object: db.Object{ID: filesRoot, Kind: db.KindCollection, Title: "Shared"},
					Kids: []*db.FileNode{{Object: db.Object{ID: filesFolder, Kind: db.KindFolder, Title: "Plans"}}}}},
		},
		Addresses: []db.OldAddress{
			{Path: "/old/team/start.md", Object: "start"},
			{Path: "/old/team/", Object: "team"},
			{Path: "/old/a b/grüße.md", Object: "start"},
			{Path: "/old/anna/mine.md", Object: "mine"},
			{Path: "/old/me/", Object: "mine", Person: "1007"},
			{Path: "/old/me/", Object: "bobs", Person: "1002"},
			{Path: "/profile", Object: "start"},
			{Path: "/old/gone.md", Object: "gone"},
			{Path: "/old/nothing.md", Object: "no such key"},
			{Path: "/old/team/start.md", Object: "gone"},
			{Path: "/old/files/", Object: filesRoot},
			{Path: "/old/files/plans/", Object: filesFolder},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, top := range done.Tops {
		kids, err := database.Children(ctx, top.ID, "1007")
		if err != nil {
			t.Fatal(err)
		}
		ids[top.Title] = top.ID
		for _, k := range kids {
			ids[k.Title] = k.ID
		}
	}
	ids["files of Shared"], ids["Plans"] = cmp.Or(done.Files.Renamed[filesRoot], filesRoot), cmp.Or(done.Files.Renamed[filesFolder], filesFolder)
	if done.Addresses != 10 || !slices.Contains(done.Warnings, "old address /old/nothing.md: the import made nothing it names") ||
		!slices.Contains(done.Warnings, "old address /old/team/start.md: named twice, the first holds") {
		t.Fatalf("%d addresses, warnings %q", done.Addresses, done.Warnings)
	}
	get := func(target string, who map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		return s.getWith(target, merged(who))
	}
	moved := func(target string, who map[string]string, to string) {
		t.Helper()
		got := get(target, who)
		if got.Code != http.StatusMovedPermanently || got.Header().Get("Location") != "/o/"+ids[to] || got.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d to %q (%q), want %s", target, got.Code, got.Header().Get("Location"), got.Header().Get("Cache-Control"), to)
			return
		}
		// Where it leads, the workspace opens the object.
		if there := get(got.Header().Get("Location"), who); there.Code != http.StatusOK {
			t.Errorf("%s leads to %s, which answers %d", target, got.Header().Get("Location"), there.Code)
		}
	}
	moved("/old/files/", nil, "files of Shared")
	moved("/old/files/plans/", plain, "Plans")
	moved("/old/team/start.md", plain, "Start")
	moved("/old/team/", plain, "Old team")
	moved("/old/a%20b/gr%C3%BC%C3%9Fe.md", plain, "Start")
	moved("/old/anna/mine.md", nil, "Mine")
	// One old path, each person to their own place.
	moved("/old/me/", nil, "Mine")
	moved("/old/me/", plain, "Bobs")

	// A real route comes first.
	if got := get("/profile", plain); got.Code != http.StatusOK {
		t.Errorf("a real route under an old address: %d %q", got.Code, got.Header().Get("Location"))
	}

	// What the reader may not see answers as an address nobody knows: the same status, headers and page.
	if got := s.send(http.MethodDelete, "/api/objects/"+ids["Gone"], "", sameSite); got.Code >= 300 {
		t.Fatalf("to the trash: %d %s", got.Code, got.Body.String())
	}
	unknown := get("/old/nobody-knows.md", plain)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("an unknown address: %d", unknown.Code)
	}
	for name, got := range map[string]*httptest.ResponseRecorder{
		"anna's own page, to bob":      get("/old/anna/mine.md", plain),
		"an object in the trash":       get("/old/gone.md", plain),
		"one person's address, to one": get("/old/me/", carlOf),
	} {
		if got.Code != unknown.Code || got.Body.String() != unknown.Body.String() || !sameHeaders(got.Header(), unknown.Header()) {
			t.Errorf("%s: %d %v\n%s\nwhere unknown gives %d %v", name, got.Code, got.Header(), got.Body.String(), unknown.Code, unknown.Header())
		}
	}
}

// TestRoutedPaths: the paths a route of UnderDoc answers, or the router cleans with a redirect, are named, so the import
// keeps no old address there (T-192); the others are free, a tool with one segment among them.
func TestRoutedPaths(t *testing.T) {
	paths := []string{"/mcp", "/api/objects", "/tools/team/calc/", "/files/a.pdf", "/profile", "/", "/old//x", "/o/abc",
		"/w/company/pages/start.md", "/w/company/", "/find", "/tools/calc/", "/changes/x", "/a b/grüße.md"}
	routed, err := RoutedPaths(Options{}, paths)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/mcp", "/api/objects", "/tools/team/calc/", "/files/a.pdf", "/profile", "/", "/old//x", "/o/abc"}
	if !slices.Equal(routed, want) {
		t.Errorf("routed %q, want %q", routed, want)
	}
}

// sameHeaders tells whether two answers carry the same headers, but for the date, which the clock gives.
func sameHeaders(a, b http.Header) bool {
	a, b = a.Clone(), b.Clone()
	a.Del("Date")
	b.Del("Date")
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !slices.Equal(v, b[k]) {
			return false
		}
	}
	return true
}
