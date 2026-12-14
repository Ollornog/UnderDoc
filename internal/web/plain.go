// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	typed "github.com/Ollornog/UnderDoc/internal/plain"
)

// A password typed as text (ADR-7, T-49): the editor asks about a value such as `Router password: hunter2` before
// anything of the page leaves the browser, and saves it only as a password of the page or, once the writer said it is
// none, as typed. What writes without the editor (a key, an app password, an agent over the API or MCP) meets the same
// rule on the server: a value that looks like a password and is new in its block is refused, unless the request names
// it as no password (plain). Values already in the stored block are not asked about again, as in the editor.

// plainHit is a value that looks like a password typed as text, by where it stands: the block (its ID, or "" for a new
// one) and the line in it, from 1. The value itself is never named back.
type plainHit struct {
	Block string `json:"block,omitempty"`
	Line  int    `json:"line"`
}

// plainNew lists the values of the blocks that look like passwords typed as text and are neither in the stored text of
// their block (stored, by block ID) nor named in ok as no password.
func plainNew(stored map[string]string, blocks []db.Block, ok []string) []plainHit {
	var hits []plainHit
	for _, b := range blocks {
		known := map[string]bool{}
		for _, v := range typed.Find(stored[b.ID]) {
			known[v.Value] = true
		}
		runes := []rune(b.Body)
		for _, v := range typed.Find(b.Body) {
			if v.Partial || known[v.Value] || slices.Contains(ok, v.Value) {
				continue
			}
			hits = append(hits, plainHit{Block: b.ID, Line: 1 + strings.Count(string(runes[:v.From]), "\n")})
		}
	}
	return hits
}

// plainChecked tells whether the request is one the editor did not ask for: a person in the browser writes through the
// editor, which asks itself; every other way in is checked here.
func plainChecked(user account.User) bool { return user.Agent() }

// plainWords says where the values stand that look like passwords, and how to go on.
func plainWords(hits []plainHit, how string) string {
	var at []string
	for _, h := range hits {
		where := "a new block"
		if h.Block != "" {
			where = "block " + h.Block
		}
		at = append(at, fmt.Sprintf("%s, line %d", where, h.Line))
	}
	return "this looks like a password typed as text (" + strings.Join(at, "; ") + "): nothing was saved. " + how
}

// plainAPI answers 422 for a block write of the API that holds a new value that looks like a password, and tells
// whether it did.
func (h *handler) plainAPI(w http.ResponseWriter, user account.User, stored map[string]string, blocks []db.Block, ok []string) bool {
	if !plainChecked(user) {
		return false
	}
	hits := plainNew(stored, blocks, ok)
	if len(hits) == 0 {
		return false
	}
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": plainWords(hits,
		`Keep it as a password of the page (POST /api/pages/<id>/secrets, then its reference ::secret{id="…"} in its place), or send it again with "plain": the values that are no passwords.`),
		"plain": hits})
	return true
}
