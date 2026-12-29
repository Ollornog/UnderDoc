// SPDX-License-Identifier: MIT

package main

import (
	"slices"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// plugins are the modules this binary adds to the built-in ones (ADR-38): a new module is one line here. A module only
// for tests is never in this list.
var plugins = []web.Plugin{}

// pluginModules are the modules of the plugins, for UNDERDOC_MODULES.
func pluginModules() []module.Module {
	out := make([]module.Module, len(plugins))
	for i, p := range plugins {
		out[i] = p.Module
	}
	return out
}

// learnKinds tells the database the kinds of every module of the binary, on or not, before anything writes: the web,
// the command line and an import alike (ADR-38).
func learnKinds() error {
	for _, m := range append(slices.Clone(module.All), pluginModules()...) {
		for _, k := range m.Kinds {
			if err := db.AddKinds(k.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
