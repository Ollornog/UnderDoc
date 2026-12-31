// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// A page alive below something in the trash, as a deletion at the same moment as making it left it before (follow-up
// of B-12), keeps what it lies in from going for good: the API says so (409), not "internal error", and nothing goes.
func TestPurgeOfSomethingWithAnAlivePageBelowIsAConflict(t *testing.T) {
	url := pgtest.URL(t)
	database, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database}, sample)
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	a := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"A","parent":"`+team.ID+`"}`, sameSite))
	kid := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Kid","parent":"`+a.ID+`"}`, sameSite))
	if got := s.send(http.MethodDelete, "/api/objects/"+a.ID, "", sameSite).Code; got != http.StatusNoContent {
		t.Fatalf("delete A = %d", got)
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "SELECT set_config('underdoc.tenant', 'main', false)"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = $1", kid.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.send(http.MethodDelete, "/api/trash/"+a.ID, `{"confirm":"A"}`, sameSite).Code; got != http.StatusConflict {
		t.Errorf("deleting A for good with Kid alive below = %d", got)
	}
	var left int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM objects WHERE id = ANY ($1::text[])", []string{a.ID, kid.ID}).Scan(&left); err != nil || left != 2 {
		t.Errorf("%d of A and Kid left, %v", left, err)
	}
}
