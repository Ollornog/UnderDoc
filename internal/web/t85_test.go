// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// T-85: a sign-in beside a change of rights leaves its account unsettled, and the door does not keep what it bound of
// such an account: the next request binds it again, and settles it once the lock of the rights is free, instead of
// after the minutes the door keeps an account.
func TestAnUnsettledAccountIsBoundAgain(t *testing.T) {
	url := pgtest.URL(t)
	database, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database, GateClient: gateOf(t, account.GateConfig{})}, sample)
	ctx := tenant.With(context.Background(), tenant.Main)
	// A change of rights holds the lock, as one at the moment of the first sign-in.
	owner, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close(context.Background()) })
	if _, err := owner.Exec(ctx, "SELECT pg_advisory_lock(hashtext('underdoc rights ' || $1))", tenant.Main); err != nil {
		t.Fatal(err)
	}
	if got := s.raw(http.MethodGet, "/api/state", "", "", "", gateHeaders).Code; got != http.StatusOK {
		t.Fatalf("the first sign-in beside a change of rights = %d", got)
	}
	if a, err := database.AccountByID(ctx, "1007"); err != nil || !a.Unsettled {
		t.Fatalf("the first sign-in beside a change of rights is not unsettled: %+v %v", a, err)
	}
	if _, err := owner.Exec(ctx, "SELECT pg_advisory_unlock(hashtext('underdoc rights ' || $1))", tenant.Main); err != nil {
		t.Fatal(err)
	}
	if got := s.raw(http.MethodGet, "/api/state", "", "", "", gateHeaders).Code; got != http.StatusOK {
		t.Fatalf("the next request = %d", got)
	}
	if a, err := database.AccountByID(ctx, "1007"); err != nil || a.Unsettled {
		t.Errorf("the next request did not settle the account, the door kept it: %+v %v", a, err)
	}
}
