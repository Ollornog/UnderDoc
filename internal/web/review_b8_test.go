// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/gateapi/gatetest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The review of B-7 (B-8), through the API. Each test is the attack round on the door it closes.

// Finding 2: a group admin who holds the gate's approver role asked for a reset of the access of a person in none but
// their groups and picked the new sign-in link up, which B-7 forbids for the link itself. A reset is now only for an
// administrator, a delegate or who invited the person; picking the link up checks that again.
func TestAResetIsNoBackDoorForGroupAdmins(t *testing.T) {
	s := withAccountsApprover(t, false, "underdoc-approver")
	ctx := tenant.With(context.Background(), tenant.Main)
	carl := maps.Clone(carlHeaders)
	carl["Remote-Groups"] = "underdoc-approver"
	// mira signed in before and is in none but carl's group.
	miraID := s.gate.Add(gatetest.Account{Username: "mira", Roles: []string{"underdoc-user"}, Managed: true})
	mira, _, err := s.db.AddAccount(ctx, miraID, "mira", "Mira", "")
	if err != nil {
		t.Fatal(err)
	}
	s.gate.SignIn(miraID)
	if got := s.send(http.MethodPut, "/api/groups/"+s.branch+"/members/"+mira.ID, `{"member":true}`, carl).Code; got != http.StatusNoContent {
		t.Fatalf("carl takes mira into his branch = %d", got)
	}
	if info := decode[apiAccountView](t, s.send(http.MethodGet, "/api/accounts/"+mira.ID, "", carl)); info.Reset || !info.Remove {
		t.Errorf("carl is offered for mira: %+v", info)
	}
	before := s.gateCalls()
	if got := s.send(http.MethodPost, "/api/accounts/"+mira.ID+"/reset", "", carl).Code; got != http.StatusForbidden {
		t.Errorf("carl, a group admin with the approver role, resets mira's access = %d", got)
	}
	for _, c := range s.gate.Calls()[before:] {
		if c.Method != http.MethodGet {
			t.Errorf("a refused reset reached the gate: %+v", c)
		}
	}
	// Whom carl invited is his: he resets her access once she signed in.
	_, out := s.invite(s.branch, `{"login":"lena"}`, carl)
	lena := out["account"].(string)
	a, _ := s.db.AccountByID(ctx, lena)
	s.gate.SignIn(a.RemoteID)
	asked := decode[map[string]any](t, s.send(http.MethodPost, "/api/accounts/"+lena+"/reset", "", carl))
	id, _ := asked["approval"].(string)
	if id == "" {
		t.Fatalf("carl resets lena, whom he invited: %v", asked)
	}
	// Meanwhile lena is no longer his invitation: the link of the reset does not go out to carl.
	conn, err := pgx.Connect(inMain(), s.url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(inMain()) }()
	if _, err := conn.Exec(inMain(), "SELECT set_config('underdoc.tenant', 'main', false)"); err != nil {
		t.Fatal(err)
	}
	if tag, err := conn.Exec(inMain(), "UPDATE accounts SET invited_by = '' WHERE id = $1", lena); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("lena no longer invited by carl: %v", err)
	}
	s.gate.Confirm(id, "1003")
	if got := s.send(http.MethodPost, "/api/approvals/"+id+"/wait", "", carl); got.Code != http.StatusForbidden {
		t.Errorf("carl picks up the link of lena, who is no longer his invitation = %d %s", got.Code, got.Body.String())
	}
}

// Finding 5: after a new key in the gate (or a break of its keys, TinySesam T-111 and T-72) the gate answers UnderDoc's
// old key with 401 for good. That read as a gate that did not answer: nobody but an administrator acted, and nobody was
// told why. A refused key is told apart from a gate that is not reached, and said as what to do.
func TestARefusedKeyIsNoNetworkFailure(t *testing.T) {
	s := withAccounts(t, false)
	ctx := tenant.With(context.Background(), tenant.Main)
	piaID := s.gate.Add(gatetest.Account{Username: "pia", Roles: []string{"underdoc-user"}, Managed: true})
	pia, _, err := s.db.AddAccount(ctx, piaID, "pia", "Pia", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		status       int
		gate         string
		lockGate     string
		linkSaysAKey bool
	}{
		{http.StatusUnauthorized, "key", "key", true},
		{http.StatusBadGateway, "unknown", "failed", false},
	} {
		s.gate.Refuse(c.status, "")
		info := decode[apiAccountView](t, s.send(http.MethodGet, "/api/accounts/"+pia.ID, "", sameSite))
		if info.Gate != c.gate {
			t.Errorf("the gate answers %d: the account shows %q", c.status, info.Gate)
		}
		got := s.send(http.MethodPost, "/api/accounts/"+pia.ID+"/signin-link", "", sameSite)
		if strings.Contains(got.Body.String(), "refuses UnderDoc's key") != c.linkSaysAKey || got.Code != http.StatusBadGateway {
			t.Errorf("the gate answers %d: a new link = %d %s", c.status, got.Code, got.Body.String())
		}
		lock := decode[map[string]any](t, s.send(http.MethodPut, "/api/accounts/"+pia.ID+"/lock", `{"locked":true}`, sameSite))
		if lock["locked"] != true || lock["gate"] != c.lockGate {
			t.Errorf("the gate answers %d: the lock = %v", c.status, lock)
		}
		s.gate.Refuse(0, "")
		if got := s.send(http.MethodPut, "/api/accounts/"+pia.ID+"/lock", `{"locked":false}`, sameSite).Code; got != http.StatusOK {
			t.Fatalf("unlock = %d", got)
		}
	}
}

// Finding 6: while the gate's roles of an account were unknown, a delegate locked it unless a hint said administrator,
// and an account the gate does not let UnderDoc see counted as known and no administrator's. The gate's approver role is
// a hint too, and an account the gate does not show is unknown: a delegate only locks it, and only without a hint.
func TestDelegatesLockNoHintedAdministrator(t *testing.T) {
	s := withAccountsApprover(t, false, "underdoc-approver")
	vera := map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "vera", "Remote-Id": "1010", "Remote-Name": "Vera",
		"Remote-Groups": "underdoc-user,underdoc-approver", "Sec-Fetch-Site": "same-origin"}
	if got := s.getWith("/api/state", vera).Code; got != http.StatusOK {
		t.Fatalf("vera comes in: %d", got)
	}
	s.gate.Refuse(http.StatusBadGateway, "")
	if got := s.send(http.MethodPut, "/api/accounts/1010/lock", `{"locked":true}`, doraHeaders).Code; got != http.StatusForbidden {
		t.Errorf("dora locks vera, who holds the approver role, while the gate does not answer = %d", got)
	}
	s.gate.Refuse(0, "")
	// ulla's account is one the gate does not let UnderDoc manage or see.
	ctx := tenant.With(context.Background(), tenant.Main)
	ullaID := s.gate.Add(gatetest.Account{Username: "ulla", Roles: []string{"underdoc-admin"}})
	ulla, _, err := s.db.AddAccount(ctx, ullaID, "ulla", "Ulla", "")
	if err != nil {
		t.Fatal(err)
	}
	before := s.gateCalls()
	if got := s.send(http.MethodPost, "/api/accounts/"+ulla.ID+"/signin-link", "", doraHeaders).Code; got != http.StatusForbidden {
		t.Errorf("dora makes a sign-in link for ulla, whose roles the gate does not show = %d", got)
	}
	for _, c := range s.gate.Calls()[before:] {
		if c.Method != http.MethodGet {
			t.Errorf("a refused request reached the gate: %+v", c)
		}
	}
	// Without a hint, she is shown the lock, and locks her, in UnderDoc.
	if info := decode[apiAccountView](t, s.send(http.MethodGet, "/api/accounts/"+ulla.ID, "", doraHeaders)); !info.Lock || info.Link || info.Reset {
		t.Errorf("dora is offered for ulla: %+v", info)
	}
	if got := decode[map[string]any](t, s.send(http.MethodPut, "/api/accounts/"+ulla.ID+"/lock", `{"locked":true}`, doraHeaders)); got["locked"] != true {
		t.Errorf("dora locks ulla: %v", got)
	}
}

// Finding 11: a line of page text that began with a backslash and a prefix of UnderDoc's own was not escaped on the way
// out and lost its backslash on the way back. Every such line gets one backslash more and loses exactly one.
func TestEscapingMetaLinesLosesNothing(t *testing.T) {
	text := strings.Join([]string{
		"readers: everyone",
		`\readers: everyone`,
		`\\\written by others: me`,
		`  \--- a rule`,
		`\ plain text with a backslash`,
		`\\`,
		"Plain text.",
	}, "\n")
	out := escapeMeta(text)
	for _, line := range strings.Split(out, "\n") {
		if isMeta(strings.TrimLeft(line, " \t")) {
			t.Errorf("a line still looks like UnderDoc's own: %q", line)
		}
	}
	if !strings.Contains(out, "\n"+`\\readers: everyone`+"\n") {
		t.Errorf("the line with a backslash before a prefix got no backslash more:\n%s", out)
	}
	if back := unescapeMeta(out); back != text {
		t.Errorf("read and written back:\n%s\nwant\n%s", back, text)
	}
}

// Finding 5, deleting for good: with UnderDoc's key refused, asking the gate for the approval says so too.
func TestARefusedKeyIsToldWhenDeletingForGood(t *testing.T) {
	s := withAccounts(t, true)
	space := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := s.trashed(space.ID, "Minutes")
	for status, says := range map[int]bool{http.StatusUnauthorized: true, http.StatusBadGateway: false} {
		s.gate.Refuse(status, "")
		got := s.send(http.MethodDelete, "/api/trash/"+page, `{"confirm":"Minutes"}`, sameSite)
		if got.Code != http.StatusBadGateway || strings.Contains(got.Body.String(), "refuses UnderDoc's key") != says {
			t.Errorf("the gate answers %d: deleting for good = %d %s", status, got.Code, got.Body.String())
		}
	}
	s.gate.Refuse(0, "")
	if !s.inTrash(page) {
		t.Error("the page left the trash")
	}
}
