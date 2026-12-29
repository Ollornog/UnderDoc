// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"testing"
)

// T-91: the rights show the choice kept for later readers on the entry of the tenant and on each link, and the setting
// of the tenant beside them; "history": null takes a kept choice back, and a link has its own way to change it.
func TestTheChoiceForLaterReadersThroughTheAPI(t *testing.T) {
	s := withDatabase(t)
	s.getWith("/api/state", bobSpaces)
	s.getWith("/api/state", carlOf)
	space := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Bob's"}`, bobSpaces))
	grants := "/api/objects/" + space.ID + "/grants"
	put := func(body string, who map[string]string) int {
		t.Helper()
		return s.send(http.MethodPut, grants, body, who).Code
	}
	tenantKeeps := func() *bool {
		t.Helper()
		r := decode[apiRights](t, s.send(http.MethodGet, "/api/objects/"+space.ID+"/rights", "", bobSpaces))
		for _, g := range r.Own {
			if g.Kind == "tenant" {
				return g.History
			}
		}
		t.Fatal("no entry for the tenant")
		return nil
	}
	if got := put(`{"kind":"tenant","who":"","role":"read","history":false}`, bobSpaces); got != http.StatusNoContent {
		t.Fatalf("grant with a no = %d", got)
	}
	if h := tenantKeeps(); h == nil || *h {
		t.Fatalf("the entry shows %v after a no", h)
	}
	if got := put(`{"kind":"tenant","who":"","actions":{"read":"allow"}}`, bobSpaces); got != http.StatusNoContent {
		t.Fatalf("grant without a choice = %d", got)
	}
	if h := tenantKeeps(); h == nil || *h {
		t.Errorf("a change without a choice left %v", h)
	}
	if got := put(`{"kind":"tenant","who":"","actions":{"read":"allow"},"history":null}`, bobSpaces); got != http.StatusNoContent {
		t.Fatalf("taking it back = %d", got)
	}
	if h := tenantKeeps(); h != nil {
		t.Errorf("taken back, the entry shows %v", *h)
	}
	if got := put(`{"kind":"tenant","who":"","actions":{"read":"allow"},"history":"yes"}`, bobSpaces); got != http.StatusBadRequest {
		t.Errorf("a history that is no boolean = %d", got)
	}
	if r := decode[apiRights](t, s.send(http.MethodGet, "/api/objects/"+space.ID+"/rights", "", bobSpaces)); r.LaterReaders {
		t.Error("the rights say the tenant gives the history, which it does not by default")
	}
	// Only the entry of the tenant shows a choice: one for a person is never read for later readers.
	if got := put(`{"kind":"person","who":"1003","role":"read","history":false}`, bobSpaces); got != http.StatusNoContent {
		t.Fatalf("grant to carl = %d", got)
	}
	for _, g := range decode[apiRights](t, s.send(http.MethodGet, "/api/objects/"+space.ID+"/rights", "", bobSpaces)).Own {
		if g.Kind == "person" && g.History != nil {
			t.Errorf("the entry of %s shows a choice for later readers", g.Who)
		}
	}
	// A link: its maker, who manages, keeps no and takes it back; a reader changes nothing; an agent neither.
	link := decode[apiLink](t, s.send(http.MethodPost, "/api/objects/"+space.ID+"/links", `{"mode":"comment","history":false}`, bobSpaces))
	keeps := func() *bool {
		t.Helper()
		for _, l := range decode[[]apiLink](t, s.send(http.MethodGet, "/api/links?object="+space.ID, "", bobSpaces)) {
			if l.ID == link.ID {
				return l.History
			}
		}
		t.Fatal("the link is gone")
		return nil
	}
	if h := keeps(); h == nil || *h {
		t.Fatalf("the link shows %v after a no", h)
	}
	path := "/api/links/" + link.ID + "/history"
	agent := map[string]string{"Remote-Auth": "oauth", "Remote-Kind": "user", "Remote-User": "bob", "Remote-Id": "1002", "Remote-Name": "Bob", "Remote-Groups": "underdoc-spaces", "Sec-Fetch-Site": "same-origin"}
	for name, c := range map[string]struct {
		body string
		who  map[string]string
		want int
	}{
		"carl, who only reads": {`{"history":false}`, carlOf, http.StatusForbidden},
		"an agent of bob":      {`{"history":null}`, agent, http.StatusForbidden},
		"no history at all":    {`{}`, bobSpaces, http.StatusBadRequest},
	} {
		if got := s.send(http.MethodPut, path, c.body, c.who).Code; got != c.want {
			t.Errorf("%s = %d, want %d", name, got, c.want)
		}
	}
	if h := keeps(); h == nil || *h {
		t.Fatalf("after the refusals the link shows %v", h)
	}
	if got := s.send(http.MethodPut, path, `{"history":null}`, bobSpaces).Code; got != http.StatusNoContent {
		t.Fatalf("bob takes it back = %d", got)
	}
	if h := keeps(); h != nil {
		t.Errorf("taken back, the link shows %v", *h)
	}
	if got := s.send(http.MethodPut, path, `{"history":true}`, bobSpaces).Code; got != http.StatusNoContent {
		t.Fatalf("bob says yes = %d", got)
	}
	if h := keeps(); h == nil || !*h {
		t.Errorf("after a yes of bob the link shows %v", h)
	}
}
