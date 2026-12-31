// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// useDatabase points the server and the commands at the two addresses of a database (T-157).
func useDatabase(t *testing.T, urls db.URLs) {
	t.Helper()
	t.Setenv("UNDERDOC_DATABASE_URL", urls.App)
	t.Setenv("UNDERDOC_MIGRATE_DATABASE_URL", urls.Migrate)
}

// secretFile writes value into a file of the test's own, as an operator puts a secret next to the stack.
func secretFile(t *testing.T, value string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSecretsComeFromAFile: the address of the database and the key come from NAME or from the file of NAME_FILE (T-130);
// both set stop, an empty one counts as not set, and what is in a file is never named.
func TestSecretsComeFromAFile(t *testing.T) {
	const name = "UNDERDOC_TEST_SECRET"
	t.Setenv(name, "")
	t.Setenv(name+"_FILE", secretFile(t, "s3cret-value\n"))
	if got, err := secretSetting(name); err != nil || got != "s3cret-value" {
		t.Errorf("from the file: %q, %v", got, err)
	}
	t.Setenv(name, "other-value")
	if _, err := secretSetting(name); err == nil || !strings.Contains(err.Error(), "both set") || strings.Contains(err.Error(), "value") {
		t.Errorf("both set: %v", err)
	}
	t.Setenv(name+"_FILE", "")
	if got, err := secretSetting(name); err != nil || got != "other-value" {
		t.Errorf("from the variable: %q, %v", got, err)
	}
	t.Setenv(name, "")
	if got, err := secretSetting(name); err != nil || got != "" {
		t.Errorf("neither: %q, %v", got, err)
	}
	for what, content := range map[string]string{"an empty file": " \n", "two values": "first-value\nsecond-value\n"} {
		t.Setenv(name+"_FILE", secretFile(t, content))
		if _, err := secretSetting(name); err == nil || strings.Contains(err.Error(), "value\n") || strings.Contains(err.Error(), "first-value") {
			t.Errorf("%s: %v", what, err)
		}
	}
	missing := filepath.Join(t.TempDir(), "gone")
	t.Setenv(name+"_FILE", missing)
	if _, err := secretSetting(name); err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("a missing file: %v", err)
	}
}

// TestStartTakesTheSecretsFromFiles: the server, its commands and underdoc rekey read both secrets through their files,
// and refuse a secret set twice.
func TestStartTakesTheSecretsFromFiles(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	t.Setenv("UNDERDOC_SECRET_KEY", "")
	t.Setenv("UNDERDOC_SECRET_KEY_FILE", secretFile(t, key+"\n"))
	keys, err := vaultKeys()
	if err != nil || !keys.Ready() {
		t.Fatalf("the key from its file: %v", err)
	}
	// The key before a rotation from its file as well.
	old := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	t.Setenv("UNDERDOC_SECRET_KEY_OLD", "")
	t.Setenv("UNDERDOC_SECRET_KEY_OLD_FILE", secretFile(t, old+"\n"))
	if keys, err := vaultKeys(); err != nil || !keys.Rotating() {
		t.Errorf("the old key from its file: %v", err)
	}
	t.Setenv("UNDERDOC_SECRET_KEY_OLD", old)
	if _, err := vaultKeys(); err == nil || !strings.Contains(err.Error(), "both set") {
		t.Errorf("the old key twice: %v", err)
	}
	t.Setenv("UNDERDOC_SECRET_KEY_OLD", "")
	t.Setenv("UNDERDOC_SECRET_KEY_OLD_FILE", "")
	t.Setenv("UNDERDOC_SECRET_KEY_FILE", secretFile(t, "not a key"))
	if _, err := vaultKeys(); err == nil {
		t.Error("a file that holds no key is taken")
	}

	// The address of the database from its file: the command reaches for that database (nothing listens there), instead
	// of saying there is none.
	t.Setenv("UNDERDOC_SECRET_KEY_FILE", "")
	t.Setenv("UNDERDOC_DATABASE_URL", "")
	t.Setenv("UNDERDOC_MIGRATE_DATABASE_URL", "")
	t.Setenv("UNDERDOC_DATABASE_URL_FILE", secretFile(t, "postgres://underdoc_app@127.0.0.1:1/underdoc?sslmode=disable&connect_timeout=2\n"))
	t.Setenv("UNDERDOC_MIGRATE_DATABASE_URL_FILE", secretFile(t, "postgres://underdoc@127.0.0.1:1/underdoc?sslmode=disable&connect_timeout=2\n"))
	var out, errOut bytes.Buffer
	if code := run([]string{"tenant", "add", "acme", "Acme"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "database") ||
		strings.Contains(errOut.String(), "no database") {
		t.Errorf("tenant add with the address in a file: exit %d, %q", code, errOut.String())
	}

	dir := t.TempDir()
	behindHeaderGate(t)
	t.Setenv("UNDERDOC_ADDR", freeAddr(t))
	t.Setenv("UNDERDOC_HEALTH_ADDR", freeAddr(t))
	t.Setenv("UNDERDOC_DATABASE_URL_FILE", "")
	t.Setenv("UNDERDOC_MIGRATE_DATABASE_URL_FILE", "")
	for _, name := range []string{"UNDERDOC_DATABASE_URL", "UNDERDOC_MIGRATE_DATABASE_URL", "UNDERDOC_SECRET_KEY"} {
		t.Run(name+" twice", func(t *testing.T) {
			t.Setenv(name, "postgres://underdoc@127.0.0.1:1/underdoc")
			t.Setenv(name+"_FILE", secretFile(t, "postgres://underdoc@127.0.0.1:1/underdoc"))
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := serve(ctx, dir, io.Discard); err == nil || !strings.Contains(err.Error(), name+"_FILE are both set") {
				t.Errorf("serve: %v", err)
			}
			// The commands as well: rekey reads the key first, tenant add the database.
			command := []string{"tenant", "add", "acme", "Acme"}
			if name == "UNDERDOC_SECRET_KEY" {
				command = []string{"rekey"}
			}
			out.Reset()
			errOut.Reset()
			if code := run(command, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "both set") {
				t.Errorf("%s: exit %d, %q", command[0], code, errOut.String())
			}
		})
	}
}

// TestOneAddressOfTheDatabaseStops: since T-157 the pool and the migrations connect as two roles. One address without
// the other, or a pool that logs in with rights (the setup of one address before), stops the server and the commands and
// says how to move.
func TestOneAddressOfTheDatabaseStops(t *testing.T) {
	behindHeaderGate(t)
	t.Setenv("UNDERDOC_ADDR", freeAddr(t))
	t.Setenv("UNDERDOC_HEALTH_ADDR", freeAddr(t))
	urls := pgtest.URL(t)
	for _, c := range []struct {
		what         string
		app, migrate string
		says         string
	}{
		{"the application alone", urls.App, "", "two addresses"},
		{"the migrations alone", "", urls.Migrate, "two addresses"},
		{"the old address for both", urls.Migrate, urls.Migrate, db.ErrRights.Error()},
	} {
		t.Run(c.what, func(t *testing.T) {
			useDatabase(t, db.URLs{App: c.app, Migrate: c.migrate})
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := serve(ctx, t.TempDir(), io.Discard)
			if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), switchRoles) {
				t.Errorf("serve: %v", err)
			}
			var out, errOut bytes.Buffer
			if code := run([]string{"tenant", "add", "acme", "Acme"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), switchRoles) {
				t.Errorf("tenant add: exit %d, %q", code, errOut.String())
			}
		})
	}
}
