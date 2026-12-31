// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"
)

// TestWikiVersionsFlag: --versions takes a count of 0 or more (T-189); anything else is a usage error, before the
// database is opened.
func TestWikiVersionsFlag(t *testing.T) {
	t.Setenv("UNDERDOC_DATABASE_URL", "")
	for _, bad := range [][]string{{"--versions", "-1"}, {"--versions", "many"}, {"--versions=1.5"}, {"--versions"}} {
		// The directory comes last: after a bare --versions it is taken for its value, which is no count either.
		args := append(append([]string{"import", "--wiki", "--owner", "anna"}, bad...), t.TempDir())
		if code, _, errOut := runCommand(t, args...); code != 2 || !strings.Contains(errOut, "[--versions <n>]") {
			t.Errorf("%q: exit %d, %q", bad, code, errOut)
		}
	}
}
