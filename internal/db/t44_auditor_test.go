// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// auditRoles are the details of the entries "audit role" of an account, oldest first.
func auditRoles(t *testing.T, db *DB, ctx context.Context, who string) []string {
	t.Helper()
	rows, err := db.pool.Query(ctx, "SELECT detail FROM audit_log WHERE action = $1 AND actor = $2 ORDER BY id", LogAuditRole, who)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// The role of the auditor comes from the gate (ADR-35) and is logged when a sign-in in a session sees it come or go
// (T-44): an administrator who gives it to themselves in the gate shows in the audit. A request of an agent changes
// nothing of it, and a service account holds none.
func TestTheAuditRoleIsLoggedWhenItComesAndGoes(t *testing.T) {
	db, ctx := setup(t)
	bind := func(u account.User) Account {
		t.Helper()
		a, err := db.BindGate(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	want := func(who string, held bool, details ...string) {
		t.Helper()
		a, err := db.AccountByID(ctx, who)
		if err != nil {
			t.Fatal(err)
		}
		if a.GateAuditor != held {
			t.Errorf("%s holds the role of the auditor: %v, want %v", who, a.GateAuditor, held)
		}
		if got := auditRoles(t, db, ctx, who); !slices.Equal(got, details) {
			t.Errorf("the entries of %s: %q, want %q", who, got, details)
		}
	}
	vera := account.User{RemoteID: "4401", Login: "vera", Name: "Vera", Kind: account.KindPerson, AuthKind: account.AuthSession, Auditor: true}
	a := bind(vera)
	want(a.ID, true, "given by the gate")
	bind(vera)
	want(a.ID, true, "given by the gate")
	// A request of an agent of vera says nothing of the role: it stays.
	agent := vera
	agent.AuthKind, agent.Auditor = account.AuthAPIKey, false
	bind(agent)
	want(a.ID, true, "given by the gate")
	vera.Auditor = false
	bind(vera)
	want(a.ID, false, "given by the gate", "taken by the gate")
	// A new account through an agent does not become an auditor: only a sign-in in a session does.
	walt := account.User{RemoteID: "4402", Login: "walt", Name: "Walt", Kind: account.KindPerson, AuthKind: account.AuthAPIKey, Auditor: true}
	w := bind(walt)
	want(w.ID, false)
	walt.AuthKind = account.AuthSession
	bind(walt)
	want(w.ID, true, "given by the gate")
	// An auditor turned into a service account loses the role, at any request; a service account is none.
	walt.Kind, walt.AuthKind = account.KindService, account.AuthAPIKey
	bind(walt)
	want(w.ID, false, "given by the gate", "taken by the gate")
	robot := account.User{RemoteID: "4403", Login: "robot", Name: "Robot", Kind: account.KindService, AuthKind: account.AuthSession, Auditor: true}
	r := bind(robot)
	want(r.ID, false)
}

// Two sign-ins of one account at the same moment that both bring the role log it once: the second reads the role
// under the lock of the row, after the first committed (T-44).
func TestTwoSignInsLogTheAuditRoleOnce(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	u := account.User{RemoteID: "4404", Login: "xena", Name: "Xena", Kind: account.KindPerson, AuthKind: account.AuthSession}
	a, err := db.BindGate(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `CREATE CONSTRAINT TRIGGER t85_pause AFTER UPDATE ON accounts DEFERRABLE INITIALLY DEFERRED
		FOR EACH ROW EXECUTE FUNCTION t85_pause()`); err != nil {
		t.Fatal(err)
	}
	u.Auditor = true
	first := pausedRights(t, db, ctx, owner, func() error { _, err := db.BindGate(ctx, u); return err })
	done := make(chan error, 1)
	go func() { _, err := db.BindGate(ctx, u); done <- err }()
	waiting := false
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && !waiting; {
		// A lock of a transaction names no database: the waiting session does.
		if err := db.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_stat_activity s ON s.pid = l.pid
			WHERE l.locktype IN ('transactionid', 'tuple') AND NOT l.granted AND s.datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("the second sign-in did not wait for the first")
	}
	if err := first(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the second sign-in did not end")
	}
	if got := auditRoles(t, db, ctx, a.ID); !slices.Equal(got, []string{"given by the gate"}) {
		t.Errorf("two sign-ins log the role: %q", got)
	}
}

// The role is kept only with its entry, in one transaction: a sign-in that fails after writing the entry keeps neither
// (T-44). And a sign-in beside a change of rights, which only marks the account (T-85), logs the role all the same.
func TestTheAuditRoleIsKeptOnlyWithItsEntry(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	u := account.User{RemoteID: "4405", Login: "yara", Name: "Yara", Kind: account.KindPerson, AuthKind: account.AuthSession}
	a, err := db.BindGate(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`CREATE FUNCTION t44_refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF NEW.auditor THEN RAISE EXCEPTION 't44: the sign-in fails at its commit'; END IF; RETURN NULL; END $$`,
		`CREATE CONSTRAINT TRIGGER t44_refuse AFTER UPDATE ON accounts DEFERRABLE INITIALLY DEFERRED
			FOR EACH ROW EXECUTE FUNCTION t44_refuse()`,
	} {
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	u.Auditor = true
	if _, err := db.BindGate(ctx, u); err == nil {
		t.Fatal("the sign-in went through its failing commit")
	}
	if got := auditRoles(t, db, ctx, a.ID); len(got) != 0 {
		t.Errorf("a sign-in that failed left its entry: %q", got)
	}
	if b, err := db.AccountByID(ctx, a.ID); err != nil || b.GateAuditor {
		t.Errorf("a sign-in that failed left the role: %+v %v", b, err)
	}
	if _, err := owner.Exec(ctx, "DROP TRIGGER t44_refuse ON accounts"); err != nil {
		t.Fatal(err)
	}
	// Beside a change of rights the sign-in only marks the account; the role and its entry go in with the mark.
	sales, err := db.groupNamedForTest(ctx, "Sales")
	if err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, anna, "Space yara", "")
	if err != nil {
		t.Fatal(err)
	}
	release := pausedRights(t, db, ctx, owner, func() error {
		return db.SetEntries(ctx, space.ID, admin, ToGroup, sales, entries(ActRead, Allow), true)
	})
	u.Groups = []string{"Sales"}
	if _, err := db.BindGate(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if !unsettled(t, db, ctx, a.ID) {
		t.Fatal("the sign-in beside the change left no mark")
	}
	if got := auditRoles(t, db, ctx, a.ID); !slices.Equal(got, []string{"given by the gate"}) {
		t.Errorf("the marked sign-in logs the role: %q", got)
	}
}

// An auditor reads the whole log as an administrator does, and their reading of the log of others is logged the same
// way, by person only with a reason (T-44). A delegated administrator, a group admin and a plain person read what
// they did and what happened to what they manage; an auditor reads nothing of another tenant.
func TestAnAuditorReadsTheWholeLog(t *testing.T) {
	db, ctx := setup(t)
	space, err := db.CreateCollection(ctx, bob, "Bob's space", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, anna.ID, LogGrant, "", "something of anna"); err != nil {
		t.Fatal(err)
	}
	auditor := Actor{ID: carl.ID, Auditor: true}
	// Under the pseudonym of anna (T-133).
	ofAnna := pseudonymOf(t, db, ctx, anna.ID)
	all, err := db.LogEntries(ctx, auditor, LogFilter{})
	if err != nil || !slices.ContainsFunc(all, func(e Entry) bool { return e.Actor == ofAnna && e.Masked && e.Action == LogGrant }) {
		t.Fatalf("the auditor reads what anna did: %+v %v", all, err)
	}
	if got := logReads(t, db, ctx, carl.ID); !slices.Equal(got, []string{"all"}) {
		t.Errorf("the reading of the auditor: %q", got)
	}
	if _, err := db.LogEntries(ctx, auditor, LogFilter{Actor: anna.ID}); !errors.Is(err, ErrLogReason) {
		t.Errorf("the auditor reads the log of anna without a reason: %v", err)
	}
	if _, err := db.LogEntries(ctx, auditor, LogFilter{Actor: anna.ID, Reason: "a complaint, case 7"}); err != nil {
		t.Fatal(err)
	}
	// Bob manages his space; as a group admin, a delegated administrator or a person he reads nothing of anna's.
	for name, who := range map[string]Actor{"bob, who manages a space": {ID: bob.ID}, "bob as a delegated administrator": {ID: bob.ID, Delegate: true}} {
		got, err := db.LogEntries(ctx, who, LogFilter{})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got {
			if e.Actor != bob.ID && e.Object != space.ID {
				t.Errorf("%s reads an entry of another: %+v", name, e)
			}
		}
	}
	if got := logReads(t, db, ctx, bob.ID); len(got) != 0 {
		t.Errorf("bob's reading of his own is logged: %q", got)
	}
	// Another tenant: the auditor of main reads nothing of it, its own auditor reads its log.
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	if err := db.Log(acme, "acme-1", LogGrant, "", "something of acme"); err != nil {
		t.Fatal(err)
	}
	again, err := db.LogEntries(ctx, auditor, LogFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range again {
		if e.Detail == "something of acme" {
			t.Errorf("the auditor of main reads an entry of acme: %+v", e)
		}
	}
	theirs, err := db.LogEntries(acme, Actor{ID: "acme-2", Auditor: true}, LogFilter{})
	ofAcme1 := pseudonymOf(t, db, acme, "acme-1")
	if err != nil || !slices.ContainsFunc(theirs, func(e Entry) bool { return e.Actor == ofAcme1 }) || slices.ContainsFunc(theirs, func(e Entry) bool { return e.Actor == ofAnna }) {
		t.Errorf("the auditor of acme reads the log of acme alone: %+v %v", theirs, err)
	}
}
