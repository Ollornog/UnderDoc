// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/vault"
)

// The secrets of the server come from a variable or from a file (T-130, docs/secrets.md): NAME holds the value, NAME_FILE
// names a file that holds it and nothing else, as a Docker secret or a file of mode 0600 next to the stack does. Both
// set stop the start, since one of them would be forgotten; an empty one counts as not set (compose passes ${NAME:-}).
// What is in a file is never named in an error, only the path.

const (
	databaseURLEnv = "UNDERDOC_DATABASE_URL"
	migrateURLEnv  = "UNDERDOC_MIGRATE_DATABASE_URL"
	fileSuffix     = "_FILE"
)

// secretSetting reads the secret name from its variable or from the file of name_FILE; "" when neither is set.
func secretSetting(name string) (string, error) {
	value, file := os.Getenv(name), os.Getenv(name+fileSuffix)
	switch {
	case value != "" && file != "":
		return "", fmt.Errorf("%s and %s%s are both set: set one of them", name, name, fileSuffix)
	case file == "":
		return value, nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("%s%s: %s cannot be read", name, fileSuffix, file)
	}
	secret := strings.TrimSpace(string(raw))
	if secret == "" || strings.ContainsFunc(secret, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return "", fmt.Errorf("%s%s: the file %s does not hold one value and nothing else", name, fileSuffix, file)
	}
	return secret, nil
}

// switchRoles is how a setup of one address moves to two (T-157, docs/secrets.md#two-roles-of-the-database).
const switchRoles = "set " + migrateURLEnv + " to the old URL and " + databaseURLEnv + " to a LOGIN role without rights"

// databaseURLs are the addresses of PostgreSQL (T-157): the role of the pool from UNDERDOC_DATABASE_URL or
// UNDERDOC_DATABASE_URL_FILE, the owner that migrates from UNDERDOC_MIGRATE_DATABASE_URL or its _FILE. Neither is no
// database; one without the other stops the start, since an address alone is the setup before T-157, whose pool could
// switch off what guards the tables.
func databaseURLs() (db.URLs, error) {
	app, err := secretSetting(databaseURLEnv)
	if err != nil {
		return db.URLs{}, err
	}
	migrate, err := secretSetting(migrateURLEnv)
	if err != nil {
		return db.URLs{}, err
	}
	if (app == "") != (migrate == "") {
		return db.URLs{}, fmt.Errorf("the database needs two addresses, one for the application and one for the migrations: %s", switchRoles)
	}
	return db.URLs{App: app, Migrate: migrate}, nil
}

// openDB opens the database and tells how to move to two roles when the role of the application has rights.
func openDB(ctx context.Context, urls db.URLs) (*db.DB, error) {
	database, err := db.Open(ctx, urls)
	if errors.Is(err, db.ErrRights) {
		return nil, fmt.Errorf("database: %w (%s)", err, switchRoles)
	}
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	return database, nil
}

// vaultKeys is the key that seals secrets, from UNDERDOC_SECRET_KEY or UNDERDOC_SECRET_KEY_FILE, with the key before a
// rotation from UNDERDOC_SECRET_KEY_OLD or UNDERDOC_SECRET_KEY_OLD_FILE, until underdoc rekey ran.
func vaultKeys() (*vault.Vault, error) {
	key, err := secretSetting(vault.KeyEnv)
	if err != nil {
		return nil, err
	}
	old, err := secretSetting(vault.OldKeyEnv)
	if err != nil {
		return nil, err
	}
	return vault.NewRotating(key, old)
}
