// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/Ollornog/EightPerDay/core/pgstore"
	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/id"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// inMain is a context of the tenant Main, which every test of this package works in unless it says otherwise.
func inMain() context.Context { return tenant.With(context.Background(), tenant.Main) }

var (
	anna = account.User{ID: "u-anna", Login: "anna", Name: "Anna Berg", Email: "anna@example.com", Groups: []string{"ops"}}
	bob  = account.User{ID: "u-bob", Login: "bob", Name: "Bob"}
)

func open(t *testing.T) *DB {
	t.Helper()
	db, err := Open(inMain(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for _, user := range []account.User{anna, bob} {
		if err := db.SeeAccount(inMain(), user); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// asOwner is a connection of its own as the owner of the tables (URLs.Migrate), for what a test sets up or breaks that
// the role of the pool may not.
func asOwner(t *testing.T, db *DB) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(context.Background(), db.owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func titles(objects []Object) []string {
	var out []string
	for _, o := range objects {
		out = append(out, o.Title)
	}
	return out
}

func TestMigrationsRunOnce(t *testing.T) {
	url := pgtest.URL(t)
	ctx := inMain()
	files, _ := fs.Glob(migrations, "migrations/*.sql")
	// EightPerDay's migrations of the time tracking are recorded next to UnderDoc's own (timetracking.go).
	timeSteps, err := pgstore.Migrations(TimeOptions)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db, err := Open(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&n); err != nil || n != len(files)+len(timeSteps) || n < 2 {
			t.Fatalf("%d migrations recorded for %d files and %d of the time tracking, %v", n, len(files), len(timeSteps), err)
		}
		if !db.Healthy(ctx) {
			t.Fatal("not healthy")
		}
		db.Close()
	}
}

func TestAccountsComeWithPrivateNotes(t *testing.T) {
	db := open(t)
	ctx := inMain()
	renamed := anna
	renamed.Name = "Anna Maria Berg"
	if err := db.SeeAccount(ctx, renamed); err != nil {
		t.Fatal(err)
	}
	var name string
	var count int
	if err := db.pool.QueryRow(ctx, "SELECT name, (SELECT count(*) FROM objects WHERE owner = 'u-anna') FROM accounts WHERE id = 'u-anna'").Scan(&name, &count); err != nil {
		t.Fatal(err)
	}
	if name != "Anna Maria Berg" || count != 1 {
		t.Fatalf("a second sign-in updates the account and makes no second collection: %q, %d", name, count)
	}
	mine, err := db.Collections(ctx, anna.ID)
	if err != nil || len(mine) != 1 || mine[0].Title != MyNotes || !mine[0].Private || mine[0].Owner != anna.ID {
		t.Fatalf("%+v %v", mine, err)
	}
}

func TestCollections(t *testing.T) {
	db := open(t)
	ctx := inMain()
	ops, err := db.createShared(ctx, anna, "  Operations ")
	if err != nil || !id.Valid(ops.ID) || ops.Title != "Operations" || ops.Private || ops.Access != RoleEdit {
		t.Fatalf("%+v %v", ops, err)
	}
	if _, err := db.createShared(ctx, bob, "Projects"); err != nil {
		t.Fatal(err)
	}
	// Bob's drafts are his alone, not shared and not private either (ADR-29, 2026-11-19).
	drafts, err := db.CreateCollection(ctx, bob, "Drafts", "")
	if err != nil || drafts.Access != "" || drafts.Private {
		t.Fatalf("%+v %v", drafts, err)
	}
	inner, err := db.CreateCollection(ctx, bob, "Planning 2027", ops.ID)
	if err != nil || inner.Parent != ops.ID {
		t.Fatalf("%+v %v", inner, err)
	}
	for _, bad := range []string{"", "   ", string(make([]rune, 201))} {
		if _, err := db.CreateCollection(ctx, anna, bad, ""); !errors.Is(err, ErrTitle) {
			t.Errorf("title %q: %v", bad, err)
		}
	}
	// Private ones first, then the shared ones in the order they were made. Nobody sees another's notes.
	if got, _ := db.Collections(ctx, anna.ID); len(got) != 3 || got[0].Title != MyNotes || got[1].Title != "Operations" || got[2].Title != "Projects" {
		t.Errorf("anna sees %q", titles(got))
	}
	if got, _ := db.Collections(ctx, bob.ID); len(got) != 4 || got[0].Owner != bob.ID || got[3].Title != "Drafts" {
		t.Errorf("bob sees %q", titles(got))
	}
	if got, _ := db.Children(ctx, ops.ID, anna.ID); len(got) != 1 || got[0].Title != "Planning 2027" {
		t.Errorf("children %q", titles(got))
	}
}

// A private collection and everything inside it stay with their owner, also when someone asks for an ID directly.
func TestPrivateStaysPrivate(t *testing.T) {
	db := open(t)
	ctx := inMain()
	notes, _ := db.Collections(ctx, anna.ID)
	private := notes[0]
	inside, err := db.CreateCollection(ctx, anna, "Ideas", private.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, objectID := range []string{private.ID, inside.ID} {
		if _, err := db.Object(ctx, objectID, bob.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("bob reached %s: %v", objectID, err)
		}
		if _, err := db.Object(ctx, objectID, anna.ID); err != nil {
			t.Errorf("anna lost %s: %v", objectID, err)
		}
	}
	if got, _ := db.Children(ctx, private.ID, bob.ID); len(got) != 0 {
		t.Errorf("bob sees inside: %q", titles(got))
	}
	if _, err := db.CreateCollection(ctx, bob, "Sneaky", private.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob put something into anna's notes: %v", err)
	}
	if _, err := db.Object(ctx, "0000000000", anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing ID: %v", err)
	}
}

// The schema itself refuses what must never be stored, whatever the code above it does.
func TestSchemaRefuses(t *testing.T) {
	db := open(t)
	ctx := inMain()
	for name, sql := range map[string]string{
		"page without a place": `INSERT INTO objects (id, kind, title, owner) VALUES ('aaaaaaaaaa', 'page', 'x', 'u-anna')`,
		"unknown kind":         `INSERT INTO objects (id, kind, title, owner) VALUES ('aaaaaaaaab', 'table', 'x', 'u-anna')`,
		"bad ID":               `INSERT INTO objects (id, kind, title, owner) VALUES ('Network', 'collection', 'x', 'u-anna')`,
		"unknown access":       `INSERT INTO objects (id, kind, title, owner, access) VALUES ('aaaaaaaaac', 'collection', 'x', 'u-anna', 'admin')`,
		"unknown owner":        `INSERT INTO objects (id, kind, title, owner) VALUES ('aaaaaaaaad', 'collection', 'x', 'nobody')`,
	} {
		if _, err := db.pool.Exec(ctx, sql); err == nil {
			t.Errorf("%s was stored", name)
		}
	}
}

func TestAccessIsInherited(t *testing.T) {
	db := open(t)
	ctx := inMain()
	top, _ := db.createShared(ctx, anna, "Archive")
	inner, _ := db.CreateCollection(ctx, anna, "2025", top.ID)
	for _, o := range []Object{top, inner} {
		if got, err := db.Role(ctx, o.ID, bob.ID); got != RoleEdit || err != nil {
			t.Errorf("%s: the tenant edits a shared collection and what is inside, got %q %v", o.Title, got, err)
		}
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM grants WHERE object = $1 AND kind = 'tenant' AND action <> 'read'", top.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.Role(ctx, inner.ID, bob.ID); got != RoleRead {
		t.Errorf("read only should reach what is inside: %q", got)
	}
	if got, _ := db.Top(ctx, inner.ID, bob.ID); got.ID != top.ID {
		t.Errorf("top of 2025: %+v", got)
	}
	if db.AccountName(ctx, anna.ID) != "Anna Berg" || db.AccountName(ctx, "nobody") != "nobody" {
		t.Error("account names")
	}
}

func TestRename(t *testing.T) {
	db := open(t)
	ctx := inMain()
	top, _ := db.createShared(ctx, anna, "Archive")
	inner, _ := db.CreateCollection(ctx, anna, "2025", top.ID)
	if _, err := db.Rename(ctx, inner.ID, anna.ID, " "); !errors.Is(err, ErrTitle) {
		t.Errorf("an empty title: %v", err)
	}
	if got, err := db.Rename(ctx, inner.ID, bob.ID, "2026"); err != nil || got.Title != "2026" {
		t.Errorf("others may edit by default: %+v %v", got, err)
	}
	if err := setLevel(db, top.ID, "comment"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Rename(ctx, inner.ID, bob.ID, "2027"); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob may only comment, inherited: %v", err)
	}
	if got, err := db.Rename(ctx, inner.ID, anna.ID, "2027"); err != nil || got.Title != "2027" {
		t.Errorf("the owner may always: %+v %v", got, err)
	}
	notes, _ := db.Collections(ctx, anna.ID)
	if _, err := db.Rename(ctx, notes[0].ID, bob.ID, "Mine"); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob does not see Anna's private notes: %v", err)
	}
}

// createShared makes a collection at the top and grants the whole tenant edit on it, as its owner does in the step
// "Share with": what a new collection at the top did by itself before 2026-11-19 (ADR-29). The tests written before
// that keep their meaning through it.
func (db *DB) createShared(ctx context.Context, owner account.User, title string) (Object, error) {
	o, err := db.CreateCollection(ctx, owner, title, "")
	if err != nil {
		return o, err
	}
	if err := db.SetGrant(ctx, o.ID, Actor{ID: owner.ID}, ToTenant, "", RoleEdit); err != nil {
		return Object{}, err
	}
	o.Access = RoleEdit
	return o, nil
}

// createSharedFiles is createShared for a collection among the roots of the view Files.
func (db *DB) createSharedFiles(ctx context.Context, owner account.User, title string) (Object, error) {
	o, err := db.CreateFileCollection(ctx, owner, title)
	if err != nil {
		return o, err
	}
	if err := db.SetGrant(ctx, o.ID, Actor{ID: owner.ID}, ToTenant, "", RoleEdit); err != nil {
		return Object{}, err
	}
	o.Access = RoleEdit
	return o, nil
}
