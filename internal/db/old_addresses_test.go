// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestOldAddressFor: an old address leads only where the viewer may read (T-192), exactly as the object answers them:
// never in another tenant, never to a private object of someone else, never for an agent beyond what it may read, the
// entry for the viewer alone before the one for everyone; anything else is ErrNotFound.
func TestOldAddressFor(t *testing.T) {
	db := open(t)
	if err := db.SeeAccount(inMain(), carl); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateTenant(inMain(), "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	page := func(title, key string) *Node { return &Node{Object: Object{Kind: KindPage, Title: title}, Key: key} }
	done, err := db.ImportAll(inMain(), anna.Login, ImportSet{
		Tops: []Top{
			{Title: "Team", Node: &Node{Object: Object{Kind: KindCollection, Access: RoleRead}, Key: "team", Kids: []*Node{page("Start", "start")}}},
			{Title: "Anna's", Node: &Node{Object: Object{Kind: KindCollection, Private: true}, Key: "annas", Kids: []*Node{page("Mine", "mine")}}},
		},
		Addresses: []OldAddress{
			{Path: "/a", Object: "start"},
			{Path: "/m", Object: "mine"},
			{Path: "/p", Object: "mine"},
			{Path: "/p", Object: "start", Person: bob.ID},
			{Path: "/q", Object: "start", Person: bob.ID},
		},
	})
	if err != nil || done.Addresses != 5 {
		t.Fatalf("%+v %v", done, err)
	}
	other := tenant.With(context.Background(), "acme")
	for _, c := range []struct {
		name   string
		ctx    context.Context
		path   string
		viewer string
		want   string
	}{
		{"a reader of the team", inMain(), "/a", bob.ID, "Start"},
		{"the owner of a private page", inMain(), "/m", anna.ID, "Mine"},
		{"someone else, a private page", inMain(), "/m", bob.ID, ""},
		{"the agent of someone else", asAgent(bob), "/m", bob.ID, ""},
		{"the agent of the owner", asAgent(anna), "/a", anna.ID, "Start"},
		{"the entry for one alone first", inMain(), "/p", bob.ID, "Start"},
		{"the entry for everyone", inMain(), "/p", anna.ID, "Mine"},
		{"the entry for everyone, not readable", inMain(), "/p", carl.ID, ""},
		{"an entry for someone else alone", inMain(), "/q", carl.ID, ""},
		{"another tenant", other, "/a", anna.ID, ""},
		{"no account", inMain(), "/a", "", ""},
		{"an address nobody knows", inMain(), "/nothing", anna.ID, ""},
		{"no path of a request", inMain(), "a", anna.ID, ""},
	} {
		o, err := db.OldAddressFor(c.ctx, c.path, c.viewer)
		switch {
		case c.want == "" && !errors.Is(err, ErrNotFound):
			t.Errorf("%s: %q %v, want ErrNotFound", c.name, o.Title, err)
		case c.want != "" && (err != nil || o.Title != c.want):
			t.Errorf("%s: %q %v, want %q", c.name, o.Title, err, c.want)
		}
	}
	// In an archive it leads where the object answers: never further than the object itself.
	archived, err := db.ImportAll(inMain(), anna.Login, ImportSet{
		Tops: []Top{{Title: "Old", Node: &Node{Object: Object{Kind: KindCollection, Access: RoleRead, Archived: true}, Key: "old",
			Kids: []*Node{page("Kept", "kept")}}}},
		Addresses: []OldAddress{{Path: "/old/kept", Object: "kept"}},
	})
	if err != nil || archived.Addresses != 1 || !archived.Tops[0].Archived {
		t.Fatalf("%+v %v", archived, err)
	}
	kept, err := db.Children(inMain(), archived.Tops[0].ID, anna.ID)
	if err != nil || len(kept) != 1 {
		t.Fatal(kept, err)
	}
	for _, viewer := range []string{anna.ID, bob.ID, carl.ID} {
		_, objectErr := db.Object(inMain(), kept[0].ID, viewer)
		o, err := db.OldAddressFor(inMain(), "/old/kept", viewer)
		if (objectErr == nil) != (err == nil) || err == nil && o.ID != kept[0].ID || err != nil && !errors.Is(err, ErrNotFound) {
			t.Errorf("archived, %s: %q %v where the object answers %v", viewer, o.ID, err, objectErr)
		}
	}
	if _, err := db.OldAddressFor(inMain(), "/old/kept", anna.ID); err != nil {
		t.Errorf("archived, its owner: %v", err)
	}

	// In the trash it leads nowhere, as an address nobody knows.
	kids, err := db.Children(inMain(), done.Tops[0].ID, anna.ID)
	if err != nil || len(kids) != 1 {
		t.Fatal(kids, err)
	}
	if err := db.Delete(asPerson(anna), kids[0].ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if o, err := db.OldAddressFor(inMain(), "/a", bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("in the trash: %q %v", o.Title, err)
	}
}

// TestOldAddressesInParallel: two imports at once that name the same old address, in transactions of their own: one
// keeps it, the other waits for it and names it here already; neither fails, and the address leads where the first led.
func TestOldAddressesInParallel(t *testing.T) {
	db := open(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]Imported, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() {
			<-start
			results[i], errs[i] = db.ImportAll(inMain(), anna.Login, ImportSet{
				Tops:      []Top{{Title: []string{"First", "Second"}[i], Node: &Node{Object: Object{Kind: KindCollection, Access: RoleRead}, Key: "top"}}},
				Addresses: []OldAddress{{Path: "/race", Object: "top"}},
			})
		})
	}
	close(start)
	wg.Wait()
	kept, warned := 0, 0
	for i := range 2 {
		if errs[i] != nil {
			t.Fatalf("import %d: %v", i, errs[i])
		}
		kept += results[i].Addresses
		if slices.ContainsFunc(results[i].Warnings, func(w string) bool { return strings.Contains(w, "/race: here already") }) {
			warned++
		}
	}
	if kept != 1 || warned != 1 {
		t.Fatalf("kept %d, warned %d: %+v", kept, warned, results)
	}
	o, err := db.OldAddressFor(inMain(), "/race", bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first := results[0].Addresses == 1; first && o.Title != "First" || !first && o.Title != "Second" {
		t.Errorf("leads to %q", o.Title)
	}
}
