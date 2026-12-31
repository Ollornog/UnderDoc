// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"slices"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/transfer"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// keepUnrouted leaves out the old addresses of a wiki that a route of UnderDoc answers (T-192): the route would always
// come first, so the import and its dry run name each and keep none.
func keepUnrouted(read *transfer.WikiImport) error {
	if len(read.Set.Addresses) == 0 {
		return nil
	}
	policy, err := module.ParsePolicy("", pluginModules()...)
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(read.Set.Addresses))
	for _, a := range read.Set.Addresses {
		if !slices.Contains(paths, a.Path) {
			paths = append(paths, a.Path)
		}
	}
	routed, err := web.RoutedPaths(web.Options{Modules: policy, Plugins: plugins}, paths)
	if err != nil {
		return err
	}
	for _, p := range routed {
		read.Warnings = append(read.Warnings, fmt.Sprintf("%s: %s: a route of UnderDoc answers it, it is left out", transfer.WikiAddresses, p))
	}
	read.Set.Addresses = slices.DeleteFunc(read.Set.Addresses, func(a db.OldAddress) bool { return slices.Contains(routed, a.Path) })
	return nil
}
