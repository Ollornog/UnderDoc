// SPDX-License-Identifier: MIT

package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadSkill: no setting, no skill; a whole skill is read; anything less stops the start and names the setting.
func TestReadSkill(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	t.Setenv(skillDirEnv, "")
	if s, err := readSkill(log); s != nil || err != nil {
		t.Errorf("without the setting: %+v, %v", s, err)
	}
	dir := t.TempDir()
	t.Setenv(skillDirEnv, dir)
	if _, err := readSkill(log); err == nil || !strings.HasPrefix(err.Error(), "UNDERDOC_SKILL_DIR: ") {
		t.Errorf("an empty folder: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: wiki\nversion: 1\n---\nx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := readSkill(log); err != nil || s == nil || s.Name != "wiki" || s.Version != "1" {
		t.Errorf("a skill: %+v, %v", s, err)
	}
}
