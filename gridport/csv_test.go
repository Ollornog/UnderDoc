// SPDX-License-Identifier: MIT

package gridport

import (
	"context"
	"errors"
	"testing"
)

// unreadable is a file that must not be read: the size alone has to refuse it.
type unreadable struct{}

func (unreadable) ReadAt([]byte, int64) (int, error) { return 0, errors.New("read although too large") }

// TestATooLargeCSVIsRefusedUnread: a CSV or TSV larger than MaxUnpacked is refused by its size, before a byte of it is
// read into memory.
func TestATooLargeCSVIsRefusedUnread(t *testing.T) {
	for _, contentType := range []string{TypeCSV, TypeTSV} {
		_, err := Read(context.Background(), unreadable{}, MaxUnpacked+1, contentType, "big.csv")
		wantLimit(t, err, "bytes of text")
	}
	if _, err := Read(context.Background(), unreadable{}, MaxUnpacked, TypeCSV, "edge.csv"); !errors.Is(err, ErrUnreadable) {
		t.Errorf("a CSV at the limit is read: %v", err)
	}
}
