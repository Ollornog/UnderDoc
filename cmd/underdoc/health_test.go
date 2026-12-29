// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/version"
)

// An old binary or a database not migrated shows from outside: the health endpoint and the start line name the revision
// of the source and the last migration of the database (T-93).
func TestHealthNamesRevisionAndSchema(t *testing.T) {
	// The newest migration file is what a started server has applied.
	files, err := filepath.Glob("../../internal/db/migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations: %v", err)
	}
	last := 0
	for _, f := range files {
		n, err := strconv.Atoi(strings.SplitN(filepath.Base(f), "_", 2)[0])
		if err != nil {
			t.Fatal(err)
		}
		last = max(last, n)
	}
	was := version.Revision
	version.Revision = "0123abc"
	t.Cleanup(func() { version.Revision = was })
	healthAddr := freeAddr(t)
	behindHeaderGate(t)
	t.Setenv("UNDERDOC_ADDR", freeAddr(t))
	t.Setenv("UNDERDOC_HEALTH_ADDR", healthAddr)
	t.Setenv("UNDERDOC_DATABASE_URL", pgtest.URL(t))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan error, 1)
	var out bytes.Buffer
	go func() { stopped <- serve(ctx, t.TempDir(), &out) }()

	want := "ok\nrevision 0123abc\nschema " + strconv.Itoa(last) + "\n"
	got := ""
	for deadline := time.Now().Add(30 * time.Second); got != want && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		response, err := http.Get("http://" + healthAddr + "/healthz")
		if err != nil {
			continue
		}
		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err == nil {
			got = string(body)
		}
	}
	if got != want {
		t.Errorf("healthz: %q, want %q", got, want)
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
	if line := `"msg":"start","version":"` + version.Version + `","revision":"0123abc","schema":` + strconv.Itoa(last); !strings.Contains(out.String(), line) {
		t.Errorf("the start line lacks %s:\n%s", line, out.String())
	}
}
