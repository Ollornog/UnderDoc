// SPDX-License-Identifier: MIT

package transfer

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The pages of the people of a wiki (T-200, ADR-48, docs/export.md#people-and-their-cases): each person page lists the
// cases that name the person's short name or link the page. UnderDoc decides that whenever the page shows, so a case
// written later counts too (db.TakesPart); the import only marks the person pages, as the manifest says where they lie,
// how a short name reads and where the cases are.

// WikiParticipants are the person pages of a wiki: the pages directly in Folder, not its overview, each with the short
// name of its file name in upper case, where it matches Code (a regular expression; any short name of letters and
// digits where none). Cases is the folder of the cases, relative to the root of the space, and Depth how many levels
// below it a case lies: 2 for Wiki/cases/<year>/<case>.md, which also counts the overview of a large case in a folder
// of its own and not the pages below it.
type WikiParticipants struct {
	Folder string `yaml:"folder"`
	Code   string `yaml:"code,omitempty"`
	Cases  string `yaml:"cases"`
	Depth  int    `yaml:"depth"`
}

// checkParticipants checks the person pages of a manifest: a folder, a pattern that reads, a folder of cases and a
// depth UnderDoc keeps.
func checkParticipants(all []WikiParticipants) error {
	for _, p := range all {
		bad := func(why string) error { return fmt.Errorf("%s: participants: %q %s", WikiManifest, p.Folder, why) }
		if strings.Trim(p.Folder, "/") == "" || strings.Trim(p.Cases, "/") == "" {
			return bad("needs a folder of person pages and a folder of cases")
		}
		if p.Depth < 1 || p.Depth > db.MaxCaseDepth {
			return bad(fmt.Sprintf("needs a depth of the cases from 1 to %d", db.MaxCaseDepth))
		}
		if _, err := regexp.Compile(p.Code); err != nil {
			return bad("has a pattern of the short name that does not read: " + p.Code)
		}
	}
	return nil
}

// participation marks a person page with its short name and the folder of its cases, once every page has its key; a
// folder of cases the space does not have, or a file name that is no short name, is named in the warnings.
func (r *wikiReader) participation(p *wikiPage) {
	for _, w := range r.participants {
		dir, base := path.Split(p.path)
		if !strings.EqualFold(strings.Trim(dir, "/"), strings.Trim(w.Folder, "/")) || strings.EqualFold(base, wikiOverview) ||
			!strings.HasSuffix(strings.ToLower(base), ".md") {
			continue
		}
		code := strings.ToUpper(base[:len(base)-3])
		if w.Code != "" && !regexp.MustCompile(w.Code).MatchString(code) {
			r.warn(p.path, fmt.Sprintf("%q is no short name as the manifest reads one (%s), the page lists no cases", code, w.Code))
			continue
		}
		// The folder itself, not its overview: the cases lie in the folder beside it.
		folder := p.area.nodes[strings.ToLower(strings.Trim(w.Cases, "/"))]
		if folder == nil || folder.Kind != db.KindFolder {
			r.warn(p.path, fmt.Sprintf("the folder of the cases %s is not in the space, the page lists no cases", w.Cases))
			continue
		}
		if _, err := db.CheckFields(db.Fields{Participants: &db.Participation{Code: code, Cases: "x", Depth: w.Depth}}); err != nil {
			r.warn(p.path, fmt.Sprintf("%q is no short name UnderDoc keeps, the page lists no cases", code))
			continue
		}
		// A folder has no key of its own until a person page names it; the import gives it its ID in its place.
		if folder.Key == "" {
			folder.Key = "wiki-cases-" + p.area.meta.Dir + "/" + strings.ToLower(strings.Trim(w.Cases, "/"))
		}
		p.node.Fields.Participants = &db.Participation{Code: code, Cases: folder.Key, Depth: w.Depth}
		return
	}
}
