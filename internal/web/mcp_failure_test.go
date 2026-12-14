// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// A change that met another one at the same moment, or a reordering of a page moved elsewhere meanwhile (B-8, B-12),
// is no failure of UnderDoc: the agent reads what to do, try again or reorder where the page lies now, and nothing is
// logged as an error. It was "Internal error" with a line in the error log (follow-up of B-12).
func TestMCPSaysTryAgainAndMovedElsewhere(t *testing.T) {
	var logged bytes.Buffer
	tools := &mcpTools{h: &handler{log: slog.New(slog.NewTextHandler(&logged, nil))}}
	for err, want := range map[error]string{
		db.ErrTryAgain:                                  "try again",
		fmt.Errorf("move: %w", db.ErrTryAgain):          "try again",
		db.ErrMovedElsewhere:                            "moved it to another place meanwhile",
		fmt.Errorf("reorder: %w", db.ErrMovedElsewhere): "moved it to another place meanwhile",
	} {
		result := tools.failure(err, "move")
		said := result.Content[0].(*mcp.TextContent).Text
		if !result.IsError || !strings.Contains(said, want) || strings.Contains(said, "Internal error") {
			t.Errorf("%v answers %q", err, said)
		}
	}
	if logged.Len() > 0 {
		t.Errorf("logged: %s", logged.String())
	}
}
