// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"slices"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
)

// areasOff are the areas of the objects of the core whose module, Documents or Files, is off or hidden for the person of
// ctx. The kinds of further modules are the business of kindsOff.
func (h *handler) areasOff(ctx context.Context) []string {
	var areas []string
	for _, s := range h.moduleStatesOf(ctx) {
		if s.On && !s.Hidden {
			continue
		}
		switch s.ID {
		case module.Documents:
			areas = append(areas, db.AreaDocs)
		case module.Files:
			areas = append(areas, db.AreaFiles)
		}
	}
	return areas
}

// leaveOutAreas narrows a search to what lies outside these areas, as far as the index can tell, so that its counts and
// its limit are right: files by the tops of their trees, documents by their types. What it cannot tell, leftOut does:
// the attachments of pages, and a hit whose top the reader may not know.
func (h *handler) leaveOutAreas(ctx context.Context, request *search.Request, areas []string) error {
	if slices.Contains(areas, db.AreaDocs) {
		request.Filters.NotTypes = append(request.Filters.NotTypes, search.TypePage, search.TypeFolder, search.TypeCollection, db.KindNotes)
	}
	if slices.Contains(areas, db.AreaFiles) {
		roots, err := h.options.DB.RootsOfArea(ctx, db.AreaFiles)
		if err != nil {
			return err
		}
		request.Filters.NotCollections = append(request.Filters.NotCollections, roots...)
	}
	return nil
}

// leftOut returns the hits that do not lie in one of these areas.
func (h *handler) leftOut(ctx context.Context, hits []search.Hit, areas []string) ([]search.Hit, error) {
	if len(areas) == 0 {
		return hits, nil
	}
	ids := make([]string, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.Object)
	}
	in, err := h.options.DB.CoreAreasOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(hits, func(hit search.Hit) bool { return slices.Contains(areas, in[hit.Object]) }), nil
}
