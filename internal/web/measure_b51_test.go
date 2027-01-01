// SPDX-License-Identifier: MIT

//go:build measure

package web

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestMeasureTheDocumentOfAListPage measures GET /api/doc on a page with a table of the pages of every space, as a
// register of a wiki that moved in has it (B-51): about a thousand objects, 300 of them cases that name a customer. It
// runs only under the build tag measure (go test -tags measure -run TestMeasureTheDocumentOfAListPage -v
// ./internal/web). On 2027-01-01 it took about 500 ms for an administrator before the rights of the rows and of their
// folders were decided in one pass, and stays below 300 ms since. The page also links to 150 pages and lists the pages of
// its folder (lists), which a register does.
func TestMeasureTheDocumentOfAListPage(t *testing.T) {
	ti := withImport(t, 20, 80, 640, 16)
	ctx := inMain()
	folder := ti.folders[ti.spaces[2].ID][1].ID
	page := func(title string) db.Object {
		p, err := ti.db.CreatePage(ctx, ti.ivo, title, folder)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	customer := page("Customer")
	for i := range 300 {
		fields := db.Fields{Status: "open", Refs: []db.FieldRef{{Key: "customer", To: customer.ID, Name: "customer"}}}
		if _, err := ti.db.SetPageFields(ctx, page(fmt.Sprintf("Case %d", i)).ID, ti.ivo.ID, fields); err != nil {
			t.Fatal(err)
		}
	}
	list := page("Customers")
	if _, err := ti.db.AddBlock(ctx, list.ID, ti.ivo.ID, "", "```data\nsource: pages\nfilter: customer\ncolumns: title, customer, status, description\n```"); err != nil {
		t.Fatal(err)
	}
	var links strings.Builder
	for i := range 150 {
		fmt.Fprintf(&links, "[link %d](/o/%s) ", i, page(fmt.Sprintf("Linked %d", i)).ID)
	}
	if _, err := ti.db.AddBlock(ctx, list.ID, ti.ivo.ID, "", links.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := ti.db.SetPageKind(ctx, list.ID, ti.ivo.ID, "register"); err != nil {
		t.Fatal(err)
	}
	if _, err := ti.db.SetPageFields(ctx, list.ID, ti.ivo.ID, db.Fields{Lists: "here"}); err != nil {
		t.Fatal(err)
	}
	if err := ti.db.Analyze(ctx); err != nil {
		t.Fatal(err)
	}
	for _, who := range []reader{readers()[0], readers()[2]} {
		var took []time.Duration
		var body string
		for range 7 {
			start := time.Now()
			got := ti.s.getWith("/api/doc/"+list.ID, who.headers)
			took = append(took, time.Since(start))
			if got.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", who.name, got.Code, got.Body.String())
			}
			body = got.Body.String()
		}
		slices.Sort(took)
		t.Logf("%s: median %v (%v to %v)", who.name, took[3], took[0], took[6])
		// The reader who may not read a folder of another space reads the cases of this one all the same.
		if !strings.Contains(body, "Case 299") {
			t.Errorf("%s: the table lacks its cases", who.name)
		}
		if took[3] >= 300*time.Millisecond {
			t.Errorf("%s: the page took %v", who.name, took[3])
		}
	}
}
