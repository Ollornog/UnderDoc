// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestTheGuardOfTheDatabase holds the guard of reviewed places alone: statements on the connections of the
// application, with its role (T-157), that go past every door of the application. For an agent the database refuses
// them (UD035); the same statements of a person pass, so it is the guard that refuses and not the statement.
func TestTheGuardOfTheDatabase(t *testing.T) {
	db := open(t)
	person, agent := asPerson(anna), asAgent(anna)
	_, folder, guide, first, _ := reviewedGuide(t, db)

	var role string
	if err := db.pool.QueryRow(agent, "SELECT current_user").Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role == db.owner.User {
		t.Fatalf("the pool works as the owner %q", role)
	}

	for _, c := range []struct {
		what, sql string
		args      []any
	}{
		{"a new block", "INSERT INTO blocks (page, id, position, body) VALUES ($1, 'b900', 900, 'Injected.')", []any{guide.ID}},
		{"a new text", "UPDATE blocks SET body = 'Injected.' WHERE page = $1 AND id = $2", []any{guide.ID, first.ID}},
		{"a block gone", "DELETE FROM blocks WHERE page = $1 AND id = $2", []any{guide.ID, first.ID}},
		{"a new title", "UPDATE objects SET title = 'Injected' WHERE id = $1", []any{guide.ID}},
	} {
		if _, err := db.pool.Exec(agent, c.sql, c.args...); !errors.Is(Refusal(err), ErrReviewed) {
			t.Errorf("%s of an agent: the database refuses it: %v", c.what, err)
		}
		if tag, err := db.pool.Exec(person, c.sql, c.args...); err != nil || tag.RowsAffected() != 1 {
			t.Errorf("%s of a person: %d rows, %v", c.what, tag.RowsAffected(), err)
		}
	}

	// Outside the reviewed place the agent is not held.
	team, err := db.createShared(inMain(), anna, "Free")
	if err != nil {
		t.Fatal(err)
	}
	loose, err := db.CreatePageOf(person, anna, "Loose", team.ID, "", pagekind.HowTo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(agent, "INSERT INTO blocks (page, id, position, body) VALUES ($1, 'b900', 900, 'Free.')", loose.ID); err != nil {
		t.Errorf("a block of a loose page outside %s: %v", folder.Title, err)
	}
}
