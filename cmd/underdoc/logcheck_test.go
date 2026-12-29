// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestLogCheck (T-134): underdoc log check names the head of a whole chain and exits 0, and names a deleted entry and
// a changed one and exits 1.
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
	if code != 0 || !strings.Contains(stdout, "3 entries of the class audit, 0 places left by the retention, head 3 ") {
		t.Fatalf("a whole chain: %d %q %q", code, stdout, errOut)
	}
	if code, _, _ := runCommand(t, "log", "walk"); code != 2 {
		t.Errorf("an unknown word = %d", code)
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
}
