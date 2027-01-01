// SPDX-License-Identifier: MIT

package web

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// TestARefusalForAReviewedUseSaysWhy (B-88): it answers 403 and reaches an agent's tool as a refusal with the reason.
func TestARefusalForAReviewedUseSaysWhy(t *testing.T) {
	h := &handler{log: slog.New(slog.DiscardHandler)}

	answer := httptest.NewRecorder()
	h.failed(answer, db.ErrReviewedUse, "delete")
	if answer.Code != http.StatusForbidden || !strings.Contains(answer.Body.String(), "lies in a reviewed place") {
		t.Errorf("the browser's interface = %d %s", answer.Code, answer.Body.String())
	}

	result := (&mcpTools{h: h}).failure(db.ErrReviewedUse, "delete")
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !result.IsError || !strings.HasPrefix(content.Text, "Not allowed: ") || !strings.Contains(content.Text, "lies in a reviewed place") {
		t.Errorf("an agent is told %+v", result.Content[0])
	}
}
