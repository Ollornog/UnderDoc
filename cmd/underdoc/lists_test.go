// SPDX-License-Identifier: MIT

package main

import "testing"

// TestListTrashDays: 30 without the variable, any whole number of days from 1; everything else stops the start, so a
// typing error never empties the trash of lists early.
func TestListTrashDays(t *testing.T) {
	for value, want := range map[string]int{"": 30, "1": 1, "90": 90} {
		t.Setenv("UNDERDOC_LIST_TRASH_DAYS", value)
		if days, err := readListTrashDays(); err != nil || days != want {
			t.Errorf("%q: %d %v", value, days, err)
		}
	}
	for _, value := range []string{"0", "-1", "30d", "1.5", "100001"} {
		t.Setenv("UNDERDOC_LIST_TRASH_DAYS", value)
		if days, err := readListTrashDays(); err == nil {
			t.Errorf("%q was taken as %d", value, days)
		}
	}
}
