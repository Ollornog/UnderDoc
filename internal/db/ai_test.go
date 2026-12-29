// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/ai"
)

// TestTheUsesOfAIAreCountedUnderALock: a use waits while another transaction holds the count of the tenant, and then
// counts what that one wrote, so instances that ask at the same moment never pass the limit together (ADR-39). The
// lock is held by hand here, so the test does not depend on two requests meeting by chance.
func TestTheUsesOfAIAreCountedUnderALock(t *testing.T) {
	db, ctx := setup(t)
	m := ai.Defaults()
	m.PerPersonHour = 2
	holder, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('underdoc ai ' || current_setting('underdoc.tenant', true), 0))"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- db.ReserveAI(ctx, carl.ID, m, "answer · model test · 1 passages · 10 chars") }()
	select {
	case err := <-done:
		t.Fatalf("a use did not wait for the count of the tenant: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	for range 2 {
		if _, err := holder.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail) VALUES ($1, $2, '', 'answer')`, carl.ID, LogAI); err != nil {
			t.Fatal(err)
		}
	}
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ai.ErrQuota) {
		t.Errorf("after two uses of the hour the third: %v", err)
	}
	if err := db.ReserveAI(ctx, dora.ID, m, "answer"); err != nil {
		t.Errorf("another person has an hour of their own: %v", err)
	}
	m.PerTenantDay = 3
	if err := db.ReserveAI(ctx, dora.ID, m, "answer"); !errors.Is(err, ai.ErrQuota) {
		t.Errorf("the day of the tenant is used up: %v", err)
	}
	var class string
	if err := db.pool.QueryRow(ctx, "SELECT class FROM audit_log WHERE action = $1 ORDER BY id DESC LIMIT 1", LogAI).Scan(&class); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	if class != LogClassAI {
		t.Errorf("a use is of the class %q", class)
	}
}

// TestOnlyAPersonInTheBrowserSetsTheModelUp: an administrator's flag is not enough: without a person signed in in the
// browser, as for a job or a key, the model and its key are not set (ADR-39).
func TestOnlyAPersonInTheBrowserSetsTheModelUp(t *testing.T) {
	db, ctx := setup(t)
	m := ai.Defaults()
	m.URL, m.Name = "http://127.0.0.1:9/v1", "test"
	for name, err := range map[string]error{
		"model":  db.PutAIModel(ctx, admin, m),
		"remove": db.DeleteAIModel(ctx, admin),
		"key":    db.MaySetAIKey(ctx, admin),
	} {
		if !errors.Is(err, ErrSession) {
			t.Errorf("%s without a person in the browser: %v", name, err)
		}
	}
	if _, err := db.AIModel(ctx); !errors.Is(err, ai.ErrNotSetUp) {
		t.Errorf("a model is set up: %v", err)
	}
}
