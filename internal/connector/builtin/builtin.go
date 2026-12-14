// SPDX-License-Identifier: MIT

// Package builtin registers the kinds of connector that come with UnderDoc (T-31): the program imports it, and a build
// of one's own adds its private kinds the same way, by importing their packages.
package builtin

import (
	// Records written into the setting, no outside system.
	_ "github.com/Ollornog/UnderDoc/internal/connector/records"
	// A service of one's own that speaks the protocol of docs/connectors.md.
	_ "github.com/Ollornog/UnderDoc/internal/connector/remote"
)
