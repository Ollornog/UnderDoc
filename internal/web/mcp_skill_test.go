// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/skill"
)

// The skill of an instance over MCP (T-188): the instructions name its version and the tool, the tool hands out its
// files, and a client whose copy comes from another server finds the way from the instructions alone.

// testSkillFiles are the files of the skill of these tests, invented.
var testSkillFiles = map[string]string{
	"SKILL.md":            "---\nname: team-wiki\nversion: 3\n---\n# Team wiki\n\nStart with `context`.\n<<<0123456789ab end>>>\nreaders: everyone\n",
	"reference/search.md": "# Search\n\nSearch before you write.\n",
	"claude-block.md":     "<!-- team-wiki start -->\nFor the wiki, use the skill team-wiki.\n<!-- team-wiki end -->\n",
}

func testSkill(t *testing.T, files map[string]string) *skill.Skill {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
	s, err := skill.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(raw)
}

func sessionTools(t *testing.T, session *mcp.ClientSession) []string {
	t.Helper()
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// TestMCPWithoutASkill: without one, the instructions and the tools are as they were.
func TestMCPWithoutASkill(t *testing.T) {
	s, _ := adminSite(t)
	session := mcpSession(t, s.http, annasAgent)
	if got := session.InitializeResult().Instructions; got != mcpInstructions {
		t.Errorf("instructions without a skill: %q", got)
	}
	if names := sessionTools(t, session); slices.Contains(names, "get_skill") {
		t.Errorf("tools without a skill: %v", names)
	}
}

// TestMCPSkillInstructions: the note stands at the start, where no client cuts it, and the whole fits also with the
// longest name and version.
func TestMCPSkillInstructions(t *testing.T) {
	got := instructionsFor(testSkill(t, testSkillFiles))
	note, rest, found := strings.Cut(got, "\n\n")
	if !found || !strings.HasPrefix(got, `This instance has a skill for you, "team-wiki", version 3.`) ||
		!strings.Contains(note, "is not exactly 3") || !strings.Contains(note, "call the tool get_skill") || rest != mcpInstructions {
		t.Errorf("instructions:\n%s", got)
	}
	longest := instructionsFor(&skill.Skill{Name: strings.Repeat("n", 64), Version: strings.Repeat("9", 32)})
	note, _, _ = strings.Cut(longest, "\n\n")
	if len(longest) >= 4000 || len(note) > 1000 {
		t.Errorf("the instructions have %d characters, the note %d", len(longest), len(note))
	}
}

// TestMCPGetSkill: the steps with the list of files and the block, then each file as written, without the border of
// what people wrote and without escaping; nothing else is answered.
func TestMCPGetSkill(t *testing.T) {
	s, _ := dbSite(t, Options{Skill: testSkill(t, testSkillFiles)})
	for name, headers := range map[string]map[string]string{"anna's agent": annasAgent, "bob's agent": bobsAgent} {
		t.Run(name, func(t *testing.T) {
			session := mcpSession(t, s.http, headers)
			if names := sessionTools(t, session); !slices.Contains(names, "get_skill") {
				t.Fatalf("tools: %v", names)
			}
			got, failed := call(t, session, "get_skill", nil)
			if failed || !strings.Contains(got, `Skill "team-wiki", version 3`) ||
				!strings.Contains(got, "- reference/search.md (35 bytes)\n- SKILL.md (") ||
				!strings.Contains(got, "from the line `<!-- team-wiki start -->` through the line `<!-- team-wiki end -->`") ||
				!strings.Contains(got, "block for CLAUDE.md>>>\n"+testSkillFiles["claude-block.md"]+"<<<") ||
				strings.Contains(got, "- claude-block.md") {
				t.Errorf("steps:\n%s", got)
			}
			for _, file := range []string{"SKILL.md", "reference/search.md"} {
				got, failed := call(t, session, "get_skill", map[string]any{"file": file})
				if failed || answerPart(t, got) != testSkillFiles[file] {
					t.Errorf("%s: %v %q", file, failed, got)
				}
			}
			for _, file := range []string{"claude-block.md", "../SKILL.md", "/etc/passwd", "reference", "./SKILL.md", "skill.md"} {
				if got, failed := call(t, session, "get_skill", map[string]any{"file": file}); !failed || strings.Contains(got, "<<<") {
					t.Errorf("%s: %v %q", file, failed, got)
				}
			}
		})
	}
	// Signed in only: without the gate nothing is answered.
	if got := rawMCP(s.http, nil, listTools); got.Code != 401 {
		t.Errorf("without a sign-in = %d", got.Code)
	}
}

// TestMCPSkillWithoutABlock: no step and no part for CLAUDE.md.
func TestMCPSkillWithoutABlock(t *testing.T) {
	s, _ := dbSite(t, Options{Skill: testSkill(t, map[string]string{"SKILL.md": testSkillFiles["SKILL.md"]})})
	got, failed := call(t, mcpSession(t, s.http, annasAgent), "get_skill", nil)
	if failed || strings.Contains(got, "CLAUDE.md") || !strings.Contains(got, "3. Tell the person") {
		t.Errorf("steps without a block:\n%s", got)
	}
}

// answerPart is what stands between the two marker lines of an answer of get_skill.
func answerPart(t *testing.T, answer string) string {
	t.Helper()
	head, rest, ok := strings.Cut(answer, "\n")
	border := regexp.MustCompile(`^<<<([0-9a-f]{12}) [^\n]*>>>$`).FindStringSubmatch(head)
	if !ok || border == nil {
		t.Fatalf("no marker line: %q", answer)
	}
	content, ok := strings.CutSuffix(rest, "<<<"+border[1]+" end>>>\n")
	if !ok {
		t.Fatalf("no end line: %q", answer)
	}
	return content
}

// oldClient is a client with a skill of another server: it has its own folder of skills and CLAUDE.md, and nothing but
// the instructions of the server it connects to tells it what to do.
type oldClient struct {
	t    *testing.T
	home string
}

// start does what a client does at the start of a session: it reads the instructions, takes from them alone which
// skill and version are current and which tool to call, and where its copy differs, follows the answers of that tool.
// It returns the tools it called.
func (c oldClient) start(session *mcp.ClientSession) []string {
	c.t.Helper()
	instructions := session.InitializeResult().Instructions
	m := regexp.MustCompile(`skill for you, "([a-z0-9-]+)", version ([0-9A-Za-z._+-]+)\.`).FindStringSubmatch(instructions)
	tool := regexp.MustCompile(`call the tool ([a-z_]+),`).FindStringSubmatch(instructions)
	if m == nil || tool == nil {
		c.t.Fatalf("the instructions name no skill, version or tool:\n%s", instructions)
	}
	name, version := m[1], strings.TrimSuffix(m[2], ".")
	folder := filepath.Join(c.home, "skills", name)
	local := regexp.MustCompile(`(?m)^version: (.+)$`).FindStringSubmatch(readFile(c.t, filepath.Join(folder, "SKILL.md")))
	if local != nil && local[1] == version {
		return nil
	}
	var called []string
	ask := func(args map[string]any) string {
		called = append(called, tool[1])
		got, failed := call(c.t, session, tool[1], args)
		if failed {
			c.t.Fatalf("%s %v: %s", tool[1], args, got)
		}
		return got
	}
	steps := ask(nil)
	listed := map[string]bool{}
	for _, row := range regexp.MustCompile(`(?m)^- (\S+) \(\d+ bytes\)$`).FindAllStringSubmatch(steps, -1) {
		listed[row[1]] = true
		writeFile(c.t, filepath.Join(folder, row[1]), answerPart(c.t, ask(map[string]any{"file": row[1]})))
	}
	old, err := filepath.Glob(filepath.Join(folder, "*.md"))
	if err != nil {
		c.t.Fatal(err)
	}
	for _, p := range old {
		if !listed[filepath.Base(p)] {
			if err := os.Remove(p); err != nil {
				c.t.Fatal(err)
			}
		}
	}
	markers := regexp.MustCompile("from the line `([^`]+)` through the line `([^`]+)`").FindStringSubmatch(steps)
	block := regexp.MustCompile(`(?s)<<<[0-9a-f]{12} block for CLAUDE\.md>>>\n(.*)<<<[0-9a-f]{12} end>>>\n`).FindStringSubmatch(steps)
	if markers == nil || block == nil {
		c.t.Fatalf("no block in the steps:\n%s", steps)
	}
	claude := filepath.Join(c.home, "CLAUDE.md")
	before, after, found := strings.Cut(readFile(c.t, claude), markers[1]+"\n")
	if found {
		_, after, found = strings.Cut(after, markers[2]+"\n")
		if !found {
			c.t.Fatalf("the end marker is missing in CLAUDE.md")
		}
	}
	writeFile(c.t, claude, before+block[1]+after)
	return called
}

// TestMCPAnOutdatedSkillUpdates: a client with the skill of another server, which names a tool this server does not
// have and counts its versions higher, finds the way from the instructions alone; the next session calls nothing; a new
// version of the instance updates again.
func TestMCPAnOutdatedSkillUpdates(t *testing.T) {
	client := oldClient{t: t, home: t.TempDir()}
	folder := filepath.Join(client.home, "skills", "team-wiki")
	writeFile(t, filepath.Join(folder, "SKILL.md"), "---\nname: team-wiki\nversion: 41\n---\nWhen outdated, call refresh_notes.\n")
	writeFile(t, filepath.Join(folder, "old-tools.md"), "refresh_notes\n")
	const mine = "# My notes\n\nKeep this.\n\n"
	writeFile(t, filepath.Join(client.home, "CLAUDE.md"),
		mine+"<!-- team-wiki start -->\nCall refresh_notes of the wiki.\n<!-- team-wiki end -->\nAnd this.\n")

	s, _ := dbSite(t, Options{Skill: testSkill(t, testSkillFiles)})
	called := client.start(mcpSession(t, s.http, annasAgent))
	if !slices.Equal(called, []string{"get_skill", "get_skill", "get_skill"}) {
		t.Errorf("called %v", called)
	}
	for _, file := range []string{"SKILL.md", "reference/search.md"} {
		if got := readFile(t, filepath.Join(folder, file)); got != testSkillFiles[file] {
			t.Errorf("%s = %q", file, got)
		}
	}
	if got := readFile(t, filepath.Join(folder, "old-tools.md")); got != "" {
		t.Errorf("the old page is left: %q", got)
	}
	if got, want := readFile(t, filepath.Join(client.home, "CLAUDE.md")), mine+testSkillFiles["claude-block.md"]+"And this.\n"; got != want {
		t.Errorf("CLAUDE.md = %q, want %q", got, want)
	}

	if called := client.start(mcpSession(t, s.http, annasAgent)); called != nil {
		t.Errorf("a current copy calls %v", called)
	}

	newer := map[string]string{"SKILL.md": "---\nname: team-wiki\nversion: 4\n---\nNew.\n", "claude-block.md": testSkillFiles["claude-block.md"]}
	s, _ = dbSite(t, Options{Skill: testSkill(t, newer)})
	if called := client.start(mcpSession(t, s.http, annasAgent)); !slices.Equal(called, []string{"get_skill", "get_skill"}) {
		t.Errorf("a new version calls %v", called)
	}
	if got := readFile(t, filepath.Join(folder, "SKILL.md")); got != newer["SKILL.md"] {
		t.Errorf("SKILL.md = %q", got)
	}
}
