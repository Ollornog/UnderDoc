// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// The language of the pages (T-179). English is the source; German is what an account chose, else what the browser asks
// for. The scripts of the workspace have their own tables (assets/app/i18n), the pages of the server the ones here. The
// answers for programs (API, MCP, the command line) stay English.

// hasAccount tells whether the request has an account of the database, which can keep a language.
func (h *handler) hasAccount(r *http.Request) bool {
	user, ok := account.From(r.Context())
	return h.options.DB != nil && ok && user.ID != ""
}

// translate gives the words of a language for an English text, which stays as it is where there are none. With args the
// text is a format.
func translate(lang, en string, args ...any) string {
	if words, ok := german[en]; ok && lang == "de" {
		en = words
	}
	if len(args) == 0 {
		return en
	}
	return fmt.Sprintf(en, args...)
}

// said is translate in the language of the request.
func (h *handler) said(r *http.Request, en string, args ...any) string {
	return translate(h.language(r), en, args...)
}

// parsePages parses the templates once for each language: {{t "text"}} and {{lang}} speak it.
func parsePages(funcs template.FuncMap) (map[string]*template.Template, error) {
	out := map[string]*template.Template{}
	for _, lang := range []string{"en", "de"} {
		spoken := template.FuncMap{
			"lang": func() string { return lang },
			"t":    func(en string, args ...any) string { return translate(lang, en, args...) },
		}
		parsed, err := template.New("").Funcs(funcs).Funcs(spoken).ParseFS(templateFiles, "templates/*.html")
		if err != nil {
			return nil, err
		}
		out[lang] = parsed
	}
	return out, nil
}

// chosenLanguage is the language the account of the request chose, "" when it chose none or there is no account.
func (h *handler) chosenLanguage(r *http.Request) string {
	user, ok := account.From(r.Context())
	if h.options.DB == nil || !ok || user.ID == "" {
		return ""
	}
	lang, err := h.options.DB.Language(r.Context(), user.ID)
	if errors.Is(err, db.ErrNotFound) {
		return "" // whoever has no account here chose nothing
	}
	if err != nil {
		if !gaveUp(r.Context()) {
			h.log.Warn("language failed", slog.String("error", err.Error()))
		}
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
