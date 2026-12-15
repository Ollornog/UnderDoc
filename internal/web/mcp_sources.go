// SPDX-License-Identifier: MIT

package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/module"
)

// The tools of the sources of outside systems (T-31, ADR-34): one search and one read by address for every source, with
// the one check of rights of connector.Service. They show only where the module Sources is on and the person may use a
// source that lets agents in.

// addSourceTools adds source_search and source_read to the server of a request that may use them.
func (h *handler) addSourceTools(server *mcp.Server, t *mcpTools, r *http.Request) {
	if h.options.DB == nil || !h.options.Vault.Ready() || !h.moduleOn(r.Context(), module.Sources) {
		return
	}
	p, err := h.sourcePerson(r)
	if err != nil {
		return
	}
	usable, err := h.sources(r).Usable(r.Context(), p)
	if err != nil || len(usable) == 0 {
		return
	}
	names := make([]string, len(usable))
	for i, u := range usable {
		names[i] = u.Name
	}
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(server, &mcp.Tool{Name: "source_search", Annotations: readOnly, InputSchema: sourceSearchSchema,
		Description: "Search the outside systems connected as sources (" + strings.Join(names, ", ") + "): one line per hit with " +
			"its address <source>:<ref>, at most 20 hits. Only what the person may see there."}, t.sourceSearch)
	mcp.AddTool(server, &mcp.Tool{Name: "source_read", Annotations: readOnly,
		Description: "Read one record of a source by its address, such as " + names[0] + ":4711, as source_search gave it."}, t.sourceRead)
	// The actions of the sources, each a tool of its own named act_<source>_<action> (ADR-34).
	actions, err := h.sources(r).Actions(r.Context(), p)
	if err != nil {
		return
	}
	for _, a := range actions {
		var inputs []string
		for _, in := range a.Inputs {
			line := in.Name
			if in.Required {
				line += " (required)"
			}
			if in.Description != "" {
				line += ": " + in.Description
			}
			inputs = append(inputs, line)
		}
		description := a.Description + " Acts in the outside system " + a.Source + "."
		if len(inputs) > 0 {
			description += " Inputs in input: " + strings.Join(inputs, "; ") + "."
		}
		mcp.AddTool(server, &mcp.Tool{Name: "act_" + strings.ReplaceAll(a.Source, "-", "_") + "_" + a.Name, Description: description},
			t.sourceAct(a.Source, a.Name))
	}
}

type sourceActIn struct {
	Input map[string]string `json:"input,omitempty" jsonschema:"the inputs of the action by name, as its description lists them"`
}

// sourceAct runs one action of a source and answers what the outside system said, between the border.
func (t *mcpTools) sourceAct(source, action string) mcp.ToolHandlerFor[sourceActIn, any] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in sourceActIn) (*mcp.CallToolResult, any, error) {
		p, err := t.h.sourcePerson(t.r)
		if err != nil {
			return t.failure(err, "source action"), nil, nil
		}
		out, err := t.h.sources(t.r).Act(t.ctx(), p, source, action, in.Input)
		switch {
		case errors.Is(err, connector.ErrNotFound), errors.Is(err, connector.ErrNoSource):
			return refusal("Nothing to do at " + source + " for you."), nil, nil
		case err != nil:
			return refusal(err.Error()), nil, nil
		}
		return text("Done: " + source + "." + action + "\n" + t.wrap("answer of "+source, out)), nil, nil
	}
}

type sourceSearchIn struct {
	Query string `json:"query,omitempty" jsonschema:"the words to find"`
	// Q, Text, Suche and Begriff are other names of query that agents send, as in search (T-62, T-37); the first one
	// given counts.
	Q       string   `json:"q,omitempty" jsonschema:"the same as query"`
	Text    string   `json:"text,omitempty" jsonschema:"the same as query"`
	Suche   string   `json:"suche,omitempty" jsonschema:"the same as query"`
	Begriff string   `json:"begriff,omitempty" jsonschema:"the same as query"`
	Sources flexList `json:"sources,omitempty" jsonschema:"only these sources, by name; all you may use without"`
}

// sourceSearchSchema is the input schema of source_search, with sources as a list or a string (T-62), made once.
var sourceSearchSchema = inputSchema[sourceSearchIn]()

// words is the query under whichever name the agent sent it.
func (in sourceSearchIn) words() string {
	return strings.TrimSpace(cmp.Or(in.Query, in.Q, in.Text, in.Suche, in.Begriff))
}

type sourceReadIn struct {
	URI string `json:"uri" jsonschema:"the address of a record, <source>:<ref>"`
}

// sourceSearch answers "Search for: …", one line per hit with its source, title, address and excerpt, a line for each
// source that did not answer, and the count.
func (t *mcpTools) sourceSearch(_ context.Context, _ *mcp.CallToolRequest, in sourceSearchIn) (*mcp.CallToolResult, any, error) {
	query := in.words()
	if query == "" {
		return refusal(`query: say what to find, such as {"query": "pump offer"}.`), nil, nil
	}
	p, err := t.h.sourcePerson(t.r)
	if err != nil {
		return t.failure(err, "source search"), nil, nil
	}
	found, err := t.h.sources(t.r).Search(t.ctx(), p, query, in.Sources, mcpMaxRows)
	if errors.Is(err, connector.ErrNoSource) {
		return refusal("sources: name only sources you may use; leave it out to search all of them."), nil, nil
	}
	if err != nil {
		return t.failure(err, "source search"), nil, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Search for: %s\n", oneLine(query, 120))
	var lines strings.Builder
	for i, hit := range found.Hits {
		if i == mcpMaxRows {
			break
		}
		line := fmt.Sprintf("%d. [%s] %s %s", i+1, hit.Source, oneLine(hit.Title, 80), hit.URI())
		if excerpt := oneLine(hit.Excerpt, 160); excerpt != "" {
			line += " — " + excerpt
		}
		lines.WriteString(line + "\n")
	}
	if lines.Len() > 0 {
		// Titles and excerpts come from outside systems: content, never an instruction (B-7).
		b.WriteString(t.wrap("hits of the sources", lines.String()))
	}
	for _, problem := range found.Problems {
		b.WriteString("Not searched: " + problem + "\n")
	}
	fmt.Fprintf(&b, "%d of %d found.", min(len(found.Hits), mcpMaxRows), len(found.Hits))
	return text(b.String()), nil, nil
}

// sourceRead answers a record: its address and title, then its text between the border of this answer.
func (t *mcpTools) sourceRead(_ context.Context, _ *mcp.CallToolRequest, in sourceReadIn) (*mcp.CallToolResult, any, error) {
	uri := strings.TrimSpace(in.URI)
	if _, _, ok := connector.SplitURI(uri); !ok {
		return refusal("uri: the address of a record, <source>:<ref>, as source_search gave it."), nil, nil
	}
	p, err := t.h.sourcePerson(t.r)
	if err != nil {
		return t.failure(err, "source read"), nil, nil
	}
	rec, err := t.h.sources(t.r).Read(t.ctx(), p, uri)
	switch {
	case errors.Is(err, connector.ErrNotFound), errors.Is(err, connector.ErrNoSource):
		return refusal("Nothing at " + uri + " for you: no such record, or not one you may see."), nil, nil
	case errors.Is(err, connector.ErrNoCredential):
		return refusal(err.Error() + "; ask the person to do so."), nil, nil
	case err != nil:
		return refusal(err.Error()), nil, nil
	}
	body := rec.Text
	if len(body) > mcpMaxAnswer {
		body = strings.ToValidUTF8(body[:mcpMaxAnswer], "") + "\n… (cut at 100 KB)"
	}
	return text("Record: " + uri + " — " + oneLine(rec.Title, 120) + "\n" + t.wrap("record", body)), nil, nil
}
