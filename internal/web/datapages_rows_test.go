// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestDataPageRows: a data table in a page shows its first 1000 rows, as many as a team wiki shows (T-189), and says how
// many pass in all.
func TestDataPageRows(t *testing.T) {
	s := withSheets(t)
	s.send(http.MethodGet, "/api/state", "", plain)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	files := s.root(nil, "tenant")
	var csv strings.Builder
	csv.WriteString("Name\n")
	for i := range 1002 {
		fmt.Fprintf(&csv, "row%d\n", i)
	}
	many := decode[finished](t, s.put(nil, `"parent":"`+files.ID+`"`, "many.csv", []byte(csv.String()), 1<<20)).ID
	page := dataPage(t, s, team.ID, "Many", "```data\nsource: underdoc:"+many+"\n```")
	table := decode[apiDocument](t, s.get("/api/doc/"+page)).Blocks[0].HTML
	if !strings.Contains(table, "<td>row999</td>") || strings.Contains(table, "<td>row1000</td>") || !strings.Contains(table, "1002 rows") {
		t.Errorf("the table of 1002 rows shows %d of them:\n%.400s", strings.Count(table, "<td>"), table)
	}
}
