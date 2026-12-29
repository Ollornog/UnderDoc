// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/vault"
)

// The secrets of the server come from a variable or from a file (T-130, docs/secrets.md): NAME holds the value, NAME_FILE
// names a file that holds it and nothing else, as a Docker secret or a file of mode 0600 next to the stack does. Both
// set stop the start, since one of them would be forgotten; an empty one counts as not set (compose passes ${NAME:-}).
// What is in a file is never named in an error, only the path.

const (
	databaseURLEnv = "UNDERDOC_DATABASE_URL"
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

// databaseURL is the address of PostgreSQL, from UNDERDOC_DATABASE_URL or UNDERDOC_DATABASE_URL_FILE.
func databaseURL() (string, error) { return secretSetting(databaseURLEnv) }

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
