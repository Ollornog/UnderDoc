// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"strconv"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// readListTrashDays reads how many days a deleted row or field of a list stays in the trash of the list (T-184,
// docs/lists.md). Without the variable it is db.DefaultListTrashDays.
func readListTrashDays() (int, error) {
	n, err := strconv.Atoi(env("UNDERDOC_LIST_TRASH_DAYS", strconv.Itoa(db.DefaultListTrashDays)))
	if err != nil || n < 1 || n > 100000 {
		return 0, fmt.Errorf("UNDERDOC_LIST_TRASH_DAYS: a number of days from 1 is expected, like %d", db.DefaultListTrashDays)
	}
	return n, nil
}
