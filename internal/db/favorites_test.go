// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// favored are the titles of the favorites of a person, as their browser session sees them.
func favored(t *testing.T, db *DB, who account.User, off ...string) []string {
	t.Helper()
	list, err := db.Favorites(asPerson(who), who.ID, off...)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, f := range list {
		out = append(out, f.Title)
	}
	return out
}

func star(t *testing.T, db *DB, who account.User, object string) {
	t.Helper()
	if err := db.AddFavorite(asPerson(who), who.ID, object); err != nil {
		t.Fatalf("%s marks: %v", who.Login, err)
	}
}

// TestFavoritesFollowTheReading (T-219): a favorite shows only while its account may read the object and it is not in the
// trash, and marking what one may not read answers as for what is not there.
func TestFavoritesFollowTheReading(t *testing.T) {
	db, ctx := setup(t)
	space, page := teamPage(t, db, ctx)
	star(t, db, bob, page.ID)
	star(t, db, bob, space.ID)
	star(t, db, bob, page.ID) // twice is once
	if got := favored(t, db, bob); !same(got, "Plan", "Team") {
		t.Fatalf("bob's favorites: %v", got)
	}
	if got := favored(t, db, bob, "page"); !same(got, "Team") {
		t.Errorf("with the kind off: %v", got)
	}
	private, err := db.CreateCollection(ctx, anna, "Mine", "")
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"what bob may not read": private.ID, "what is not there": "0000000000"} {
		if err := db.AddFavorite(asPerson(bob), bob.ID, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	if got := favored(t, db, bob); len(got) != 0 {
		t.Errorf("without the reading: %v", got)
	}
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if got := favored(t, db, bob); !same(got, "Plan", "Team") {
		t.Errorf("the reading back: %v", got)
	}
	// The parent in the trash takes what lies in it.
	if err := db.Delete(ctx, space.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := favored(t, db, bob); len(got) != 0 {
		t.Errorf("in the trash: %v", got)
	}
	if err := db.AddFavorite(asPerson(bob), bob.ID, page.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("marking what is in the trash: %v", err)
	}
	// Taking off is always possible, also what cannot be seen, and twice.
	for range 2 {
		if err := db.RemoveFavorite(asPerson(bob), bob.ID, page.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, db, bob, "SELECT count(*) FROM favorites"); n != 1 {
		t.Errorf("rows left: %d, the collection's alone", n)
	}
}

// count answers a count over a connection of the request of who, with no condition of its own.
func count(t *testing.T, db *DB, who account.User, sql string) int {
	t.Helper()
	var n int
	if err := db.pool.QueryRow(asPerson(who), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestFavoritesBelongToOneAccount (T-219): another account, and another tenant, see and change nothing; row-level
// security holds that on the connection itself, without any condition of the application.
func TestFavoritesBelongToOneAccount(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	star(t, db, anna, page.ID)
	if got := favored(t, db, bob); len(got) != 0 {
		t.Errorf("bob sees anna's: %v", got)
	}
	if _, err := db.Favorites(asPerson(bob), anna.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob asks for anna's: %v", err)
	}
	if err := db.RemoveFavorite(asPerson(bob), anna.ID, page.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob takes anna's off: %v", err)
	}
	if err := db.AddFavorite(asPerson(bob), anna.ID, page.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob marks for anna: %v", err)
	}
	if _, err := db.Favorites(inMain(), anna.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("without a request: %v", err)
	}
	if n := count(t, db, bob, "SELECT count(*) FROM favorites"); n != 0 {
		t.Errorf("a query with no condition sees %d rows of another account", n)
	}
	if n := count(t, db, anna, "SELECT count(*) FROM favorites"); n != 1 {
		t.Errorf("anna sees her own row: %d", n)
	}
	if tag, err := db.pool.Exec(asPerson(bob), "DELETE FROM favorites"); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("a delete with no condition: %v, %v", tag, err)
	}
	if _, err := db.pool.Exec(asPerson(bob), "INSERT INTO favorites (account, object) VALUES ($1, $2)", anna.ID, page.ID); err == nil {
		t.Error("bob writes a row of anna")
	}
	var n int
	if _, err := db.CreateTenant(inMain(), "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	if err := db.SeeAccount(acme, anna); err != nil {
		t.Fatal(err)
	}
	there := anna
	there.AuthKind = account.AuthSession
	if err := db.pool.QueryRow(account.With(acme, there), "SELECT count(*) FROM favorites").Scan(&n); err != nil || n != 0 {
		t.Errorf("another tenant: %d, %v", n, err)
	}
}

// TestAnAgentMarksItsPersonsFavorites (T-219, ADR-36): a key of the account sets and reads its favorites, within what an
// agent may read, and nothing of it goes into the log.
func TestAnAgentMarksItsPersonsFavorites(t *testing.T) {
	db, ctx := setup(t)
	space, page := teamPage(t, db, ctx)
	before := count(t, db, anna, "SELECT count(*) FROM audit_log")
	if err := db.AddFavorite(asAgent(bob), bob.ID, page.ID); err != nil {
		t.Fatalf("the agent marks: %v", err)
	}
	if got := favored(t, db, bob); !same(got, "Plan") {
		t.Errorf("bob sees what his agent marked: %v", got)
	}
	if after := count(t, db, anna, "SELECT count(*) FROM audit_log"); after != before {
		t.Errorf("a mark wrote %d entries into the log", after-before)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToAgents, "", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if list, err := db.Favorites(asAgent(bob), bob.ID); err != nil || len(list) != 0 {
		t.Errorf("an agent kept from reading: %v, %v", list, err)
	}
	if err := db.AddFavorite(asAgent(bob), bob.ID, space.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("an agent marks what it may not read: %v", err)
	}
	if got := favored(t, db, bob); !same(got, "Plan") {
		t.Errorf("the person keeps theirs: %v", got)
	}
}

// TestAPurgedTenantTakesItsFavorites (T-219): the purge runs for no account, so the rows go with their account and object.
func TestAPurgedTenantTakesItsFavorites(t *testing.T) {
	urls, ctx := pgtest.URL(t), inMain()
	db, err := Open(ctx, urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	if err := db.SeeAccount(acme, anna); err != nil {
		t.Fatal(err)
	}
	user := anna
	user.AuthKind = account.AuthSession
	mine := account.With(acme, user)
	space, err := db.createShared(acme, anna, "Acme things")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AddFavorite(mine, anna.ID, space.ID); err != nil {
		t.Fatal(err)
	}
	conn := asOwner(t, db)
	if _, err := conn.Exec(context.Background(), "UPDATE tenants SET state = 'archived' WHERE id = 'acme'"); err != nil {
		t.Fatal(err)
	}
	super := superConn(t, urls)
	execAll(t, super, "UPDATE tenants SET archived_at = now() - interval '31 days' WHERE id = 'acme'")
	if err := db.PurgeTenant(ctx, "acme", "acme"); err != nil {
		t.Fatalf("the purge: %v", err)
	}
	var left int
	if err := super.QueryRow(context.Background(), "SELECT count(*) FROM favorites WHERE tenant = 'acme'").Scan(&left); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("rows left: %d", left)
	}
}
