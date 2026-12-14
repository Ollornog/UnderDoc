// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"testing"
)

// T-51, T-67: the rights dialog offers to give the old versions along only to whoever UnderDoc takes the wish from: its
// owner and whoever manages it, who see the whole history of the object. An administrator who manages the rights of an
// object they do not manage may change them, but not give its history along, before or after anyone else reads it.
func TestTheHistoryIsOfferedToWhoCanGiveIt(t *testing.T) {
	s := withDatabase(t)
	s.getWith("/api/state", bobSpaces)
	s.getWith("/api/state", carlOf)
	space := decode[apiNode](t, s.send(http.MethodPost, "/api/collections", `{"title":"Bob's"}`, bobSpaces))
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Offer","parent":"`+space.ID+`"}`, bobSpaces))
	rights := func(who map[string]string) apiRights {
		t.Helper()
		return decode[apiRights](t, s.send(http.MethodGet, "/api/objects/"+page.ID+"/rights", "", who))
	}
	if r := rights(sameSite); !r.Manage || r.History {
		t.Errorf("nobody else reads it yet: the administrator, who does not manage the page, manages %v and is offered the history %v", r.Manage, r.History)
	}
	if got := s.send(http.MethodPut, "/api/objects/"+page.ID+"/grants", `{"kind":"person","who":"1003","role":"read"}`, bobSpaces).Code; got != http.StatusNoContent {
		t.Fatalf("grant = %d", got)
	}
	if r := rights(sameSite); !r.Manage || r.History {
		t.Errorf("widened: the administrator, who does not manage the page, manages %v and is offered the history %v", r.Manage, r.History)
	}
	if r := rights(bobSpaces); !r.Manage || !r.History {
		t.Errorf("widened: the owner manages %v, may give the history %v", r.Manage, r.History)
	}
	if r := rights(carlOf); r.Manage || r.History {
		t.Errorf("a reader manages %v, is offered the history %v", r.Manage, r.History)
	}
}
