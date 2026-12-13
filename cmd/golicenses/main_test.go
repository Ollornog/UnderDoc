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
	out := strings.Join([]string{"mod.example/b\tv1.2.0\t/x/b", "\t\t", "mod.example/a\tv0.1.0\t/x/a", "mod.example/main\t\t/src", "mod.example/a\tv0.1.0\t/x/a", ""}, "\n")
	got := parse(out)
	if len(got) != 2 || got[0].Path != "mod.example/a" || got[1].Path != "mod.example/b" {
		t.Fatalf("parse = %+v", got)
	}
}

func TestRenderNamesEveryModuleWithVersionAndText(t *testing.T) {
	a := mod(t, "mod.example/a", "v1.0.0", map[string]string{"LICENSE": "MIT text A\r\nsecond line\r\n", "main.go": "package a"})
	b := mod(t, "mod.example/b", "v2.3.4", map[string]string{"LICENSE.md": "BSD text B", "NOTICE": "notice B"})
	text, err := render([]module{a, b})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mod.example/a v1.0.0 (LICENSE)", "MIT text A", "mod.example/b v2.3.4 (LICENSE.md)", "BSD text B", "(NOTICE)", "notice B"} {
		if !strings.Contains(text, want) {
			t.Errorf("notice text lacks %q", want)
		}
	}
	if strings.Contains(text, "package a") || strings.Contains(text, "\r") {
		t.Error("source file or CR in the notice text")
	}
}

func TestAModuleWithoutLicenceFileIsAnError(t *testing.T) {
	ok := mod(t, "mod.example/ok", "v1.0.0", map[string]string{"LICENSE": "x"})
	bare := mod(t, "mod.example/bare", "v1.0.0", map[string]string{"main.go": "package bare"})
	_, err := render([]module{ok, bare})
	if err == nil || !strings.Contains(err.Error(), "mod.example/bare") {
		t.Fatalf("err = %v, want one naming mod.example/bare", err)
	}
}

func TestNoticeFileNames(t *testing.T) {
	for name, want := range map[string]bool{"LICENSE": true, "License.txt": true, "COPYING": true, "NOTICE": true, "PATENTS": true, "main.go": false, "licensing.go": false, "LICENSE.go": false, "README.md": false} {
		if got := noticeFile(name); got != want {
			t.Errorf("noticeFile(%q) = %v, want %v", name, got, want)
		}
	}
}
