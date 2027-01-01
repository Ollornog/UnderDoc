// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestReadRecentsMode (T-225): without the variable a person has to switch the list on, and a word that is none of the
// three stops the start.
func TestReadRecentsMode(t *testing.T) {
	for value, want := range map[string]db.RecentsMode{"": db.RecentsOptIn, "off": db.RecentsOff, "optin": db.RecentsOptIn, "on": db.RecentsOn} {
		t.Setenv("UNDERDOC_RECENTS", value)
		if got, err := readRecentsMode(); err != nil || got != want {
			t.Errorf("%q: %q, %v", value, got, err)
		}
	}
	t.Setenv("UNDERDOC_RECENTS", "yes")
	if got, err := readRecentsMode(); err == nil {
		t.Errorf("yes passed as %q", got)
	}
}

// TestTheStartWithoutRecentsDropsThem (T-225): a server started with UNDERDOC_RECENTS=off has deleted what was kept by
// the time it answers.
func TestTheStartWithoutRecentsDropsThem(t *testing.T) {
	urls := pgtest.URL(t)
	database, err := db.Open(context.Background(), urls)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	database.SetRecents(db.RecentsOn)
	anna := account.User{ID: "u-anna", RemoteID: "1001", Login: "anna", Name: "Anna", AuthKind: account.AuthSession, Spaces: true}
	ctx := account.With(tenant.With(context.Background(), "main"), anna)
	if err := database.SeeAccount(ctx, anna); err != nil {
		t.Fatal(err)
	}
	desk, err := database.CreateCollection(ctx, anna, "Desk", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Viewed(ctx, anna.ID, desk.ID); err != nil {
		t.Fatal(err)
	}
	kept := func() int {
		t.Helper()
		list, _, err := database.Recents(ctx, anna.ID)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if kept() != 1 {
		t.Fatalf("%d entries before the start", kept())
	}

	healthAddr := freeAddr(t)
	behindHeaderGate(t)
	t.Setenv("UNDERDOC_ADDR", freeAddr(t))
	t.Setenv("UNDERDOC_HEALTH_ADDR", healthAddr)
	t.Setenv("UNDERDOC_RECENTS", "off")
	useDatabase(t, urls)
	run, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan error, 1)
	var out bytes.Buffer
	go func() { stopped <- serve(run, t.TempDir(), &out) }()
	up := false
	for deadline := time.Now().Add(30 * time.Second); !up && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		response, err := http.Get("http://" + healthAddr + "/healthz")
		if err != nil {
			continue
		}
		up = response.StatusCode == http.StatusOK
		_ = response.Body.Close()
	}
	if !up {
		t.Fatal("the server does not answer")
	}
	if n := kept(); n != 0 {
		t.Errorf("%d entries after the start with off", n)
	}
	cancel()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("stop: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the server does not stop")
	}
}
