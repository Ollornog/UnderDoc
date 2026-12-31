// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/Ollornog/UnderDoc/internal/skill"
)

// The skill the MCP server hands its agents (T-188, docs/mcp.md), from the environment:
//
//	UNDERDOC_SKILL_DIR  a folder with SKILL.md, its pages and, if wanted, claude-block.md, outside the repository
//	                    (none: no skill)
//
// It is read at the start; a changed skill needs a restart.
const skillDirEnv = "UNDERDOC_SKILL_DIR"

// readSkill reads the skill, nil without the setting. A folder that does not hold a whole skill stops the start: agents
// would be handed half of it.
func readSkill(log *slog.Logger) (*skill.Skill, error) {
	dir := os.Getenv(skillDirEnv)
	if dir == "" {
		return nil, nil
	}
	s, err := skill.Load(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", skillDirEnv, err)
	}
	log.Info("skill for agents", slog.String("name", s.Name), slog.String("version", s.Version), slog.Int("files", len(s.Files)))
	return s, nil
}
