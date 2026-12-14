// SPDX-License-Identifier: MIT

package files

import (
	"archive/zip"
	"bytes"
	"fmt"
	"runtime"
	"testing"
)

// TestOfficeTextCountsPartsFirst: an Office file with a directory of 200000 parts is refused before Go's reader holds
// them all (the count is gridport.ZipParts, tested there).
func TestOfficeTextCountsPartsFirst(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for i := range 200_000 {
		if _, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprint(i), Method: zip.Store}); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := read(t, buf.Bytes(), "application/vnd.oasis.opendocument.text")
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("read")
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > 8<<20 {
		t.Errorf("200000 parts allocated %d MiB before they were refused", n>>20)
	}
}
