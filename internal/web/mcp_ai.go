// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/ai"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// The AI for agents (T-138, ADR-44, docs/ai.md): the tool ask_ai asks the model of the tenant through the one way of the
// web (aiAnswer), as the agent of its person, so it reads only what the agent may read and its use is the person's,
// logged as an agent's. What the model answers is made from what people wrote: it stands inside the border (B-7), and
// every source it was given counts as read for the next write of the agent (T-38), cited or not.

type askAIIn struct {
	Question string `json:"question" jsonschema:"the question, at most 1000 characters"`
}

// addAITool adds ask_ai, for a server whose tenant has the module AI on.
func (t *mcpTools) addAITool(server *mcp.Server, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{Name: "ask_ai", Annotations: readOnly,
		Description: "Ask the AI of this workspace a question over what the person you act for may read: an answer made from " +
			"the best hits of their search, with the passages it was given as sources, by number and address. Every use counts " +
			"against the hour of the person; read the sources before you rely on it."}, t.askAI)
}

func (t *mcpTools) askAI(_ context.Context, _ *mcp.CallToolRequest, in askAIIn) (*mcp.CallToolResult, any, error) {
	answer, err := t.h.aiAnswer(t.r, in.Question)
	var failure *ai.Failure
	switch {
	case errors.Is(err, ai.ErrNotSetUp):
		return refusal("No AI model is set up in this workspace: an administrator sets one up in the browser."), nil, nil
	case errors.Is(err, ai.ErrQuestion), errors.Is(err, ai.ErrQuota):
		return refusal(capital(err.Error()) + "."), nil, nil
	case errors.As(err, &failure):
		return refusal(failure.Says), nil, nil
	case err != nil:
		return t.failure(err, "ask the AI"), nil, nil
	}
	if answer.Notice != "" {
		return text(answer.Notice), nil, nil
	}
	// What the model was given reached the agent through the answer: it counts as read, as the hits of a search do.
	seen := make([]string, 0, len(answer.Sources))
	for _, s := range answer.Sources {
		seen = append(seen, s.ID)
	}
	t.noteRead(seen...)
	var b strings.Builder
	b.WriteString("AI answer, made from what the person you act for may read; check it against its sources.\n")
	b.WriteString(t.wrap("AI answer", answer.Answer))
	b.WriteString("Sources (the passages the AI was given; titles are text people wrote):\n")
	for _, s := range answer.Sources {
		cited := ""
		if s.Cited {
			cited = " · cited"
		}
		fmt.Fprintf(&b, "[%d] %s %s%s\n", s.N, oneLine(s.Title, 80), aiSourceURI(s), cited)
	}
	return text(clip(b.String())), nil, nil
}

// aiSourceURI is the address of a source as the tools read it: an attachment as read_file_page reads it, with the page
// of its text the passage starts at (T-139), a page of a file by its page, a page of the documents by its block.
func aiSourceURI(s apiAISource) string {
	if s.Attachment != "" {
		if s.Page > 1 {
			return attachmentURI(s.ID, s.Attachment) + "#page=" + strconv.Itoa(s.Page)
		}
		return attachmentURI(s.ID, s.Attachment)
	}
	if s.Anchor != "" {
		return uri(db.Address{Object: s.ID}) + "#" + s.Anchor
	}
	return uri(db.Address{Object: s.ID})
}
