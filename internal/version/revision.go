// SPDX-License-Identifier: MIT

package version

import "runtime/debug"

// Revision is the commit the binary was built from, set by a build that has no repository to read it from, as the one of
// the image (-ldflags "-X ...version.Revision=<commit>"). Empty otherwise.
var Revision string

// Rev names the source the binary was built from: Revision, else the commit go build recorded, marked "-modified" where
// the tree held changes, else "unknown". It tells an old binary apart from the current one, which the version of the
// release does not.
func Rev() string {
	info, _ := debug.ReadBuildInfo()
	return revision(Revision, info)
}

func revision(set string, info *debug.BuildInfo) string {
	if set != "" {
		return set
	}
	if info == nil {
		return "unknown"
	}
	commit, modified := "", ""
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision":
			commit = s.Value
		case s.Key == "vcs.modified" && s.Value == "true":
			modified = "-modified"
		}
	}
	if commit == "" {
		return "unknown"
	}
	return commit + modified
}
