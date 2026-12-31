// SPDX-License-Identifier: MIT

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The unit, the settings and the guide of an installation under systemd (T-191, deploy/systemd, docs/systemd.md) name
// only settings the binary reads: a setting renamed or misspelt there would be passed over in silence.

var settingName = regexp.MustCompile(`UNDERDOC_[A-Z0-9_]+`)

// settingsRead are the settings the binary reads, from its own source: every string that is nothing but the name of a
// setting, and NAME_FILE for every secret read with secretSetting. Names in comments and messages do not count.
func settingsRead(t *testing.T) map[string]bool {
	t.Helper()
	read, constants := map[string]bool{}, map[string]string{}
	var secrets []string
	files := token.NewFileSet()
	visit := func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if value, err := strconv.Unquote(n.Value); err == nil && settingName.FindString(value) == value && value != "" {
					read[value] = true
				}
			case *ast.ValueSpec:
				for i, name := range n.Names {
					if i < len(n.Values) {
						if lit, ok := n.Values[i].(*ast.BasicLit); ok {
							constants[name.Name], _ = strconv.Unquote(lit.Value)
						}
					}
				}
			case *ast.CallExpr:
				if fun, ok := n.Fun.(*ast.Ident); ok && fun.Name == "secretSetting" && len(n.Args) == 1 {
					switch arg := n.Args[0].(type) {
					case *ast.Ident:
						secrets = append(secrets, arg.Name)
					case *ast.SelectorExpr:
						secrets = append(secrets, arg.Sel.Name)
					}
				}
			}
			return true
		})
		return nil
	}
	for _, dir := range []string{".", "../../internal"} {
		if err := filepath.WalkDir(dir, visit); err != nil {
			t.Fatal(err)
		}
	}
	for _, secret := range secrets {
		name, ok := constants[secret]
		if !ok {
			t.Fatalf("secretSetting(%s): the constant is not found", secret)
		}
		read[name+fileSuffix] = true
	}
	// Named only to tell an operator to remove them.
	delete(read, "UNDERDOC_GATE")
	delete(read, "UNDERDOC_ADMIN_GROUP")
	if len(secrets) == 0 || !read["UNDERDOC_DIR"] || !read["UNDERDOC_SECRET_KEY_FILE"] {
		t.Fatalf("the settings of the source are not found: %v", read)
	}
	return read
}

// unknownSettings are the names of settings in a text that the binary does not read.
func unknownSettings(read map[string]bool, text string) []string {
	var unknown []string
	for _, name := range settingName.FindAllString(text, -1) {
		// UNDERDOC_GATE_* and the like name a family in prose.
		if !read[name] && !strings.HasSuffix(name, "_") {
			unknown = append(unknown, name)
		}
	}
	return unknown
}

func repoFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../..", path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// assignments are the NAME=value lines of an EnvironmentFile, also those commented out as "#NAME=value".
func assignments(t *testing.T, text string) map[string]string {
	t.Helper()
	line := regexp.MustCompile(`^#?([A-Z][A-Z0-9_]*)=(.*)$`)
	found := map[string]string{}
	for i, l := range strings.Split(text, "\n") {
		if m := line.FindStringSubmatch(l); m != nil {
			if strings.Contains(m[2], " #") {
				t.Errorf("line %d: systemd takes a comment after a value as part of it", i+1)
			}
			found[m[1]] = m[2]
		} else if l != "" && !strings.HasPrefix(l, "#") {
			t.Errorf("line %d is neither a setting nor a comment: %q", i+1, l)
		}
	}
	return found
}

func TestSystemdNamesOnlySettingsThatAreRead(t *testing.T) {
	read := settingsRead(t)
	// The check finds a setting that does not exist, and a name that is only in a comment of the source.
	for _, planted := range []string{"UNDERDOC_DATA_DIR=/x", "UNDERDOC_GATE=off", "UNDERDOC_FILES_MAX=1"} {
		if unknownSettings(read, planted) == nil {
			t.Errorf("%s passes", planted)
		}
	}
	for _, path := range []string{"deploy/systemd/underdoc.service", "deploy/systemd/underdoc.env.example",
		"docs/systemd.md", "i18n/docs/systemd.de.md"} {
		if unknown := unknownSettings(read, repoFile(t, path)); unknown != nil {
			t.Errorf("%s names settings the binary does not read: %v", path, slices.Compact(unknown))
		}
	}
	for name := range assignments(t, repoFile(t, "deploy/systemd/underdoc.env.example")) {
		// SSL_CERT_FILE is read by Go itself, for every TLS connection.
		if !read[name] && name != "SSL_CERT_FILE" {
			t.Errorf("underdoc.env.example sets %s, which the binary does not read", name)
		}
	}
}

// TestSystemdUnit: the unit runs as a user of its own with the settings from the file, hardened, and may write the content
// store alone, the same the example names.
func TestSystemdUnit(t *testing.T) {
	unit := repoFile(t, "deploy/systemd/underdoc.service")
	directives := map[string][]string{}
	for _, l := range strings.Split(unit, "\n") {
		if key, value, ok := strings.Cut(l, "="); ok && !strings.HasPrefix(l, "#") {
			directives[key] = append(directives[key], value)
		}
	}
	store := assignments(t, repoFile(t, "deploy/systemd/underdoc.env.example"))["UNDERDOC_STORE_DIR"]
	for key, want := range map[string]string{
		"User": "underdoc", "Group": "underdoc", "EnvironmentFile": "/etc/underdoc/underdoc.env",
		"ExecStart": "/usr/local/bin/underdoc serve", "NoNewPrivileges": "true", "ProtectSystem": "strict",
		"ProtectHome": "true", "CapabilityBoundingSet": "", "ReadWritePaths": store,
		"StateDirectory": strings.TrimPrefix(store, "/var/lib/"),
	} {
		if got := directives[key]; len(got) != 1 || got[0] != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for _, key := range []string{"Environment", "PassEnvironment"} {
		if directives[key] != nil {
			t.Errorf("%s in the unit: the settings come from the EnvironmentFile alone", key)
		}
	}
}
