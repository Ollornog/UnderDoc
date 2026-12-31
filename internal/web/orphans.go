// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The administrators of a tenant see what lies alive below something in the trash, as deletions before B-13 could leave
// it, and put it into the trash after its place (T-52). The command line does the same: underdoc trash repair.

type orphansView struct {
	Version string
	Title   string
	Tenant  string
	Error   string
	Notice  string
	Orphans []db.Orphan
}

func (h *handler) orphansPage(w http.ResponseWriter, r *http.Request, status int, notice, failure string) {
	list, err := h.options.DB.Orphans(r.Context())
	if err != nil {
		h.failedPage(w, err, "the trash")
		return
	}
	h.page(w, r, status, "admin-trash", orphansView{Version: h.assetVersion, Title: "The trash", Tenant: h.tenantName(r.Context()),
		Notice: notice, Error: failure, Orphans: list})
}

// adminTrash shows the administrators of the tenant what lies alive below something in the trash.
func (h *handler) adminTrash(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) {
		return
	}
	h.orphansPage(w, r, http.StatusOK, "", "")
}

// repairTrash puts it into the trash; the database logs each with the administrator who did it.
func (h *handler) repairTrash(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) || !h.formOK(w, r) {
		return
	}
	repaired, err := h.options.DB.RepairOrphans(r.Context(), h.me(r).ID)
	if errors.Is(err, db.ErrTryAgain) {
		h.orphansPage(w, r, http.StatusConflict, "", "Someone changed something there at the same moment: nothing was changed, try again.")
		return
	}
	if err != nil {
		h.failedPage(w, err, "repairing the trash")
		return
	}
	h.log.Info("orphans put into the trash", slog.String("by", h.me(r).Login), slog.Int("objects", len(repaired)))
	h.orphansPage(w, r, http.StatusOK, fmt.Sprintf("%d put into the trash. They are in the trash of whoever deleted their place, and of their owner.", len(repaired)), "")
}
