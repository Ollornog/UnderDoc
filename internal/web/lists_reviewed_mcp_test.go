// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestEveryChangeOfAListInAReviewedPlaceIsRefused (review round 10, T-153): every kind of change_list in a reviewed
// place is refused with no proposal, not only add_rows; the list stays byte for byte.
func TestEveryChangeOfAListInAReviewedPlaceIsRefused(t *testing.T) {
	s, _ := dbSite(t, Options{Modules: listsOn(t)})
	anna := newClientWith(t, s, gateHeaders)
	newClientWith(t, s, listCaller("1002", "bob", "session")).get("/api/state")
	team := anna.sharedCollection(`{"title":"Team"}`)
	id := decode[apiNode](t, anna.post("/api/objects", `{"kind":"list","title":"Orders","parent":"`+team.ID+`"}`)).ID
	field := decode[listFieldT](t, anna.post("/api/lists/"+id+"/fields", `{"name":"Item","type":"select","choices":["a","b"]}`))
	row := decode[apiListRow](t, anna.post("/api/lists/"+id+"/rows", `{"values":{"`+field.ID+`":"a"}}`))
	session := mcpSession(t, s.http, annasAgent)
	if got, failed := call(t, session, "read_list", map[string]any{"list": "underdoc:" + id}); failed {
		t.Fatalf("read_list: %s", got)
	}
	if got := anna.do(http.MethodPut, "/api/objects/"+team.ID+"/reviewed", "application/json", `{"reviewed":true}`); got.Code != http.StatusNoContent {
		t.Fatalf("reviewed: %d %s", got.Code, got.Body.String())
	}
	before := anna.get("/api/lists/" + id).Body.String()
	for name, args := range map[string]map[string]any{
		"add_fields":    {"list": id, "add_fields": []any{map[string]any{"name": "Count", "type": "number"}}},
		"change_fields": {"list": id, "change_fields": []any{map[string]any{"field": field.ID, "name": "Renamed", "choices": []any{"a", "b", "c"}}}},
		"change_rows":   {"list": id, "change_rows": []any{map[string]any{"row": row.ID, "version": 1, "values": map[string]any{field.ID: "b"}}}},
		"take a value":  {"list": id, "change_rows": []any{map[string]any{"row": row.ID, "version": 1, "values": map[string]any{field.ID: nil}}}},
	} {
		got, failed := call(t, session, "change_list", args)
		if !failed || !strings.Contains(got, "reviewed") || strings.Contains(got, "Saved") {
			t.Errorf("%s in a reviewed place: %v %s", name, failed, got)
		}
	}
	if after := anna.get("/api/lists/" + id).Body.String(); after != before {
		t.Errorf("the list changed in a reviewed place:\n%s\n→\n%s", before, after)
	}
}
