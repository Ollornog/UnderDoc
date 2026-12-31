// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// restoreProposals is how many proposals of a restore name the object in the tenant of ctx.
func restoreProposals(t *testing.T, db *DB, ctx context.Context, objectID string) int {
	t.Helper()
	var n int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM proposals WHERE op = $1 AND block = $2", ProposeRestore, objectID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAPurgedObjectTakesItsRestoreProposalAlong (T-156): an agent proposes to bring human documentation back into a
// reviewed place; once the page goes for good, by a purge, by emptying the trash or as the trash expires, the proposal
// goes with it instead of standing stale in the inbox. A proposal of another page in the trash stays.
func TestAPurgedObjectTakesItsRestoreProposalAlong(t *testing.T) {
	db, _ := setup(t)
	folder, _, _, _, _, _, _ := movedCorpus(t, db)
	agent, person := asAgent(anna), asPerson(anna)
	trashed := func(title string) Object {
		gone, err := db.CreatePageOf(person, anna, title, folder.ID, "", pagekind.Tutorial)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Delete(person, gone.ID, anna.ID); err != nil {
			t.Fatal(err)
		}
		_, err = db.Restore(agent, gone.ID, anna.ID)
		proposed(t, err)
		if n := restoreProposals(t, db, person, gone.ID); n != 1 {
			t.Fatalf("%s: %d proposals of its restore, want 1", title, n)
		}
		return gone
	}
	purged, emptied, expired, stays := trashed("Purged"), trashed("Emptied"), trashed("Expired"), trashed("Stays")
	inbox := func() int {
		_, total, err := db.inboxProposals(inMain(), anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	if got := inbox(); got != 4 {
		t.Fatalf("anna's inbox counts %d restores, want 4", got)
	}

	if err := db.Purge(person, purged.ID, Actor{ID: anna.ID}, purged.Title); err != nil {
		t.Fatal(err)
	}
	if n := restoreProposals(t, db, person, purged.ID); n != 0 {
		t.Errorf("purged, the page leaves %d proposals of its restore", n)
	}

	// Emptying the trash takes what was deleted up to now; expired and stays come back first and go again after.
	for _, o := range []Object{expired, stays} {
		if _, err := db.Restore(person, o.ID, anna.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.EmptyTrash(person, Actor{ID: anna.ID}, TrashName); err != nil {
		t.Fatal(err)
	}
	if n := restoreProposals(t, db, person, emptied.ID); n != 0 {
		t.Errorf("emptied, the page leaves %d proposals of its restore", n)
	}

	for _, o := range []Object{expired, stays} {
		if err := db.Delete(person, o.ID, anna.ID); err != nil {
			t.Fatal(err)
		}
		_, err := db.Restore(agent, o.ID, anna.ID)
		proposed(t, err)
	}
	if _, err := db.pool.Exec(person, "UPDATE objects SET deleted_at = now() - interval '40 days' WHERE id = $1", expired.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExpireTrash(person, time.Now().Add(-TrashDays*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := restoreProposals(t, db, person, expired.ID); n != 0 {
		t.Errorf("expired, the page leaves %d proposals of its restore", n)
	}
	if n := restoreProposals(t, db, person, stays.ID); n != 1 {
		t.Errorf("a page still in the trash has %d proposals of its restore, want 1", n)
	}
	if got := inbox(); got != 1 {
		t.Errorf("anna's inbox counts %d restores, want the one of the page still in the trash", got)
	}
}

// TestStaleRestoreProposalsGoWithTheMigration (T-156): a proposal of a restore whose object went for good before
// migration 155 goes with it, in every tenant; one whose object still lies in the trash stays.
func TestStaleRestoreProposalsGoWithTheMigration(t *testing.T) {
	ctx := context.Background()
	url := pgtest.URL(t)
	conn, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, conn, 154); err != nil {
		t.Fatal(err)
	}
	for _, tenantID := range []string{tenant.Main, "acme"} {
		if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', $1, false)", tenantID); err != nil {
			t.Fatal(err)
		}
		if tenantID != tenant.Main {
			if _, err := conn.Exec(ctx, "INSERT INTO tenants (id, name) VALUES ($1, $1)", tenantID); err != nil {
				t.Fatal(err)
			}
		}
		for _, step := range []string{
			`INSERT INTO accounts (id, login, name) VALUES ('u-anna', 'anna', 'Anna')`,
			`INSERT INTO objects (id, kind, title, owner, parent, area) VALUES
				('rrrrrrrrr1', 'collection', 'Space', 'u-anna', NULL, 'docs'),
				('rrrrrrrrr2', 'page', 'Trashed', 'u-anna', 'rrrrrrrrr1', 'docs')`,
			`UPDATE objects SET deleted_at = now(), deleted_by = 'u-anna' WHERE id = 'rrrrrrrrr2'`,
			`INSERT INTO proposals (object, op, block, author) VALUES
				('rrrrrrrrr1', 'restore', 'rrrrrrrrr2', 'u-anna'),
				('rrrrrrrrr1', 'restore', 'rrrrrrrrr9', 'u-anna')`,
		} {
			if _, err := conn.Exec(ctx, step); err != nil {
				t.Fatalf("%s: %s: %v", tenantID, step, err)
			}
		}
	}
	if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', '', false)"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tenantID := range []string{tenant.Main, "acme"} {
		rows, err := db.pool.Query(tenant.With(ctx, tenantID), "SELECT block FROM proposals WHERE op = 'restore' ORDER BY block")
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"rrrrrrrrr2"}; !slices.Equal(got, want) {
			t.Errorf("%s: after the migration the restores of %v are proposed, want %v", tenantID, got, want)
		}
	}
}
