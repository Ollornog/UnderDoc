// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mod(t *testing.T, path, version string, files map[string]string) module {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return module{path, version, dir}
}

func TestParseDropsMainModuleAndDoubles(t *testing.T) {
	out := "example.com/b\tv1.2.0\t/x/b\n\t\t\nexample.com/a\tv0.1.0\t/x/a\nexample.com/main\t\t/src\nexample.com/a\tv0.1.0\t/x/a\n"
	got := parse(out)
	if len(got) != 2 || got[0].Path != "example.com/a" || got[1].Path != "example.com/b" {
		t.Fatalf("parse = %+v", got)
	}
}

func TestRenderNamesEveryModuleWithVersionAndText(t *testing.T) {
	a := mod(t, "example.com/a", "v1.0.0", map[string]string{"LICENSE": "MIT text A\r\nsecond line\r\n", "main.go": "package a"})
	b := mod(t, "example.com/b", "v2.3.4", map[string]string{"LICENSE.md": "BSD text B", "NOTICE": "notice B"})
	text, err := render([]module{a, b})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"example.com/a v1.0.0 (LICENSE)", "MIT text A", "example.com/b v2.3.4 (LICENSE.md)", "BSD text B", "(NOTICE)", "notice B"} {
		if !strings.Contains(text, want) {
			t.Errorf("notice text lacks %q", want)
		}
	}
	if strings.Contains(text, "package a") || strings.Contains(text, "\r") {
		t.Error("source file or CR in the notice text")
	}
}

func TestAModuleWithoutLicenceFileIsAnError(t *testing.T) {
	ok := mod(t, "example.com/ok", "v1.0.0", map[string]string{"LICENSE": "x"})
	bare := mod(t, "example.com/bare", "v1.0.0", map[string]string{"main.go": "package bare"})
	_, err := render([]module{ok, bare})
	if err == nil || !strings.Contains(err.Error(), "example.com/bare") {
		t.Fatalf("err = %v, want one naming example.com/bare", err)
	}
}

func TestNoticeFileNames(t *testing.T) {
	for name, want := range map[string]bool{"LICENSE": true, "License.txt": true, "COPYING": true, "NOTICE": true, "PATENTS": true, "main.go": false, "licensing.go": false, "LICENSE.go": false, "README.md": false} {
		if got := noticeFile(name); got != want {
			t.Errorf("noticeFile(%q) = %v, want %v", name, got, want)
		}
	}
}
