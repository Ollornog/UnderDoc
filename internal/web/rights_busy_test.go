// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// A change of rights that waited too long for another one (B-10) is told as busy: 503 with Retry-After and the reason,
// never 500 "internal error", since nothing of it was made and the same request may simply go again.
func TestABusyChangeOfRightsSaysSo(t *testing.T) {
	h := &handler{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	w := httptest.NewRecorder()
	if !h.failed(w, fmt.Errorf("%w (canceling statement due to lock timeout)", db.ErrBusy), "owner") {
		t.Fatal("not told as an error")
	}
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "try again") {
		t.Errorf("a busy change: %d %q %s", w.Code, w.Header().Get("Retry-After"), w.Body.String())
	}
}
