// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CSP allows only what comes from the application itself, and no inline code at all. connect-src lets the shell load
// the window it swaps in from the same origin; frame-src lets the workspace show the time tracking of the same origin
// in a window (its pages set frame-ancestors 'self' for themselves).
const CSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; " +
	"frame-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// ocrWorkerCSP is the policy of the worker of Tesseract.js, which reads the text of images in the browser (ADR-24): it may
// load the core from UnderDoc, compile its WebAssembly and fetch the language data from UnderDoc, and nothing else.
const ocrWorkerCSP = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self'"

// ocrWorker is the path of that worker below /assets/.
const ocrWorker = "app/tesseract/worker.min.js"

// mermaidFrameCSP is the policy of the frame Mermaid draws diagrams in (T-3). Mermaid writes inline styles, which CSP
// forbids in the workspace, so it gets a document of its own that allows them: sandboxed without an origin of its own
// (also when it is opened directly), its script only from UnderDoc, no inline script, no connection, and only the
// workspace may hold it. The workspace shows what it draws as an image.
const mermaidFrameCSP = "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; img-src data:; font-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'self'; sandbox allow-scripts"

// mermaidFrame is the path of that frame, mermaidScript the path of its script below /assets/.
const (
	mermaidFrame  = "/assets/app/mermaid/frame.html"
	mermaidScript = "app/mermaid/frame.js"
)

// imageCSP is for images opened directly. An SVG is a document that can carry scripts, so it runs sandboxed, and its
// own styles stay allowed because the logo needs them.
const imageCSP = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

const healthPath = "/healthz"

// NewServer returns an HTTP server with timeouts against slow clients.
func NewServer(addr string, handler http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// secure sets the security headers on every answer. HSTS is missing on purpose: only the proxy knows about TLS.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", CSP)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// statusClientClosed is what the line of a request says when the client gave it up before anything was sent (B-47): the
// status nginx logs for a client that closed the request, which no response carries.
const statusClientClosed = 499

type statusWriter struct {
	http.ResponseWriter
	status int
	// wrote tells that a body went out, with or without a header set before it (then 200).
	wrote bool
	// ctx is the context of the request this answers, for what gets the writer alone (failed, B-52).
	ctx context.Context
}

// requestGaveUp is gaveUp for what gets the writer of a request and not the request.
func requestGaveUp(w http.ResponseWriter) bool {
	s, ok := w.(*statusWriter)
	return ok && s.ctx != nil && gaveUp(s.ctx)
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(p []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(p)
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// accessLog writes one line per request. Without client IP and query, since a search says what someone is looking for.
func accessLog(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		writer := &statusWriter{ResponseWriter: w, ctx: r.Context()}
		next.ServeHTTP(writer, r)
		// Nothing went out for a request the client gave up (B-45): no status was sent, and 200 would say one was.
		if writer.status == 0 && !writer.wrote && gaveUp(r.Context()) {
			writer.status = statusClientClosed
		}
		if writer.status == 0 {
			writer.status = http.StatusOK
		}
		attrs := []slog.Attr{
			slog.String("method", r.Method),
			slog.String("path", logPath(r.URL.Path)),
			slog.Int("status", writer.status),
			slog.Float64("ms", float64(time.Since(start).Microseconds())/1000),
		}
		// A request the client gave up (B-45) says so here, in its one line, and nowhere else.
		if gaveUp(r.Context()) {
			attrs = append(attrs, slog.Bool("given_up", true))
		}
		log.LogAttrs(r.Context(), slog.LevelInfo, "request", attrs...)
	})
}

// logPath is a path as the log keeps it: the token of a share link or an invitation is a key, so it never reaches a log.
func logPath(p string) string {
	for _, prefix := range []string{"/s/", "/invite/"} {
		if rest, ok := strings.CutPrefix(p, prefix); ok {
			if i := strings.IndexByte(rest, '/'); i >= 0 {
				return prefix + "…" + rest[i:]
			}
			return prefix + "…"
		}
	}
	return p
}

// Build is what runs, as the health endpoint names it, so an old binary or a database not migrated shows from outside
// (T-93). Neither is a secret or a path.
type Build struct {
	Revision string // of the source the binary was built from
	Schema   int    // the last migration of the database, 0 without one
}

// Health answers 200 while ready returns true, and 503 otherwise, and names the build below.
func Health(ready func() bool, build Build) http.Handler {
	lines := "revision " + build.Revision + "\n"
	if build.Schema > 0 {
		lines += "schema " + strconv.Itoa(build.Schema) + "\n"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+healthPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if !ready() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready\n" + lines))
			return
		}
		_, _ = w.Write([]byte("ok\n" + lines))
	})
	return mux
}

// Probe asks the health endpoint. The container image has no shell and no curl, so the binary does it itself.
func Probe(ctx context.Context, healthAddr string) error {
	host, port, err := net.SplitHostPort(healthAddr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+healthPath, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return errors.New("health: " + response.Status)
	}
	return nil
}

// Serve runs all servers until the context ends or one of them fails, and then shuts them all down.
func Serve(ctx context.Context, log *slog.Logger, servers ...*http.Server) error {
	failures := make(chan error, len(servers))
	for _, server := range servers {
		go func() {
			log.Info("listening", slog.String("addr", server.Addr))
			if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				failures <- err
			}
		}()
	}
	var failure error
	select {
	case <-ctx.Done():
	case failure = <-failures:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, server := range servers {
		if err := server.Shutdown(shutdown); err != nil {
			failure = errors.Join(failure, err)
		}
	}
	return failure
}
