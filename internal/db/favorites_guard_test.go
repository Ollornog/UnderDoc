// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// TestAReusedConnectionForgetsTheAccount (B-70): a pool of one connection, used for an account and then for a request
// without one, shows and changes none of that account's rows, in both tables of one account.
func TestAReusedConnectionForgetsTheAccount(t *testing.T) {
	urls, ctx := pgtest.URL(t), inMain()
	setupDB, err := Open(ctx, urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(setupDB.Close)
	for _, u := range []account.User{anna, bob, carl} {
		if err := setupDB.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	_, page := teamPage(t, setupDB, ctx)
	one := urls
	one.App += "&pool_max_conns=1"
	db, err := Open(ctx, one)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	db.SetRecents(RecentsOn)
	star(t, db, anna, page.ID)
	viewed(t, db, anna, page.ID)
	for name, other := range map[string]context.Context{"no account": ctx, "an empty account": account.With(ctx, account.User{})} {
		for _, table := range []string{"favorites", "recents"} {
			asAnna := func() (pid, rows int) {
				t.Helper()
				if err := db.pool.QueryRow(asPerson(anna), "SELECT pg_backend_pid(), (SELECT count(*) FROM "+table+")").Scan(&pid, &rows); err != nil {
					t.Fatal(err)
				}
				return pid, rows
			}
			first, rows := asAnna()
			if rows != 1 {
				t.Fatalf("%s: anna has %d rows", table, rows)
			}
			var pid int
			if err := db.pool.QueryRow(other, "SELECT pg_backend_pid(), (SELECT count(*) FROM "+table+")").Scan(&pid, &rows); err != nil {
				t.Fatal(err)
			}
			if pid != first || rows != 0 {
				t.Errorf("%s with %s after anna: connection %d of %d, %d rows", table, name, pid, first, rows)
			}
			asAnna()
			if tag, err := db.pool.Exec(other, "DELETE FROM "+table); err != nil || tag.RowsAffected() != 0 {
				t.Errorf("%s with %s: a delete %v, %v", table, name, tag, err)
			}
			asAnna()
			if _, err := db.pool.Exec(other, "INSERT INTO "+table+" (account, object) VALUES ($1, $2)", bob.ID, page.ID); err == nil {
				t.Errorf("%s with %s: an insert passed", table, name)
			}
		}
	}
}

// TestTheAppNeverChangesAFavorite (B-70): a favorite is set or removed; the role of the pool may not update one, not even
// one of the account of the request.
func TestTheAppNeverChangesAFavorite(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	star(t, db, bob, page.ID)
	_, err := db.pool.Exec(asPerson(bob), "UPDATE favorites SET added = now()")
	var refused *pgconn.PgError
	if !errors.As(err, &refused) || refused.Code != "42501" {
		t.Errorf("an update: %v", err)
	}
}

// TestUnseenFavoritesDoNotFillTheLimit (B-70): the limit holds, and at it the favorites the person no longer sees give
// way, which nobody could take off by hand. An agent, which sees less than its person, removes none.
func TestUnseenFavoritesDoNotFillTheLimit(t *testing.T) {
	db, ctx := setup(t)
	space, _ := teamPage(t, db, ctx)
	for i := range MaxFavorites {
		o, err := db.CreatePage(ctx, anna, fmt.Sprintf("p%03d", i), space.ID)
		if err != nil {
			t.Fatal(err)
		}
		star(t, db, bob, o.ID)
	}
	mine, err := db.CreateCollection(ctx, bob, "Mine", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AddFavorite(asPerson(bob), bob.ID, mine.ID); !errors.Is(err, ErrFavorites) {
		t.Fatalf("one more than the limit: %v", err)
	}
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	if err := db.AddFavorite(asAgent(bob), bob.ID, mine.ID); !errors.Is(err, ErrFavorites) {
		t.Errorf("an agent at the limit: %v", err)
	}
	star(t, db, bob, mine.ID)
	var rows int
	if err := db.pool.QueryRow(asPerson(bob), "SELECT count(*) FROM favorites").Scan(&rows); err != nil || rows != 1 {
		t.Errorf("rows after the unseen gave way: %d, %v", rows, err)
	}
}

// TestAnAgentKeptToReadingSetsNoFavorite (B-70): with its person's limit at read, or at nothing, an agent neither sets
// nor removes a star; it still reads them where it may read.
func TestAnAgentKeptToReadingSetsNoFavorite(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	star(t, db, bob, page.ID)
	for _, limit := range [][]string{{ActRead}, {}} {
		if err := db.SetAgentLimit(asPerson(bob), bob.ID, limit); err != nil {
			t.Fatal(err)
		}
		if err := db.AddFavorite(asAgent(bob), bob.ID, page.ID); !errors.Is(err, ErrAgent) {
			t.Errorf("limit %v, setting: %v", limit, err)
		}
		if err := db.RemoveFavorite(asAgent(bob), bob.ID, page.ID); !errors.Is(err, ErrAgent) {
			t.Errorf("limit %v, removing: %v", limit, err)
		}
	}
	if err := db.SetAgentLimit(asPerson(bob), bob.ID, []string{ActRead}); err != nil {
		t.Fatal(err)
	}
	if list, err := db.Favorites(asAgent(bob), bob.ID); err != nil || len(list) != 1 {
		t.Errorf("a reading agent reads: %v, %v", list, err)
	}
	if err := db.SetAgentLimit(asPerson(bob), bob.ID, []string{ActRead, ActComment}); err != nil {
		t.Fatal(err)
	}
	if err := db.RemoveFavorite(asAgent(bob), bob.ID, page.ID); err != nil {
		t.Errorf("an agent that may do more: %v", err)
	}
}
