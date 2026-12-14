// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// underdoc trash repair puts a page alive below something in the trash into the trash after it (T-52); --dry-run only
// names it, and a second run finds nothing.
func TestTrashRepair(t *testing.T) {
	ctx := inMain()
	first, url := database(t)
	anna := account.User{ID: "u-anna", Login: "anna", Name: "Anna"}
	team, _ := first.CreateCollection(ctx, anna, "Team", "")
	folder, _ := first.CreateFolder(ctx, anna, "Old", team.ID)
	page, err := first.CreatePage(ctx, anna, "Kid", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Delete(ctx, folder.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	// What a deletion at the same moment as making the page left before B-13: the page alive below the folder.
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', 'main', false)"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = $1", page.ID); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNDERDOC_DATABASE_URL", url)
	for _, args := range [][]string{{"trash"}, {"trash", "fix"}, {"trash", "repair", "more"}, {"trash", "--tenant", "Bad", "repair"}} {
		if code, _, errOut := runCommand(t, args...); code != 2 || !strings.Contains(errOut, "usage:") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
	code, stdout, errOut := runCommand(t, "trash", "repair", "--dry-run")
	if code != 0 || !strings.Contains(stdout, page.ID) || !strings.Contains(stdout, "1 objects alive below something in the trash would go") {
		t.Fatalf("dry run = %d %s %s", code, stdout, errOut)
	}
	var alive bool
	if err := conn.QueryRow(ctx, "SELECT deleted_at IS NULL FROM objects WHERE id = $1", page.ID).Scan(&alive); err != nil || !alive {
		t.Fatalf("the dry run changed the page: alive %v, %v", alive, err)
	}
	code, stdout, errOut = runCommand(t, "trash", "--tenant", "main", "repair")
	if code != 0 || !strings.Contains(stdout, "into the trash with 1 objects") || !strings.Contains(stdout, "deleted by Anna") {
		t.Fatalf("repair = %d %s %s", code, stdout, errOut)
	}
	var by string
	if err := conn.QueryRow(ctx, "SELECT deleted_by FROM objects WHERE id = $1 AND deleted_at IS NOT NULL", page.ID).Scan(&by); err != nil || by != anna.ID {
		t.Errorf("the page after the repair: deleted by %q, %v", by, err)
	}
	if code, stdout, _ := runCommand(t, "trash", "repair"); code != 0 || !strings.Contains(stdout, "0 objects") {
		t.Errorf("a second repair = %d %s", code, stdout)
	}
}

// Something alive in the trash is a warning of its own with its tenant and the way to repair it (T-53), not "emptying
// the trash failed"; anything else still is that error.
func TestTrashFailureTellsSomethingAliveAsAWarning(t *testing.T) {
	var out bytes.Buffer
	report := trashFailure(slog.New(slog.NewJSONHandler(&out, nil)))
	report(fmt.Errorf("tenant acme: %w", &db.AliveInTrash{Tenant: "acme", IDs: []string{"x1", "y2"}}))
	var line map[string]any
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line["level"] != "WARN" || line["tenant"] != "acme" || !strings.Contains(line["msg"].(string), "underdoc trash --tenant <id> repair") ||
		fmt.Sprint(line["objects"]) != "[x1 y2]" {
		t.Errorf("something alive told as %v", line)
	}
	out.Reset()
	report(errors.New("connection refused"))
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line["level"] != "ERROR" || line["msg"] != "emptying the trash failed" {
		t.Errorf("a failure told as %v", line)
	}
}
