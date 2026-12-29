// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestTheGatesGroupsHoldAtOnce: what the gate says of a person is written from the next request on, not after the
// minutes the binding is kept (T-39 review): a group the gate gives or takes away, a new name. What a key or an agent
// says of the groups changes nothing, as BindGate writes them from a session alone.
func TestTheGatesGroupsHoldAtOnce(t *testing.T) {
	s := withAccounts(t, false)
	ctx := tenant.With(context.Background(), tenant.Main)
	mira := map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "mira", "Remote-Id": "1030",
		"Remote-Name": "Mira", "Remote-Groups": "ops"}
	groups := func(step string, want ...string) {
		t.Helper()
		a, err := s.db.AccountByID(ctx, "1030")
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		got := slices.Clone(a.Groups)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: the account has the groups %v, want %v", step, got, want)
		}
	}
	come := func(step string, h map[string]string) {
		t.Helper()
		if got := s.getWith("/api/state", h).Code; got != http.StatusOK {
			t.Fatalf("%s: %d", step, got)
		}
	}
	come("first", mira)
	groups("first", "ops")
	come("a group given", merged2(mira, map[string]string{"Remote-Groups": "finance,ops"}))
	groups("a group given", "finance", "ops")
	come("a group taken", merged2(mira, map[string]string{"Remote-Groups": "finance"}))
	groups("a group taken", "finance")
	come("her agent with fewer", merged2(mira, map[string]string{"Remote-Groups": "", "Remote-Auth": "oauth"}))
	groups("her agent with fewer", "finance")
	come("a new name", merged2(mira, map[string]string{"Remote-Groups": "finance", "Remote-Name": "Mira K."}))
	if a, _ := s.db.AccountByID(ctx, "1030"); a.Name != "Mira K." {
		t.Errorf("the new name is %q", a.Name)
	}
	come("all taken", merged2(mira, map[string]string{"Remote-Groups": ""}))
	groups("all taken")
}
