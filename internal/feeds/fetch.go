// SPDX-License-Identifier: MIT

package feeds

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/bookmarks"
)

// The limits of one fetch (ADR-40).
const (
	FetchTimeout = 15 * time.Second
	MaxRedirects = 5
)

// ErrUnreachable is every failure of a fetch as a person reads it. It never says why, where to or what answered, so a
// subscription cannot be used to probe the network behind the server (ADR-40); the log of the server has the reason.
var ErrUnreachable = errors.New("the feed cannot be reached")

// Result is what a fetch brought.
type Result struct {
	Feed         Feed
	NotModified  bool          // the server said nothing changed since ETag or LastModified
	ETag         string        // to send next time
	LastModified string        // to send next time
	RetryAfter   time.Duration // what the server asked for, 0 if nothing
	Reason       error         // why a fetch failed, for the log of the server only
}

// Fetch fetches a feed with client, which must be the client of the feed targets (connector.Targets.Client, ADR-40):
// only http and https, at most MaxRedirects redirects checked like the first address, at most
// MaxBytes, within FetchTimeout. etag and lastModified are sent as a conditional request. The error a person sees is
// always ErrUnreachable, ErrFeedURL or one of the errors of Parse; Result.Reason is the reason for the log.
func Fetch(ctx context.Context, client *http.Client, address, etag, lastModified string) (Result, error) {
	if err := CheckFeedURL(address); err != nil {
		return Result{Reason: err}, err
	}
	ctx, cancel := context.WithTimeout(ctx, FetchTimeout)
	defer cancel()
	c := *client
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= MaxRedirects {
			return errors.New("too many redirects")
		}
		return CheckFeedURL(r.URL.String())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Result{Reason: err}, ErrUnreachable
	}
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.8")
	req.Header.Set("User-Agent", "UnderDoc-feeds")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if lastModified != "" {
		req.Header.Set("If-Modified-Since", lastModified)
	}
	resp, err := c.Do(req)
	if err != nil {
		return Result{Reason: err}, ErrUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	res := Result{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified"), RetryAfter: retryAfter(resp.Header.Get("Retry-After"))}
	switch {
	case resp.StatusCode == http.StatusNotModified:
		res.NotModified = true
		return res, nil
	case resp.StatusCode != http.StatusOK:
		res.Reason = errors.New("status " + strconv.Itoa(resp.StatusCode))
		return res, ErrUnreachable
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		res.Reason = err
		return res, ErrUnreachable
	}
	if len(b) > MaxBytes {
		res.Reason = errors.New("larger than the limit")
		return res, ErrUnreachable
	}
	f, err := Parse(b)
	if err != nil {
		res.Reason = err
		return res, err
	}
	res.Feed = f
	return res, nil
}

// ErrFeedURL is an address that cannot be a feed, as a person reads it.
var ErrFeedURL = errors.New("a feed is an http or https address without a user name or password")

// CheckFeedURL refuses an address the server never fetches: not a plain http or https link (bookmarks.CheckURL). The
// port is checked at the connection, by the list of feed targets (connector.ParseFeedTargets): 80 and 443, any other
// only in a network the operator named.
func CheckFeedURL(address string) error {
	if _, err := bookmarks.CheckURL(address); err != nil {
		return ErrFeedURL
	}
	return nil
}

// ErrNotAllowed is an address the hoster lets the server fetch no feed from (ADR-40).
var ErrNotAllowed = errors.New("this instance fetches no feeds from this address")

// Hosts is what tells whether the server may reach a host on a port: the list of feed targets (connector.Targets).
type Hosts interface {
	CheckHost(host string, port uint16) error
}

// Allowed tells whether the server may fetch the feed at address from where it is (ADR-40), before anyone subscribes to
// it. The connection asks again, for every address a name resolves to and after every redirect.
func Allowed(targets Hosts, address string) error {
	if err := CheckFeedURL(address); err != nil {
		return err
	}
	u, err := url.Parse(address)
	if err != nil {
		return ErrFeedURL
	}
	port := uint16(443)
	if u.Scheme == "http" {
		port = 80
	}
	if p := u.Port(); p != "" {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return ErrFeedURL
		}
		port = uint16(n)
	}
	if targets == nil || targets.CheckHost(u.Hostname(), port) != nil {
		return ErrNotAllowed
	}
	return nil
}

// LogURL is an address as the log of the server shows it: scheme, host and path, never a query or a fragment, which
// may hold a token.
func LogURL(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return "(no address)"
	}
	return u.Scheme + "://" + u.Host + u.EscapedPath()
}

// Host is the host of an address, for the audit of what the server fetched (ADR-40: host and count, no content).
func Host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	h := u.Hostname()
	if ip := net.ParseIP(h); ip == nil {
		h = strings.ToLower(h)
	}
	return h
}

func retryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
		return min(time.Duration(n)*time.Second, 24*time.Hour)
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return min(d, 24*time.Hour)
		}
	}
	return 0
}
