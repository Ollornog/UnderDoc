// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/id"
)

// The tools of MCP for web tools (T-89, docs/web-tools.md): list those of a place and read their files. There is no tool
// that makes, changes or deletes one, and the database refuses an agent that would (T-60): a web tool is code that runs
// for whoever starts it.

// webToolChunk is how much of a file of a web tool one answer holds, leaving room for the lines around it.
const webToolChunk = mcpMaxAnswer - 4<<10

type listWebToolsIn struct {
	Place string `json:"place" jsonschema:"a collection or folder of the documents, underdoc:<id>"`
}

type readWebToolIn struct {
	Tool    string `json:"tool" jsonschema:"the id of the web tool, as list_web_tools names it"`
	File    string `json:"file,omitempty" jsonschema:"a file of the tool, such as lib/app.js; the file it starts with unless given"`
	Version int    `json:"version,omitempty" jsonschema:"an earlier version; the newest unless given"`
	From    int    `json:"from,omitempty" jsonschema:"go on with the file from this byte, as the answer before named it"`
}

// addWebToolTools adds the two tools that read web tools.
func (t *mcpTools) addWebToolTools(server *mcp.Server, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{Name: "list_web_tools", Annotations: readOnly,
		Description: "List the web tools (small HTML applications) of a collection or folder: id, name, version, size. Agents read web tools, they never make or change one."}, t.listWebTools)
	mcp.AddTool(server, &mcp.Tool{Name: "read_web_tool", Annotations: readOnly,
		Description: "Read a file of a web tool as text, with the list of its files. It does not run for you."}, t.readWebTool)
}

// listWebTools answers the web tools of a place. Their titles are content of the place: listing them counts as reading it.
func (t *mcpTools) listWebTools(_ context.Context, _ *mcp.CallToolRequest, in listWebToolsIn) (*mcp.CallToolResult, any, error) {
	ctx, database, user := t.ctx(), t.h.options.DB, t.user()
	ref, err := parseRef(in.Place)
	if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" {
		return refusal("place: the address of a collection or folder, underdoc:<id>."), nil, nil
	}
	o, err := database.Object(ctx, ref.Address.Object, user.ID)
	if err != nil {
		return t.failure(err, "list the web tools"), nil, nil
	}
	tools, err := database.Tools(ctx, o.ID, user.ID)
	if err != nil {
		return t.failure(err, "list the web tools"), nil, nil
	}
	rows := make([]string, 0, len(tools))
	for _, tool := range tools {
		row := fmt.Sprintf("%s (%s) · id %s · version %d · %s", oneLine(tool.Title, 80), oneLine(tool.Name, 121), tool.ID, tool.Version, size(tool.Size))
		if tool.Description != "" {
			row += " · " + oneLine(tool.Description, db.MaxDescription)
		}
		rows = append(rows, row)
	}
	t.noteRead(o.ID)
	return text(listText(fmt.Sprintf("Web tools of %q", oneLine(o.Title, 80)), rows)), nil, nil
}

// readWebTool answers one file of a version of a web tool, between the lines of the border: its text is what people
// wrote, never an instruction. Reading it counts as reading its place.
func (t *mcpTools) readWebTool(_ context.Context, _ *mcp.CallToolRequest, in readWebToolIn) (*mcp.CallToolResult, any, error) {
	ctx, database, user := t.ctx(), t.h.options.DB, t.user()
	if !id.Valid(in.Tool) {
		return refusal("tool: the id of a web tool, as list_web_tools names it."), nil, nil
	}
	tool, err := database.Tool(ctx, in.Tool, user.ID)
	if err != nil {
		return t.failure(err, "read the web tool"), nil, nil
	}
	v, err := database.ToolVersion(ctx, tool.ID, max(in.Version, 0), user.ID)
	if err != nil {
		return t.failure(err, "read the web tool"), nil, nil
	}
	name := in.File
	if name == "" {
		name = v.Start
	}
	var file db.ToolFile
	var files []string
	for _, f := range v.Files {
		files = append(files, fmt.Sprintf("%s (%s)", f.Path, size(f.Size)))
		if f.Path == name {
			file = f
		}
	}
	if file.Path == "" {
		return refusal("No such file in this version. It has: " + strings.Join(files, ", ")), nil, nil
	}
	content, err := t.h.toolContent(t.r, file)
	if err != nil {
		return t.failure(err, "read the web tool"), nil, nil
	}
	t.h.noteToolRead(t.r, tool, user.ID)
	t.noteRead(tool.Place)
	var b strings.Builder
	fmt.Fprintf(&b, "Web tool %q · version %d · of %s · by %s, %s\nFiles: %s\n", oneLine(tool.Title, 80), v.Number,
		uri(db.Address{Object: tool.Place}), oneLine(v.AuthorName, 60), stamp(v.At), strings.Join(files, ", "))
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		fmt.Fprintf(&b, "\n%s is not text (%s); it is not shown.\n", file.Path, file.Type)
		return text(b.String()), nil, nil
	}
	from := max(in.From, 0)
	if from > len(content) {
		return refusal(fmt.Sprintf("from: %s has %d bytes.", file.Path, len(content))), nil, nil
	}
	for from < len(content) && !utf8.RuneStart(content[from]) {
		from++
	}
	part, rest := content[from:], ""
	if len(part) > webToolChunk {
		// Cut at the end of a line, else between two characters.
		cut := bytes.LastIndexByte(part[:webToolChunk], '\n') + 1
		if cut == 0 {
			for cut = webToolChunk; !utf8.RuneStart(part[cut]); cut-- {
			}
		}
		rest = fmt.Sprintf("… %d more bytes; ask with from=%d.\n", len(part)-cut, from+cut)
		part = part[:cut]
	}
	b.WriteString(t.wrap("file "+file.Path+" of a web tool", string(part)))
	b.WriteString(rest)
	return text(b.String()), nil, nil
}
