// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// Finding N10 of B-12: a reordering of a page someone moved away meanwhile is not done again as a move back. It answers
// 409 and says where to reorder it.
func TestAReorderingOfAPageMovedAwayIsAConflict(t *testing.T) {
	h := &handler{log: slog.New(slog.DiscardHandler)}
	rec := httptest.NewRecorder()
	if !h.failed(rec, fmt.Errorf("move: %w", db.ErrMovedElsewhere), "move") || rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "where it lies now") {
		t.Errorf("a reordering of a page moved away = %d %s", rec.Code, rec.Body.String())
	}
}
