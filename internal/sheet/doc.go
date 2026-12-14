// SPDX-License-Identifier: MIT

// Package sheet is UnderDoc's side of spreadsheets as tables (ADR-31). Reading, the model of a workbook, number formats,
// the grid and CSV come from the library gridport (gridport/ in this repository); here stay what belongs to UnderDoc:
// the cache of what was read beside the blob (derived, ADR-28), the grid as a table of C22, the anchors that find a
// range again when its file changes, and the text for the search.
package sheet
