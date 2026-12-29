//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"testing"

	"github.com/Ollornog/UnderDoc/internal/files/pdftest"
)

// TestAFileFromTheListIsInTheAddress: a file opened from the list of the view Files puts its path /o/<id> into the
// address, as a page does, so a reload and a sent link open the file again, not the page shown before it (T-154).
func TestAFileFromTheListIsInTheAddress(t *testing.T) {
	b, base, _, _ := setupWithFiles(t)
	b.open(base + "/")
	b.ready("")
	b.openMyFiles()
	b.choose(`[aria-label=Nav3] [data-act="fup"]`, writeTemp(t, "leaflet.pdf", pdftest.Build([]pdftest.Page{{Text: "A leaflet"}})))
	b.filesSettled()
	before := b.eval(`location.pathname`)
	b.clickOn(probe(b, `[aria-label=Nav3] [data-act="fopen"]`, "leaflet.pdf"), 1)
	b.ready("leaflet.pdf")
	id := b.eval(`D[Object.keys(D).find(k => D[k]?.n === 'leaflet.pdf' && D[k].sid)].sid`)
	if len(id) != 10 {
		t.Fatalf("the file: %q", id)
	}
	if got := b.eval(`location.pathname`); got != "/o/"+id {
		t.Fatalf("the address after opening the file from the list: %q (before %q), want /o/%s", got, before, id)
	}
	// Back goes to what was shown before, forward to the file again: opening it was a step of its own.
	b.eval(`history.back()`)
	if !b.waitFor(`location.pathname === ` + "'" + before + "'") {
		t.Errorf("back: %s", b.eval(`location.pathname`))
	}
	b.eval(`history.forward()`)
	if !b.waitFor(`location.pathname === '/o/` + id + `'`) {
		t.Errorf("forward: %s", b.eval(`location.pathname`))
	}
	// A reload, as a link sent to someone else, opens the file.
	b.open(base + "/o/" + id)
	b.ready("leaflet.pdf")
	if got := b.eval(`location.pathname`); got != "/o/"+id {
		t.Errorf("the address after the reload: %q", got)
	}
}
