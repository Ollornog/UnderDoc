//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// openGear opens the details of the active window and answers their text, once the facts are there.
func openGear(b *browser) string {
	b.t.Helper()
	b.clickOn(`[data-act="gear"]`, 1)
	if !b.waitFor(`!!document.querySelector('aside[data-drawer] [data-facts] dd')`) {
		b.t.Fatal("the details panel")
	}
	return b.eval(`document.querySelector('aside[data-drawer] [data-facts]').innerText`)
}

// The details of a page from the folder source show only what the server knows: no creation date, no author and no
// version count made up by the mockup (B-46).
func TestTheDetailsOfAFolderSourcePageShowNothingMadeUp(t *testing.T) {
	b, base := setupWithDatabase(t)
	clean(t, "folder page", b.open(base+"/o/plan"))
	b.ready("Network plan")
	got := openGear(b)
	for _, made := range []string{"Sep 12", "12 versions", "by —", "by –", "Created", "Versions"} {
		if strings.Contains(got, made) {
			t.Errorf("the panel shows %q: %s", made, got)
		}
	}
	for _, known := range []string{"Network plan", "ops/net/plan.md", "Changed"} {
		if !strings.Contains(got, known) {
			t.Errorf("the panel lacks %q: %s", known, got)
		}
	}
	// A folder of the folder source has no date either.
	clean(t, "folder", b.open(base+"/f/ops/net"))
	b.ready("net")
	got = openGear(b)
	for _, made := range []string{"Sep 12", "12 versions", "by —", "by –", "Created", "Changed", "Versions"} {
		if strings.Contains(got, made) {
			t.Errorf("the panel of the folder shows %q: %s", made, got)
		}
	}
}
