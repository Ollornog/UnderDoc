// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/folder"
	"github.com/Ollornog/UnderDoc/internal/library"
)

// fallback is the pattern of the router that answers what no route answers: there old addresses are looked up.
const fallback = "GET /"

// routerProbe marks the one request of RoutedPaths, which asks the router for itself: a value of the context, which no
// request from outside can set.
type routerProbe struct{}

// oldAddresses is what the router answers where no route does (T-192): the old addresses of a wiki, else page not found.
// To RoutedPaths it hands the router, which it was given.
func (h *handler) oldAddresses(mux *http.ServeMux) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if found, ok := r.Context().Value(routerProbe{}).(**http.ServeMux); ok {
			*found = mux
			return
		}
		h.oldAddress(w, r)
	}
}

// oldAddress leads an old address of a wiki that moved in to the object it became, with 301, where the reader may read
// it. Anything else, an address nobody knows as well as one whose object the reader may not read or that lies in the
// trash, gets the same page not found, so an old address tells nobody what they may not see. The answer is never kept:
// a later import or a right taken away changes where it leads.
func (h *handler) oldAddress(w http.ResponseWriter, r *http.Request) {
	if h.options.DB != nil {
		if user, err := h.who(r); err == nil {
			if o, err := h.options.DB.OldAddressFor(r.Context(), r.URL.Path, user.ID); err == nil {
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, "/o/"+o.ID, http.StatusMovedPermanently)
				return
			}
		}
	}
	h.notFound(w, r)
}

// RoutedPaths returns those of the paths (decoded, as a request names them) that a route of UnderDoc answers, or that
// the router cleans with a redirect: an old address there would never lead anywhere, so the import names it and keeps
// none (T-192). It builds the router of the plugins and modules of options, every module registered, on or off, without
// a database, and asks it which pattern each path meets; no handler of a route runs.
func RoutedPaths(options Options, paths []string) ([]string, error) {
	dir, err := os.MkdirTemp("", "underdoc-routes-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	log := slog.New(slog.DiscardHandler)
	options.DB, options.Store, options.Gate, options.GateClient, options.DevUser = nil, nil, nil, nil, nil
	handler, err := New(library.NewStore(folder.New(dir), log), log, options)
	if err != nil {
		return nil, err
	}
	var mux *http.ServeMux
	probe := httptest.NewRequestWithContext(context.WithValue(context.Background(), routerProbe{}, &mux), http.MethodGet, "/underdoc-router-probe", nil)
	for name, value := range map[string]string{"Remote-Auth": "session", "Remote-Kind": "user", "Remote-User": "routes",
		"Remote-Id": "1", "Remote-Name": "Routes", "Sec-Fetch-Site": "same-origin"} {
		probe.Header.Set(name, value)
	}
	handler.ServeHTTP(httptest.NewRecorder(), probe)
	if mux == nil {
		return nil, errors.New("the router of UnderDoc did not answer its probe")
	}
	var routed []string
	for _, p := range paths {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.URL.Path, request.URL.RawPath = p, ""
		if _, pattern := mux.Handler(request); pattern != fallback || cleanPath(p) != p {
			routed = append(routed, p)
		}
	}
	return routed, nil
}

// cleanPath is a path as the router cleans it before it routes, with a redirect where it differs.
func cleanPath(p string) string {
	clean := path.Clean(p)
	if strings.HasSuffix(p, "/") && clean != "/" {
		clean += "/"
	}
	return clean
}
