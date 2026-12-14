// SPDX-License-Identifier: MIT

package gridport_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestOnlyTheStandardLibrary: gridport imports nothing but the Go standard library, its tests included, so it moves into
// a repository of its own as it is and asks nothing of a program that uses it (README.md, "Moving to its own
// repository"). A path whose first element holds a dot is a module from outside, unless it is gridport itself (the
// examples import it).
func TestOnlyTheStandardLibrary(t *testing.T) {
	const self = "github.com/Ollornog/gridport"
	names, err := filepath.Glob("*.go")
	if err != nil || len(names) == 0 {
		t.Fatalf("no Go files: %v", err)
	}
	for _, name := range names {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range f.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			if first, _, _ := strings.Cut(path, "/"); strings.Contains(first, ".") && path != self {
				t.Errorf("%s imports %s, which is not in the standard library", name, path)
			}
		}
	}
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(mod), "module "+self+"\n") || strings.Contains(string(mod), "require") || strings.Contains(string(mod), "replace") {
		t.Errorf("go.mod requires or replaces a module:\n%s", mod)
	}
}
