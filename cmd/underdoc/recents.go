// SPDX-License-Identifier: MIT

package main

import (
	"fmt"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// readRecentsMode reads whether the instance keeps lists of what people viewed (T-225,
// docs/log-and-co-determination.md): off, optin or on. Without the variable it is optin.
func readRecentsMode() (db.RecentsMode, error) {
	switch mode := db.RecentsMode(env("UNDERDOC_RECENTS", string(db.RecentsOptIn))); mode {
	case db.RecentsOff, db.RecentsOptIn, db.RecentsOn:
		return mode, nil
	default:
		return "", fmt.Errorf("UNDERDOC_RECENTS: %q is none of off, optin and on", mode)
	}
}
