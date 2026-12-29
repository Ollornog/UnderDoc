// SPDX-License-Identifier: MIT

package feeds

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Ollornog/UnderDoc/internal/connector"
)

// The namespace of content:encoded is that of the feed; the reader goes by the local names only.
const rss = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="https://example.org/rss/1.0/modules/content/">
<channel>
  <title>News &amp; notes</title>
  <link>https://news.example.com/</link>
  <item>
    <title>First &lt;b&gt;post&lt;/b&gt;</title>
    <link>https://news.example.com/1</link>
    <guid isPermaLink="false">post-1</guid>
    <pubDate>Mon, 28 Dec 2026 10:00:00 +0100</pubDate>
    <description>&lt;p&gt;Hello &lt;img src="https://tracker.example.com/pixel.gif"&gt;world&lt;script&gt;alert(1)&lt;/script&gt;&lt;/p&gt;</description>
    <content:encoded><![CDATA[<p>Hello <a href="https://news.example.com/x">world</a>, longer text.</p><style>p{}</style>]]></content:encoded>
  </item>
  <item>
    <title>Script link</title>
    <link>javascript:alert(1)</link>
  </item>
  <item>
    <description>No title, no link, no guid</description>
  </item>
</channel>
</rss>`

const atom = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title type="text">Atom feed</title>
  <link href="https://atom.example.com/" rel="alternate"/>
  <link href="https://atom.example.com/feed.xml" rel="self"/>
  <entry>
    <title type="html">An &amp;amp; entry</title>
    <link rel="enclosure" href="https://atom.example.com/file.mp3"/>
    <link href="https://atom.example.com/e1"/>
    <id>urn:uuid:1</id>
    <updated>2026-12-27T08:00:00Z</updated>
    <published>2026-12-26T08:00:00Z</published>
    <content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>Some <b>xhtml</b> text</p></div></content>
  </entry>
</feed>`

func TestAnRSSFeedIsReadAsText(t *testing.T) {
	f, err := Parse([]byte(rss))
	if err != nil {
		t.Fatal(err)
	}
	if f.Title != "News & notes" || f.Link != "https://news.example.com/" || len(f.Entries) != 3 {
		t.Fatalf("%+v", f)
	}
	e := f.Entries[0]
	if e.ID != "post-1" || e.Title != "First post" || e.Link != "https://news.example.com/1" ||
		!e.Published.Equal(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("%+v", e)
	}
	if e.Summary != "Hello world, longer text." {
		t.Fatalf("summary %q", e.Summary)
	}
	for _, e := range f.Entries {
		for _, bad := range []string{"<", "tracker", "alert", "javascript"} {
			if strings.Contains(e.Summary+e.Title+e.Link, bad) {
				t.Errorf("entry %+v holds %q", e, bad)
			}
		}
	}
	if f.Entries[1].Link != "" || f.Entries[1].ID == "" || !strings.HasPrefix(f.Entries[1].ID, "sha256:") {
		t.Fatalf("%+v", f.Entries[1])
	}
	if f.Entries[2].Title != "No title, no link, no guid" || f.Entries[2].ID == f.Entries[1].ID {
		t.Fatalf("%+v", f.Entries[2])
	}
}

func TestAnAtomFeedIsReadAsText(t *testing.T) {
	f, err := Parse([]byte(atom))
	if err != nil {
		t.Fatal(err)
	}
	if f.Title != "Atom feed" || f.Link != "https://atom.example.com/" || len(f.Entries) != 1 {
		t.Fatalf("%+v", f)
	}
	e := f.Entries[0]
	if e.ID != "urn:uuid:1" || e.Title != "An & entry" || e.Link != "https://atom.example.com/e1" || e.Summary != "Some xhtml text" ||
		!e.Published.Equal(time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("%+v", e)
	}
}

// A feed is an attack until read: no document type (and so no entities), no other root, limits of size and count.
func TestHostileFeedsAreRefused(t *testing.T) {
	bomb := `<?xml version="1.0"?><!DOCTYPE rss [<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;&a;&a;">]><rss><channel><title>&b;</title></channel></rss>`
	external := `<?xml version="1.0"?><!DOCTYPE rss SYSTEM "file:///etc/passwd"><rss><channel><title>x</title></channel></rss>`
	for name, c := range map[string]struct {
		feed string
		want error
	}{
		"entities":   {bomb, ErrDocType},
		"external":   {external, ErrDocType},
		"html":       {"<html><body>x</body></html>", ErrNotAFeed},
		"broken":     {"<rss><channel><title>x</channel>", ErrNotAFeed},
		"unclosed":   {"<rss><channel><title>x</title>", ErrNotAFeed},
		"empty":      {"", nil},
		"charset":    {`<?xml version="1.0" encoding="koi8-r"?><rss/>`, ErrCharset},
		"not utf-8":  {"<rss><channel><title>\xff\xfe\xfd</title></channel></rss>", ErrCharset},
		"deep":       {"<rss>" + strings.Repeat("<x>", 100) + strings.Repeat("</x>", 100) + "</rss>", ErrNotAFeed},
		"unexpected": {"<?xml version='1.0'?><svg><script>alert(1)</script></svg>", ErrNotAFeed},
	} {
		_, err := Parse([]byte(c.feed))
		if c.want == nil {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := Parse(make([]byte, MaxBytes+1)); err == nil {
		t.Error("a feed beyond the size")
	}
	many := "<rss><channel>" + strings.Repeat("<item><title>x</title></item>", MaxEntries+50) + "</channel></rss>"
	f, err := Parse([]byte(many))
	if err != nil || len(f.Entries) != MaxEntries {
		t.Fatalf("%d entries, %v", len(f.Entries), err)
	}
	long := "<rss><channel><item><title>" + strings.Repeat("a", MaxTitle*2) + "</title><description>" +
		strings.Repeat("b ", MaxSummary) + "</description><guid>" + strings.Repeat("c", MaxID+1) + "</guid></item></channel></rss>"
	f, err = Parse([]byte(long))
	if err != nil {
		t.Fatal(err)
	}
	e := f.Entries[0]
	if n := len([]rune(e.Title)); n != MaxTitle {
		t.Errorf("title of %d runes", n)
	}
	if n := len([]rune(e.Summary)); n != MaxSummary {
		t.Errorf("summary of %d runes", n)
	}
	if !strings.HasPrefix(e.ID, "sha256:") {
		t.Errorf("a long ID kept: %d bytes", len(e.ID))
	}
}

func TestFeedsInOtherCharsetsAreRead(t *testing.T) {
	latin := []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss><channel><title>Caf\xe9 \x80 \x96</title></channel></rss>")
	f, err := Parse(latin)
	if err != nil || f.Title != "Café € –" {
		t.Fatalf("latin-1: %q, %v", f.Title, err)
	}
	text := `<?xml version="1.0" encoding="UTF-16"?><rss><channel><title>Grüße</title></channel></rss>`
	for _, big := range []bool{true, false} {
		b := []byte{0xff, 0xfe}
		if big {
			b = []byte{0xfe, 0xff}
		}
		for _, u := range utf16.Encode([]rune(text)) {
			if big {
				b = append(b, byte(u>>8), byte(u))
			} else {
				b = append(b, byte(u), byte(u>>8))
			}
		}
		if f, err := Parse(b); err != nil || f.Title != "Grüße" {
			t.Fatalf("utf-16 big %v: %q, %v", big, f.Title, err)
		}
	}
	if f, err := Parse(append([]byte{0xef, 0xbb, 0xbf}, []byte(rss)...)); err != nil || f.Title != "News & notes" {
		t.Fatalf("utf-8 with a mark: %v", err)
	}
}

func TestOnlyAddressesOfTheWebAreFeeds(t *testing.T) {
	for _, bad := range []string{"ftp://example.com/feed", "file:///etc/passwd", "https://u:p@example.com/feed",
		"gopher://x/", "javascript:alert(1)"} {
		if err := CheckFeedURL(bad); !errors.Is(err, ErrFeedURL) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	for _, ok := range []string{"https://example.com/feed", "http://example.com:80/rss", "https://example.com:8443/atom"} {
		if err := CheckFeedURL(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	if got := LogURL("https://example.com/feed.xml?token=secret#x"); got != "https://example.com/feed.xml" {
		t.Errorf("log %q", got)
	}
	if got := Host("https://News.Example.com/feed?token=secret"); got != "news.example.com" {
		t.Errorf("host %q", got)
	}
}

// loopbackClient is the client of a list that names the test servers by address and port, so the tests reach them; the
// real list is checked in connector.
func loopbackClient(t *testing.T, servers ...*httptest.Server) *http.Client {
	t.Helper()
	var list []string
	for _, s := range servers {
		list = append(list, strings.TrimPrefix(s.URL, "http://"))
	}
	targets, err := connector.ParseFeedTargets(strings.Join(list, ", "))
	if err != nil {
		t.Fatal(err)
	}
	return targets.Client()
}

// The fetch sends the conditional request, honours 304 and Retry-After, follows at most MaxRedirects, reads at most
// MaxBytes and tells a person nothing but that the feed cannot be reached.
func TestAFetchIsConditionalAndBounded(t *testing.T) {
	var hops atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.Header().Set("Retry-After", "120")
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Last-Modified", "Mon, 28 Dec 2026 10:00:00 GMT")
			_, _ = w.Write([]byte(rss))
		case "/loop":
			hops.Add(1)
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/big":
			_, _ = w.Write([]byte("<rss><channel><title>"))
			_, _ = w.Write(make([]byte, MaxBytes))
		case "/gone":
			http.Error(w, "internal detail of the upstream refused", http.StatusBadGateway)
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-time.After(30 * time.Second):
			}
		}
	}))
	defer s.Close()
	c := loopbackClient(t, s)
	res, err := Fetch(context.Background(), c, s.URL+"/feed", "", "")
	if err != nil || res.ETag != `"v1"` || res.LastModified == "" || res.Feed.Title != "News & notes" {
		t.Fatalf("%+v, %v", res, err)
	}
	res, err = Fetch(context.Background(), c, s.URL+"/feed", `"v1"`, res.LastModified)
	if err != nil || !res.NotModified || res.RetryAfter != 2*time.Minute {
		t.Fatalf("conditional: %+v, %v", res, err)
	}
	if _, err := Fetch(context.Background(), c, s.URL+"/loop", "", ""); !errors.Is(err, ErrUnreachable) || hops.Load() != MaxRedirects {
		t.Fatalf("redirects: %v after %d", err, hops.Load())
	}
	for _, path := range []string{"/big", "/gone"} {
		res, err := Fetch(context.Background(), c, s.URL+path, "", "")
		if !errors.Is(err, ErrUnreachable) || err.Error() != ErrUnreachable.Error() || res.Reason == nil {
			t.Fatalf("%s: %v, %v", path, err, res.Reason)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := Fetch(ctx, c, s.URL+"/slow", "", ""); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("slow: %v", err)
	}
	// The list of public addresses reaches no port but 80 and 443, even of an address it would reach.
	public, _ := connector.ParseFeedTargets("public")
	if _, err := Fetch(context.Background(), public.Client(), s.URL+"/feed", "", ""); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("a port of its own: %v", err)
	}
}

// A redirect to an address that is no feed address (with a password, another scheme) is not followed.
func TestARedirectToAnAddressThatIsNoFeedIsNotFollowed(t *testing.T) {
	var reached atomic.Int32
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached.Add(1) }))
	defer inner.Close()
	for _, to := range []string{strings.Replace(inner.URL, "http://", "http://u:p@", 1) + "/", "ftp://127.0.0.1/feed"} {
		outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, to, http.StatusFound)
		}))
		c := loopbackClient(t, outer, inner)
		if _, err := Fetch(context.Background(), c, outer.URL+"/", "", ""); !errors.Is(err, ErrUnreachable) || reached.Load() != 0 {
			t.Errorf("%s: %v, %d requests arrived", to, err, reached.Load())
		}
		outer.Close()
	}
}
