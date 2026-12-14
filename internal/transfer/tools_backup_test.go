// SPDX-License-Identifier: MIT

package transfer

import (
	"strings"
	"testing"
)

// TestToolsOfABackup: the tools of a manifest are read as an import checks them. Attack: a type the manifest names is
// not believed (a script served as a page would run where it should not), a hash that is none, a record that is no JSON
// and a path that climbs out are refused.
func TestToolsOfABackup(t *testing.T) {
	sha := strings.Repeat("a", 64)
	tool := func(change func(*backupTool)) []backupTool {
		b := backupTool{ID: "t1", Place: "p1", Name: "calc", Title: "Calc", Versions: []backupToolVersion{{Number: 1, Start: "index.html",
			Files: []backupToolFile{{Path: "index.html", SHA256: sha, Size: 1, Type: "text/html"}, {Path: "app.js", SHA256: sha, Size: 1, Type: "text/html"}}}}}
		if change != nil {
			change(&b)
		}
		return []backupTool{b}
	}
	var sources []string
	got, err := toolsOfBackup(tool(nil), func(sha, current string) { sources = append(sources, sha+current) })
	if err != nil {
		t.Fatal(err)
	}
	files := got["p1"][0].Versions[0].Files
	if files[1].Type != "text/javascript; charset=utf-8" || files[0].Type != "text/html; charset=utf-8" || len(sources) != 2 {
		t.Errorf("the files: %+v, sources %v", files, sources)
	}
	for name, change := range map[string]func(*backupTool){
		"a hash that is none":      func(b *backupTool) { b.Versions[0].Files[0].SHA256 = "../x" },
		"a record that is no JSON": func(b *backupTool) { b.Source = "{" },
		"a path that climbs out":   func(b *backupTool) { b.Versions[0].Files[1].Path = "../app.js" },
	} {
		if _, err := toolsOfBackup(tool(change), func(string, string) {}); err == nil {
			t.Errorf("%s was read", name)
		}
	}
}
