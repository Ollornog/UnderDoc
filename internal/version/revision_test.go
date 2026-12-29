// SPDX-License-Identifier: MIT

package version

import (
	"runtime/debug"
	"testing"
)

func TestRevision(t *testing.T) {
	built := func(pairs ...string) *debug.BuildInfo {
		info := &debug.BuildInfo{}
		for i := 0; i < len(pairs); i += 2 {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: pairs[i], Value: pairs[i+1]})
		}
		return info
	}
	for name, c := range map[string]struct {
		set  string
		info *debug.BuildInfo
		want string
	}{
		"set by the build":     {"0123abc", built("vcs.revision", "fedcba9"), "0123abc"},
		"recorded by go build": {"", built("vcs.revision", "fedcba9", "vcs.modified", "false"), "fedcba9"},
		"with changes":         {"", built("vcs.revision", "fedcba9", "vcs.modified", "true"), "fedcba9-modified"},
		"nothing recorded":     {"", built("vcs.modified", "true"), "unknown"},
		"no build info":        {"", nil, "unknown"},
	} {
		if got := revision(c.set, c.info); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
