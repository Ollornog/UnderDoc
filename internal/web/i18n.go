// SPDX-License-Identifier: MIT

package web

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// The language of the pages (T-179). English is the source; German is what an account chose, else what the browser asks
// for. The scripts of the workspace have their own tables (assets/app/i18n), the pages of the server the ones here. The
// answers for programs (API, MCP, the command line) stay English.

// hasAccount tells whether the request has an account of the database, which can keep a language.
func (h *handler) hasAccount(r *http.Request) bool {
	user, ok := account.From(r.Context())
	return h.options.DB != nil && ok && user.ID != ""
}

// chosenLanguage is the language the account of the request chose, "" when it chose none or there is no account.
func (h *handler) chosenLanguage(r *http.Request) string {
	user, ok := account.From(r.Context())
	if h.options.DB == nil || !ok || user.ID == "" {
		return ""
	}
	lang, err := h.options.DB.Language(r.Context(), user.ID)
	if err != nil {
		h.log.Warn("language failed", slog.String("error", err.Error()))
		return ""
	}
	return lang
}

// language is the language of the pages of this request: en or de.
func (h *handler) language(r *http.Request) string {
	if lang := h.chosenLanguage(r); lang != "" {
		return lang
	}
	return asked(r.Header.Get("Accept-Language"))
}

// asked is the first of English and German an Accept-Language names, English when it names neither. A browser lists
// its languages in the order it wants them.
func asked(header string) string {
	for _, part := range strings.Split(header, ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		base, _, _ := strings.Cut(strings.ToLower(tag), "-")
		if base == "de" || base == "en" {
			return base
		}
	}
	return "en"
}
