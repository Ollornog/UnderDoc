// SPDX-License-Identifier: MIT

package transfer

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

// cleanRightsCorpus is the corpus of rights with nothing in it the import leaves out on purpose: the company names its
// owner, and the person without an account is gone.
func cleanRightsCorpus() map[string]string {
	files := rightsCorpus()
	text := files[WikiRights]
	text = strings.Replace(text, "    firma:\n", "    firma:\n        owner: AB\n", 1)
	text = strings.Replace(text, "    MN: {id: \"199\"}\n", "", 1)
	text = strings.Replace(text, "only: [AB, KL, MN]", "only: [AB, KL]", 1)
	files[WikiRights] = text
	// The directory .git of a repository is no part of either side.
	files["company/.git/HEAD"] = "ref: refs/heads/main\n"
	return files
}

// TestWikiCompare: the comparison of an import with its source (T-190) finds no difference after a clean import, with
// its archived and private spaces, its store, web tools and rights, and names every kind of difference: a page, a file
// of the repository, of the store, an earlier version, a web tool, the list of the store, a space, its state, a person,
// an owner and what a person may do on a place.
func TestWikiCompare(t *testing.T) {
	database := open(t)
	_, person := peopleIn(t, database)
	source := cleanRightsCorpus()
	// Derived text the import leaves out is no difference either (B-22: one rule for both).
	source["store:company/.text/dateien/manual.pdf.txt"] = "derived text"
	importWikiWith(t, database, source, person)
	here, _ := exportWiki(t, database)
	clean, err := CompareWiki(mapFS(source), mapFS(here), WikiOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(clean.Differences) > 0 {
		t.Fatalf("a clean import differs:\n%s", strings.Join(clean.Differences, "\n"))
	}
	counts := map[string]map[string]int{}
	for _, s := range clean.Spaces {
		if !maps.Equal(s.Source, s.Here) {
			t.Errorf("space %s: %v in the source, %v here", s.Dir, s.Source, s.Here)
		}
		counts[s.Dir] = s.Here
	}
	want := map[string]map[string]int{
		"company": {ComparePages: 6, CompareRepo: 3, CompareStore: 5, CompareArchive: 7, CompareTools: 4, CompareMetaList: 1},
		"dept-xy": {ComparePages: 2}, "ich-ab": {ComparePages: 1}, "team": {ComparePages: 9},
	}
	for dir, w := range want {
		if !maps.Equal(counts[dir], w) {
			t.Errorf("space %s: counts %v, want %v", dir, counts[dir], w)
		}
	}
	if clean.Persons != 7 || clean.Places < 30 || clean.Checks != clean.Persons*clean.Places {
		t.Errorf("rights compared: %d persons, %d places, %d checks", clean.Persons, clean.Places, clean.Checks)
	}
	for _, c := range []struct {
		name   string
		change func(src, got map[string]string)
		want   []string
	}{
		{"a page that differs", func(_, got map[string]string) { got["company/start.md"] += "more\n" },
			[]string{"spaces/company/repo/start.md: differs, "}},
		{"a page missing here", func(_, got map[string]string) { delete(got, "team/Wiki/notes.md") },
			[]string{"spaces/team/repo/Wiki/notes.md: missing here"}},
		{"a page only here", func(_, got map[string]string) { got["team/Wiki/extra.md"] = "# Extra\n" },
			[]string{"spaces/team/repo/Wiki/extra.md: only here"}},
		{"a file of the repository", func(_, got map[string]string) { got["company/.gitignore"] = "*.bak\n" },
			[]string{"spaces/company/repo/.gitignore: differs"}},
		{"a file of the store", func(_, got map[string]string) { got["store:company/dateien/lid.png"] = "not the picture" },
			[]string{"spaces/company/store/dateien/lid.png: differs"}},
		{"an earlier version", func(_, got map[string]string) {
			delete(got, "store:company/.archiv/dateien/20261201-120000-manual.pdf")
		}, []string{"spaces/company/store/.archiv/dateien/20261201-120000-manual.pdf: missing here"}},
		{"a web tool", func(_, got map[string]string) { got["store:company/tools/rechner/index.html"] = "<!doctype html>" },
			[]string{"spaces/company/store/tools/rechner/index.html: differs"}},
		{"the list of the store", func(_, got map[string]string) { got["store:company/meta.json"] += " " },
			[]string{"spaces/company/store/meta.json: differs"}},
		{"the state of a space", func(_, got map[string]string) {
			got[WikiManifest] = strings.Replace(got[WikiManifest], "      archived: \"2026-10-01\"\n", "", 1)
		}, []string{"space dept-xy: is ref \"abt:XY\", title \"Department: XY\", archived 2026-10-01 in the source and ref \"abt:XY\", title \"Department: XY\" here"}},
		{"a space missing here", func(_, got map[string]string) {
			for name := range got {
				if strings.HasPrefix(name, "team/") {
					delete(got, name)
				}
			}
			got[WikiManifest] = strings.Replace(got[WikiManifest], "    - dir: team\n      ref: team\n      title: Team\n      tab: Teams\n", "", 1)
		}, []string{"space team: missing here", "spaces/team/repo/log.md: missing here"}},
		{"a person locked", func(_, got map[string]string) {
			got[WikiRights] = strings.Replace(got[WikiRights], "        locked: true\n", "", 1)
		}, []string{"rights: person OP is locked in the source and not locked here"}},
		{"the owner of a space", func(src, _ map[string]string) {
			src[WikiRights] = strings.Replace(src[WikiRights], "        owner: CD\n", "        owner: EF\n", 1)
		}, []string{`rights: space dept-xy (abt:XY) is owned by "EF" in the source and by "CD" here`,
			"rights: EF in space dept-xy (abt:XY) on the space, Wiki, Wiki/plan.md and 4 more: owner in the source, nothing here"}},
		{"what a person may do", func(src, _ map[string]string) {
			src[WikiRights] = strings.Replace(src[WikiRights], "{path: Wiki/bom.md, write: [IJ], readonly: [EF]}", "{path: Wiki/bom.md, write: [IJ, EF]}", 1)
		}, []string{"rights: EF in space team on Wiki/bom.md: comment+create+delete+read+write in the source, comment+read here"}},
		{"everyone", func(_, got map[string]string) {
			got[WikiRights] = strings.Replace(got[WikiRights], "everyone: write", "everyone: read", 1)
		}, []string{"rights: GH in space company (firma) on the space, "}},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, got := maps.Clone(source), maps.Clone(here)
			c.change(src, got)
			cmp, err := CompareWiki(mapFS(src), mapFS(got), WikiOptions{})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range c.want {
				if !slices.ContainsFunc(cmp.Differences, func(d string) bool { return strings.HasPrefix(d, w) }) {
					t.Errorf("no difference %q in\n%s", w, strings.Join(cmp.Differences, "\n"))
				}
			}
		})
	}
}

// TestWikiHere: the spaces of a wiki here are found by the name others link them by; other records name none.
func TestWikiHere(t *testing.T) {
	area, _ := json.Marshal(wikiSource{Area: &areaSource{Ref: "team", Dir: "team"}})
	single, _ := json.Marshal(wikiSource{Area: &areaSource{Single: true}})
	page, _ := json.Marshal(wikiSource{Path: "Wiki/x.md"})
	got := WikiHere(map[string][]byte{"c1": area, "c2": single, "c3": page, "c4": []byte("{bad")})
	if !maps.Equal(got, map[string]string{"team": "c1"}) {
		t.Errorf("here %v", got)
	}
}
