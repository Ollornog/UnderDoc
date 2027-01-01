// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// TestADeadlockIsAskedAgainByAgentsAndForms (B-86): the same for the tools of an agent and for the forms of the
// administration, which answer through their own sinks.
func TestADeadlockIsAskedAgainByAgentsAndForms(t *testing.T) {
	var deadlock error = &pgconn.PgError{Code: "40P01"}
	h := &handler{log: slog.New(slog.DiscardHandler)}

	result := (&mcpTools{h: h}).failure(deadlock, "comment")
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !result.IsError || content.Text != db.ErrTryAgain.Error() {
		t.Errorf("an agent is told %+v", result.Content[0])
	}

	form := httptest.NewRecorder()
	h.failedPage(form, deadlock, "repairing the trash")
	if form.Code != http.StatusConflict || form.Header().Get("Retry-After") != "1" {
		t.Errorf("a form = %d, Retry-After %q", form.Code, form.Header().Get("Retry-After"))
	}
}

// TestADeadlockedChangeAsksToBeMadeAgain (B-86): a change PostgreSQL gives up for a deadlock answers 409 with
// Retry-After, also on ways that name no such case themselves. The deadlock is raised by a trigger, as SQLSTATE 40P01.
func TestADeadlockedChangeAsksToBeMadeAgain(t *testing.T) {
	address := pgtest.URL(t)
	database, err := db.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	s := newSite(t, Options{DB: database}, sample)
	notes := decode[apiState](t, s.get("/api/state")).Collections[0].ID
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Notes","parent":"`+notes+`"}`, sameSite))

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, address.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, statement := range []string{
		`CREATE FUNCTION forced_deadlock() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'forced by the test' USING ERRCODE = '40P01'; END $$`,
		"CREATE TRIGGER forced BEFORE INSERT ON comments FOR EACH ROW EXECUTE FUNCTION forced_deadlock()",
		"CREATE TRIGGER forced BEFORE UPDATE OF deleted_at ON objects FOR EACH ROW EXECUTE FUNCTION forced_deadlock()",
	} {
		if _, err := conn.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	for name, c := range map[string]struct{ method, path, body string }{
		"a comment": {http.MethodPost, "/api/pages/" + page.ID + "/comments", `{"body":"Hello."}`},
		"the trash": {http.MethodDelete, "/api/objects/" + page.ID, ""},
	} {
		got := s.send(c.method, c.path, c.body, sameSite)
		if got.Code != http.StatusConflict || got.Header().Get("Retry-After") != "1" {
			t.Errorf("%s = %d, Retry-After %q: %s", name, got.Code, got.Header().Get("Retry-After"), got.Body.String())
		}
	}
}
