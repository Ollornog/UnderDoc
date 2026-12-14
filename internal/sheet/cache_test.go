// SPDX-License-Identifier: MIT

package sheet

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/gridport"
)

// dirBlobs is a content store in a folder: blobs by their name, derived files beside them.
type dirBlobs struct{ dir string }

func (b dirBlobs) Open(_, sha string) (*os.File, error) { return os.Open(filepath.Join(b.dir, sha)) }
func (b dirBlobs) DerivedPath(_, name string) (string, error) {
	return filepath.Join(b.dir, "derived-"+name), nil
}
func (b dirBlobs) WriteDerived(_, name string, content []byte) error {
	return os.WriteFile(filepath.Join(b.dir, "derived-"+name), content, 0o600)
}

// TestTheSheetOfACSVIsNamedAfterItsFile: two files with the same bytes share their blob. The one sheet of a CSV carries
// the name of the file it is read for, never the name of the other file, and the same bytes read as TSV are split at
// tabs, not taken from what was read as CSV.
func TestTheSheetOfACSVIsNamedAfterItsFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "blob"), []byte("a,b\tc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := NewCache(dirBlobs{dir}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	first, err := c.Workbook(ctx, "t", "blob", gridport.TypeCSV, "salaries of the board.csv")
	if err != nil || first.Sheets[0].Name != "salaries of the board" {
		t.Fatalf("first: %v %+v", err, first)
	}
	other, err := c.Workbook(ctx, "t", "blob", gridport.TypeCSV, "plain.csv")
	if err != nil || other.Sheets[0].Name != "plain" {
		t.Errorf("the other file of the same bytes: %v %+v", err, other.Sheets)
	}
	if first.Sheets[0].Name != "salaries of the board" {
		t.Errorf("the first file renamed: %+v", first.Sheets)
	}
	// From what was kept on disk, too.
	fresh := NewCache(dirBlobs{dir}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if again, err := fresh.Workbook(ctx, "t", "blob", gridport.TypeCSV, "plain.csv"); err != nil || again.Sheets[0].Name != "plain" {
		t.Errorf("from disk: %v %+v", err, again.Sheets)
	}
	tsv, err := c.Workbook(ctx, "t", "blob", gridport.TypeTSV, "plain.tsv")
	if err != nil || len(tsv.Sheets[0].Rows) != 1 || len(tsv.Sheets[0].Rows[0].Cells) != 2 || tsv.Sheets[0].Rows[0].Cells[0].Value != "a,b" {
		t.Errorf("as TSV: %v %+v", err, tsv.Sheets)
	}
}

// TestTheCacheIsBoundedBySize: the cache counts what its workbooks take and drops the oldest past its size, whatever
// their count; the newest stays even when it alone is larger, and an entry kept again is counted once (B-2).
func TestTheCacheIsBoundedBySize(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dirBlobs{dir}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if c.maxBytes != CacheBytes || CacheBytes > 512<<20 {
		t.Fatalf("the cache may keep %d bytes", c.maxBytes)
	}
	// Each blob is a CSV of about 300 KiB of text; the cache may keep about 1 MiB.
	c.maxBytes = 1 << 20
	ctx := context.Background()
	for i := range 5 {
		var b strings.Builder
		for r := range 3000 {
			fmt.Fprintf(&b, "%d,%s\n", r, strings.Repeat(string(rune('a'+i)), 100))
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprint("blob", i)), []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Workbook(ctx, "t", fmt.Sprint("blob", i), gridport.TypeCSV, "x.csv"); err != nil {
			t.Fatal(err)
		}
	}
	c.mu.Lock()
	kept, held := slices.Clone(c.order), c.bytes
	sum := 0
	for _, k := range kept {
		sum += c.entries[k].size
	}
	c.mu.Unlock()
	if len(kept) >= 5 || held > c.maxBytes || held != sum || kept[len(kept)-1] != "t/blob4-csv" {
		t.Errorf("kept %q, %d bytes (%d counted), at most %d", kept, held, sum, c.maxBytes)
	}
	if held < 512<<10 {
		t.Errorf("the cache keeps less than it may: %d bytes in %q", held, kept)
	}
	// The newest stays, larger than all the cache may keep; kept again, it is counted once.
	c.maxBytes = 1000
	big := &gridport.Workbook{Sheets: []gridport.Sheet{{Name: "S", Rows: []gridport.Row{{N: 1, Cells: []gridport.Cell{{Col: 1, Kind: gridport.Text, Value: strings.Repeat("x", 5000)}}}}}}}
	c.put("big", cached{wb: big})
	c.put("big", cached{wb: big})
	if c.mu.Lock(); len(c.order) != 1 || c.order[0] != "big" || c.bytes != big.MemoryEstimate() {
		t.Errorf("after a large one: %q, %d bytes", c.order, c.bytes)
	}
	c.mu.Unlock()
}

// TestAReasonTellsWhy: a file that cannot be read gives a sentence, a zip bomb its own one.
func TestAReasonTellsWhy(t *testing.T) {
	if got := reasonOf(fmt.Errorf("x: %w", gridport.ErrBomb)); !strings.Contains(got, "unpacks to far more") {
		t.Errorf("a bomb: %q", got)
	}
	if got := reasonOf(&gridport.LimitError{What: "sheets", Limit: 256}); !strings.Contains(got, "more than 256 sheets") {
		t.Errorf("a limit: %q", got)
	}
	if got := reasonOf(gridport.ErrUnreadable); got != gridport.ErrUnreadable.Error() {
		t.Errorf("broken: %q", got)
	}
}
