// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestLogCheck (T-134, M12): underdoc log check names the head of a whole chain as --head takes it and exits 0, names a
// deleted entry, a changed one and a head kept that is gone and exits 1, and refuses a head that is none and a tenant
// that is not there.
func TestLogCheck(t *testing.T) {
	ctx := inMain()
	database, url := database(t)
	for _, action := range []string{db.LogGrant, db.LogOwner, db.LogMember} {
		if err := database.Log(ctx, "u-bob", action, "", "something"); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("UNDERDOC_DATABASE_URL", url)
	code, stdout, errOut := runCommand(t, "log", "check")
	if code != 0 || !strings.Contains(stdout, "3 entries of the class audit, 0 places left by the retention\nhead 3:") {
		t.Fatalf("a whole chain: %d %q %q", code, stdout, errOut)
	}
	// The head named is the one to give to the next check, as it stands.
	head := strings.TrimSpace(stdout[strings.LastIndex(stdout, "head ")+len("head "):])
	if _, err := db.ParseChainHead(head); err != nil {
		t.Fatalf("the head named, %q: %v", head, err)
	}
	if code, stdout, errOut := runCommand(t, "log", "check", "--head", head); code != 0 || !strings.Contains(stdout, "head "+head) {
		t.Errorf("the head just named: %d %q %q", code, stdout, errOut)
	}
	if code, stdout, errOut := runCommand(t, "log", "--head=0:", "check"); code != 0 {
		t.Errorf("the head of a chain without a place, before the first entry: %d %q %q", code, stdout, errOut)
	}
	if code, _, _ := runCommand(t, "log", "walk"); code != 2 {
		t.Errorf("an unknown word = %d", code)
	}
	for _, bad := range [][]string{{"--head", "3"}, {"--head="}, {"--head", "3:abc"}, {"--head"}} {
		if code, _, _ := runCommand(t, append([]string{"log", "check"}, bad...)...); code != 2 {
			t.Errorf("a head that is none, %q = %d", bad, code)
		}
	}
	// A tenant that is not there is no whole chain (N6); an archived one is checked.
	if code, _, errOut := runCommand(t, "log", "--tenant", "mian", "check"); code != 1 || !strings.Contains(errOut, `no tenant "mian"`) {
		t.Errorf("a tenant that is not there: %d %q", code, errOut)
	}
	if _, err := database.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SetTenantState(ctx, "acme", db.TenantArchived); err != nil {
		t.Fatal(err)
	}
	if code, stdout, errOut := runCommand(t, "log", "--tenant", "acme", "check"); code != 0 || !strings.Contains(stdout, "head 0:") {
		t.Errorf("an archived tenant: %d %q %q", code, stdout, errOut)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, sql := range []string{"UPDATE audit_log SET detail = 'nothing' WHERE chain_seq = 1", "DELETE FROM audit_log WHERE chain_seq = 3"} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	code, stdout, errOut = runCommand(t, "log", "check")
	if code != 1 || !strings.Contains(stdout, "broken: the entry at place 1 (id ") || !strings.Contains(stdout, "broken: the entry at place 3 was deleted at the end of the chain") ||
		!strings.Contains(errOut, "broken in 2 places") {
		t.Errorf("a changed and a deleted entry: %d %q %q", code, stdout, errOut)
	}
	// The head kept before is the place deleted at the end.
	code, stdout, errOut = runCommand(t, "log", "check", "--head", head)
	if code != 1 || !strings.Contains(stdout, "broken: the head kept outside, place 3, is gone without a trace") {
		t.Errorf("the head kept, deleted: %d %q %q", code, stdout, errOut)
	}
}
