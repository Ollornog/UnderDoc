// SPDX-License-Identifier: MIT

package netplan

import "slices"

// The views of a plan of several sites: an overview of the sites and the tunnels between them, and one view per site.

// Sites are the IDs of the sites of compared tables, in their order.
func Sites(tables []Table) []string {
	var out []string
	for _, t := range tables {
		if t.Key == TableSites {
			for _, r := range t.Rows {
				out = append(out, r.Cells[0])
			}
		}
	}
	return out
}

// Overview keeps the sites and the tunnels.
func Overview(tables []Table) []Table {
	return slices.DeleteFunc(slices.Clone(tables), func(t Table) bool { return t.Key != TableSites && t.Key != TableTunnels })
}

// Only keeps the rows of one site: its own, and the tunnels that end there. Every table but the tunnels has the site in
// its first cell, the sites table their ID.
func Only(tables []Table, site string) []Table {
	var out []Table
	for _, t := range tables {
		kept := Table{Key: t.Key, Head: t.Head}
		for _, r := range t.Rows {
			if t.Key == TableTunnels && (r.Cells[1] == site || r.Cells[2] == site) || t.Key != TableTunnels && r.Cells[0] == site {
				kept.Rows = append(kept.Rows, r)
			}
		}
		if len(kept.Rows) > 0 {
			out = append(out, kept)
		}
	}
	return out
}
