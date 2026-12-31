// SPDX-License-Identifier: MIT

package transfer

import (
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// addressWiki is a wiki of two spaces with its rights and the old addresses of its pages (T-192).
func addressWiki(addresses string) map[string]string {
	return map[string]string{
		"underdoc-wiki.yaml": "format: 1\nspaces:\n    - dir: company\n      ref: company\n      title: Company\n" +
			"    - dir: me-ab\n      ref: me:AB\n      title: Notes of AB\n      private: true\n",
		"underdoc-rights.yaml": "format: 1\npeople:\n    AB: {id: \"101\"}\n    CD: {id: \"102\", login: cd}\n    ZZ: {id: \"199\"}\n" +
			"spaces:\n    company:\n        owner: AB\n        everyone: read\n    me:AB:\n        owner: AB\n",
		"spaces/company/repo/Wiki/start.md":     "# Start\n",
		"spaces/company/repo/Wiki/team/plan.md": "# Plan\n",
		"spaces/company/repo/.umzuege":          "Wiki/alt.md\tWiki/start.md\nWiki/gruppe\tWiki/team\n",
		"spaces/me-ab/repo/Wiki/mine.md":        "# Mine\n",
		"spaces/company/store/meta.json":        `[{"ordner":"dateien","name":"plan.pdf","groesse":4,"sha256":"` + shaOf("%PDF") + `","von":"AB","erstellt":"2026-12-01 09:05"}]`,
		"spaces/company/store/dateien/plan.pdf": "%PDF",
		"underdoc-addresses.yaml":               addresses,
	}
}

// TestWikiAddresses: the old addresses of a wiki find the objects its import makes (T-192): a page, a folder, a space
// itself, a page and a folder where .umzuege moved them, an encoded path decoded, one for a person alone with their
// account or the one the import makes; what finds nothing is named and left out, and a file that is no address file
// stops the import.
func TestWikiAddresses(t *testing.T) {
	person := func(remote string) (string, string, bool) {
		if remote == "101" {
			return "ab", "u-ab", true
		}
		return "", "", false
	}
	read, err := ReadWiki(mapFS(addressWiki("format: 1\naddresses:\n"+
		"    - {path: /w/company/Wiki/start.md, space: company, page: Wiki/start.md}\n"+
		"    - {path: /w/company/Wiki/team/, space: company, page: Wiki/team}\n"+
		"    - {path: /w/company/, space: company}\n"+
		"    - {path: /w/company/Wiki/alt.md, space: company, page: Wiki/alt.md}\n"+
		"    - {path: /w/company/Wiki/gruppe/plan.md, space: company, page: Wiki/gruppe/plan.md}\n"+
		"    - {path: \"/w/company/Wiki/gr%C3%BC%C3%9Fe%20alt.md\", space: company, page: Wiki/start.md}\n"+
		"    - {path: /w/me/Wiki/mine.md, space: \"me:AB\", page: Wiki/mine.md, only: AB}\n"+
		"    - {path: /w/me/, space: company, only: CD}\n"+
		"    - {path: /w/none.md, space: nowhere}\n"+
		"    - {path: /w/company/Wiki/gone.md, space: company, page: Wiki/gone.md}\n"+
		"    - {path: /w/me/x, space: company, only: ZZ}\n"+
		"    - {path: /w/me/y, space: company, only: QQ}\n"+
		"    - {path: /f/company/Plan.pdf, space: company, file: dateien/Plan.pdf}\n"+
		"    - {path: /f/company/, space: company, file: .}\n"+
		"    - {path: /f/company/dateien/, space: company, file: dateien}\n"+
		"    - {path: /f/company/none.pdf, space: company, file: dateien/none.pdf}\n"+
		"    - {path: /f/me/, space: \"me:AB\", file: .}\n"+
		"    - {path: /f/both, space: company, page: Wiki/start.md, file: dateien/plan.pdf}\n"+
		"    - {path: \"relative/path\", space: company}\n"+
		"    - {path: \"/w/%zz\", space: company}\n")), WikiOptions{Person: person})
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]string{}
	var walk func(nodes []*db.Node)
	walk = func(nodes []*db.Node) {
		for _, n := range nodes {
			if n.Key != "" {
				titles[n.Key] = n.Title
			}
			walk(n.Kids)
		}
	}
	var files func(n *db.FileNode)
	files = func(n *db.FileNode) {
		titles[n.ID] = "file " + n.Title
		for _, k := range n.Kids {
			files(k)
		}
	}
	for _, top := range read.Set.Tops {
		if top.Node.Key != "" {
			titles[top.Node.Key] = top.Title
		}
		walk(top.Node.Kids)
		if top.Files != nil {
			files(top.Files)
		}
	}
	var got []string
	for _, a := range read.Set.Addresses {
		got = append(got, a.Path+" "+titles[a.Object]+" "+a.Person)
	}
	want := []string{
		"/w/company/Wiki/start.md Start ",
		"/w/company/Wiki/team/ team ",
		"/w/company/ Company ",
		"/w/company/Wiki/alt.md Start ",
		"/w/company/Wiki/gruppe/plan.md Plan ",
		"/w/company/Wiki/grüße alt.md Start ",
		"/w/me/Wiki/mine.md Mine u-ab",
		"/w/me/ Company " + db.NewAccountRef("102"),
		"/f/company/Plan.pdf file plan.pdf ",
		"/f/company/ file Company ",
		"/f/company/dateien/ file dateien ",
	}
	if !slices.Equal(got, want) {
		t.Errorf("addresses\n%q\nwant\n%q", got, want)
	}
	for _, w := range []string{
		`underdoc-addresses.yaml: /w/none.md: no space "nowhere", it is left out`,
		`underdoc-addresses.yaml: /w/company/Wiki/gone.md: no page or folder "Wiki/gone.md" in company, it is left out`,
		`underdoc-addresses.yaml: /w/me/x: it holds for "ZZ" alone, who has no account, it is left out`,
		`underdoc-addresses.yaml: /w/me/y: it holds for "QQ" alone, who has no account, it is left out`,
		`underdoc-addresses.yaml: relative/path: no path of a request, it is left out`,
		`underdoc-addresses.yaml: /w/%zz: no path of a request, it is left out`,
		`underdoc-addresses.yaml: /f/company/none.pdf: no file or folder "dateien/none.pdf" in the store of company, it is left out`,
		`underdoc-addresses.yaml: /f/me/: no file or folder "." in the store of me:AB, it is left out`,
		`underdoc-addresses.yaml: /f/both: a page and a file at once, it is left out`,
	} {
		if !slices.Contains(read.Warnings, w) {
			t.Errorf("no warning %q in\n%s", w, strings.Join(read.Warnings, "\n"))
		}
	}
	if len(read.Set.NewAccounts) != 1 || read.Set.NewAccounts[0].Login != "cd" {
		t.Errorf("new accounts %+v, want cd for the address it alone has", read.Set.NewAccounts)
	}
	for _, bad := range []string{"format: 2\naddresses: []\n", "format: 1\naddresses:\n    - {path: /a, space: company, anchor: x}\n", "format: 1\n  - x\n"} {
		if _, err := ReadWiki(mapFS(addressWiki(bad)), WikiOptions{Person: person}); err == nil || !strings.Contains(err.Error(), "underdoc-addresses.yaml") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
