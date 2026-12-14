// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/gateapi"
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
	// A reset asked before (when an inviter still reset) gives carl nothing: picking the link up checks again that he
	// may reset, and a group admin never does (B-8, review by the team server).
	_, out := s.invite(s.branch, `{"login":"lena"}`, carl)
	lena := out["account"].(string)
	a, _ := s.db.AccountByID(ctx, lena)
	s.gate.SignIn(a.RemoteID)
	client, err := gateapi.New(gateapi.Config{URL: s.gate.URL, KeyFile: s.gate.KeyFile()})
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{"account": a.RemoteID}
	asked, err := client.Ask(ctx, gateapi.Ask{Type: gateapi.ResetAccess, Subject: "1003", Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	carlsAccount, err := s.db.AccountByRemoteID(ctx, "1003")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.PutApproval(ctx, db.PendingApproval{ID: asked.ID, Account: carlsAccount.ID, Kind: db.ApprovalReset, Object: lena, Fields: fields}); err != nil {
		t.Fatal(err)
	}
	s.gate.Confirm(asked.ID, "1003")
	if got := s.send(http.MethodPost, "/api/approvals/"+asked.ID+"/wait", "", carl); got.Code != http.StatusForbidden {
		t.Errorf("carl picks up the link of a reset of lena, whom he invited = %d %s", got.Code, got.Body.String())
	}
}

// Finding M2 of the team server: who invited a person stayed their manager for good, and since B-8 could reset their
// access: a reset ends in a sign-in link, with which they sign in as the person, also after others gave the person
// rights. Now the inviter never resets; they give a new link only before the person signed in for the first time, and
// only while the person belongs nowhere but in the inviter's groups.
func TestAnInviterGivesALinkOnlyBeforeTheFirstSignIn(t *testing.T) {
	s := withAccountsApprover(t, false, "underdoc-approver")
	ctx := tenant.With(context.Background(), tenant.Main)
	carl := maps.Clone(carlHeaders)
	carl["Remote-Groups"] = "underdoc-approver"
	_, out := s.invite(s.branch, `{"login":"lena"}`, carl)
	lena := out["account"].(string)
	a, _ := s.db.AccountByID(ctx, lena)
	// Before her first sign-in: carl gives lena a new link.
	if info := decode[apiAccountView](t, s.send(http.MethodGet, "/api/accounts/"+lena, "", carl)); !info.Link || info.Reset {
		t.Errorf("before lena signed in, carl is offered: %+v", info)
	}
	if got := s.send(http.MethodPost, "/api/accounts/"+lena+"/signin-link", "", carl); got.Code != http.StatusOK {
		t.Errorf("carl gives lena, whom he invited, a new link before she signed in = %d %s", got.Code, got.Body.String())
	}
	// After it: neither a link nor a reset, and neither reaches the gate.
	s.gate.SignIn(a.RemoteID)
	if info := decode[apiAccountView](t, s.send(http.MethodGet, "/api/accounts/"+lena, "", carl)); info.Link || info.Reset {
		t.Errorf("after lena signed in, carl is offered: %+v", info)
	}
	before := s.gateCalls()
	if got := s.send(http.MethodPost, "/api/accounts/"+lena+"/signin-link", "", carl); got.Code != http.StatusForbidden {
		t.Errorf("carl gives lena a new link after she signed in = %d %s", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPost, "/api/accounts/"+lena+"/reset", "", carl); got.Code != http.StatusForbidden {
		t.Errorf("carl resets lena's access after she signed in = %d %s", got.Code, got.Body.String())
	}
	for _, c := range s.gate.Calls()[before:] {
		if c.Method != http.MethodGet {
			t.Errorf("a refused link or reset reached the gate: %+v", c)
		}
	}

	// mia, invited too, has not signed in; once someone else gives her an entry of her own, carl no longer manages her.
	_, out = s.invite(s.branch, `{"login":"mia"}`, carl)
	mia := out["account"].(string)
	anna, err := s.db.AccountByRemoteID(ctx, "1007")
	if err != nil {
		t.Fatal(err)
	}
	space, _ := s.db.CreateCollection(ctx, anna.User, "Plans", "")
	page, err := s.db.CreatePage(ctx, anna.User, "Plan", space.ID)
	if err == nil {
		err = s.db.SetGrant(ctx, page.ID, db.Actor{ID: anna.ID, Admin: true}, db.ToPerson, mia, db.RoleRead)
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := s.send(http.MethodPost, "/api/accounts/"+mia+"/signin-link", "", carl); got.Code != http.StatusForbidden {
		t.Errorf("carl gives mia, who holds an entry someone else gave her, a new link = %d %s", got.Code, got.Body.String())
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

// Finding N6 of the team server: a move the database refused in a deadlock answered 500. It is 409, "try again".
func TestATryAgainIsAConflict(t *testing.T) {
	h := &handler{log: slog.New(slog.DiscardHandler)}
	rec := httptest.NewRecorder()
	if !h.failed(rec, fmt.Errorf("move: %w", db.ErrTryAgain), "move") || rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "try again") {
		t.Errorf("a move that gave way = %d %s", rec.Code, rec.Body.String())
	}
}
