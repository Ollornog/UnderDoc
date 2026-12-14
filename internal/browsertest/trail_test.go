//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A failed browser test leaves a trail: where the page stood, what it showed, what it complained about in the console,
// and with BROWSER_FAILURES a picture. Proven on a test that fails on purpose in a process of its own.
func TestAFailedTestLeavesATrail(t *testing.T) {
	folder := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run", "^TestHelperFailsOnPurpose$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), "UNDERDOC_BROWSERTEST_FAIL_ON_PURPOSE=1", "BROWSER_FAILURES="+folder)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err == nil {
		t.Fatalf("the helper test did not fail:\n%s", text)
	}
	for _, want := range []string{
		"the failure on purpose",
		"trail of the failed test:",
		"address: /o/plan",
		"text: ",
		"Network plan",
		"markup: <div id=\"root\"",
		"error: a complaint on purpose",
		"uncaught: Uncaught Error: thrown on purpose",
		"requests on their way: 0",
		"trail of the requests (+",
		"network (Chrome): ",
		"trail of the server:\n",
		"server: ",
		"trail: picture ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the trail lacks %q:\n%s", want, text)
		}
	}
	pictures, _ := filepath.Glob(filepath.Join(folder, "TestHelperFailsOnPurpose-*.png"))
	if len(pictures) != 1 {
		t.Fatalf("one picture of the page: %v", pictures)
	}
	if head, err := os.ReadFile(pictures[0]); err != nil || !strings.HasPrefix(string(head), "\x89PNG") {
		t.Errorf("the picture is a PNG: %v", err)
	}
}

// TestHelperFailsOnPurpose is the failing test of TestAFailedTestLeavesATrail; without its variable it does nothing.
func TestHelperFailsOnPurpose(t *testing.T) {
	if os.Getenv("UNDERDOC_BROWSERTEST_FAIL_ON_PURPOSE") == "" {
		return
	}
	b, base := setup(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.eval(`(() => { console.error('a complaint on purpose'); setTimeout(() => { throw new Error('thrown on purpose'); }); return 1; })()`)
	b.waitFor(`(window.trail || []).some(l => l.includes('thrown on purpose'))`)
	t.Error("the failure on purpose")
}
