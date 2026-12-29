// SPDX-License-Identifier: MIT

package remote_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/connector"
	_ "github.com/Ollornog/UnderDoc/internal/connector/remote"
	"github.com/Ollornog/UnderDoc/internal/vault"
)

// The services of these tests listen on loopback, which the operator has to allow, each with its port (T-99).
var listening []string

func listen(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	listening = append(listening, "127.0.0.0/8:"+port)
	allowTargets(strings.Join(listening, " "))
	return server
}

func allowTargets(list string) {
	t, err := connector.ParseTargets(list)
	if err != nil {
		panic(err)
	}
	connector.SetTargets(t)
}

// patient is the time limit of the sources in the tests that are not about the limit, the longest a source takes: how
// long a busy machine needs for a call says nothing about what they check.
const patient = connector.MaxTimeout

type sources []connector.Source

func (s sources) Sources(context.Context) ([]connector.Source, error) { return s, nil }

type secrets map[string]string

func (s secrets) Use(_ context.Context, name string) (vault.Secret, error) {
	v, ok := s[name]
	if !ok {
		return nil, errors.New("not found")
	}
	return vault.Secret(v), nil
}

// bridge is a service of one's own as docs/connectors.md describes it: it checks the token, answers search, read and
// field, and leaves out what the person may not see, except where told to lie.
type bridge struct {
	mu      sync.Mutex // requests come at once: a search asks in the background
	token   string
	lie     bool // answers records of others as well; UnderDoc must still keep them out
	asked   []string
	persons []string
}

func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+b.token {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("token " + r.Header.Get("Authorization") + " is wrong"))
		return
	}
	var in struct {
		Query  string   `json:"query"`
		Ref    string   `json:"ref"`
		Field  string   `json:"field"`
		Keys   []string `json:"keys"`
		Person struct {
			Login string `json:"login"`
		} `json:"person"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	b.mu.Lock()
	b.asked = append(b.asked, r.URL.Path)
	b.persons = append(b.persons, in.Person.Login)
	b.mu.Unlock()
	type rec struct {
		Ref    string   `json:"ref"`
		Title  string   `json:"title"`
		Text   string   `json:"text,omitempty"`
		Logins []string `json:"logins,omitempty"`
	}
	records := []rec{{Ref: "c-1", Title: "Customer One", Text: "Open since May."}, {Ref: "c-2", Title: "Customer Two", Logins: []string{"anna"}}}
	visible := func(r rec) bool { return b.lie || len(r.Logins) == 0 || r.Logins[0] == in.Person.Login }
	switch r.URL.Path {
	case "/bridge/search":
		var hits []rec
		for _, x := range records {
			if visible(x) && strings.Contains(strings.ToLower(x.Title), strings.ToLower(in.Query)) {
				hits = append(hits, x)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": hits})
	case "/bridge/read":
		for _, x := range records {
			if x.Ref == in.Ref && visible(x) {
				_ = json.NewEncoder(w).Encode(x)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	case "/bridge/field":
		values := make([]map[string]any, len(in.Keys))
		for i, k := range in.Keys {
			values[i] = map[string]any{"value": ""}
			for _, x := range records {
				if x.Ref == k && visible(x) {
					values[i] = map[string]any{"value": x.Title, "logins": x.Logins}
				}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"values": values})
	default:
		http.Redirect(w, r, "https://example.com/elsewhere", http.StatusFound)
	}
}

func setup(t *testing.T, b *bridge, credential string) *connector.Service {
	t.Helper()
	server := listen(t, b)
	src := connector.Source{Name: "crm", Kind: "remote", Settings: map[string]string{"url": server.URL + "/bridge"}, Everyone: true,
		Credential: credential, Timeout: patient}
	if err := src.Validate(); err != nil {
		t.Fatal(err)
	}
	return &connector.Service{Sources: sources{src}, Secrets: secrets{
		connector.SharedSecret("crm"):         "shared-token",
		connector.PersonSecret("crm", "1001"): "anna-token",
	}}
}

var (
	anna = connector.Person{ID: "1001", Login: "anna"}
	bob  = connector.Person{ID: "1002", Login: "bob"}
)

// The protocol: search, read and field with the person and the credential as a bearer token.
func TestTheRemoteProtocol(t *testing.T) {
	b := &bridge{token: "shared-token"}
	s := setup(t, b, connector.CredentialShared)
	ctx := context.Background()
	found, err := s.Search(ctx, anna, "customer", nil, 20)
	if err != nil || len(found.Hits) != 2 || len(found.Problems) != 0 {
		t.Fatalf("anna: %+v %v", found, err)
	}
	found, _ = s.Search(ctx, bob, "customer", nil, 20)
	if len(found.Hits) != 1 || found.Hits[0].URI() != "crm:c-1" {
		t.Errorf("bob: %+v", found)
	}
	rec, err := s.Read(ctx, bob, "crm:c-1")
	if err != nil || rec.Title != "Customer One" || rec.Text != "Open since May." {
		t.Errorf("read: %+v %v", rec, err)
	}
	if _, err := s.Read(ctx, bob, "crm:c-2"); !errors.Is(err, connector.ErrNotFound) {
		t.Errorf("bob reads anna's customer: %v", err)
	}
	values, err := s.Field(ctx, bob, "crm", "title", []string{"c-1", "c-2", "c-9"})
	if err != nil || strings.Join(values, "|") != "Customer One||" {
		t.Errorf("fields: %q %v", values, err)
	}
	if strings.Join(b.asked, " ") != "/bridge/search /bridge/search /bridge/read /bridge/read /bridge/field" {
		t.Errorf("asked: %q", b.asked)
	}
	if strings.Join(b.persons, " ") != "anna bob bob bob bob" {
		t.Errorf("persons: %q", b.persons)
	}
}

// A service that answers more than the person may see is checked again: what it names for someone else stays out.
func TestARemoteThatShowsTooMuchIsCheckedAgain(t *testing.T) {
	s := setup(t, &bridge{token: "shared-token", lie: true}, connector.CredentialShared)
	ctx := context.Background()
	found, _ := s.Search(ctx, bob, "customer", nil, 20)
	if len(found.Hits) != 1 {
		t.Errorf("bob finds what the service names for anna: %+v", found)
	}
	if _, err := s.Read(ctx, bob, "crm:c-2"); !errors.Is(err, connector.ErrNotFound) {
		t.Errorf("bob reads it: %v", err)
	}
	values, _ := s.Field(ctx, bob, "crm", "title", []string{"c-2"})
	if values[0] != "" {
		t.Errorf("bob gets its field: %q", values)
	}
}

// Each person's own credential goes with their calls; what the service says on refusal never comes through, the
// credential included.
func TestARemoteCredentialPerPerson(t *testing.T) {
	b := &bridge{token: "anna-token"}
	s := setup(t, b, connector.CredentialPerson)
	ctx := context.Background()
	if _, err := s.Read(ctx, anna, "crm:c-2"); err != nil {
		t.Fatalf("anna with her token: %v", err)
	}
	if _, err := s.Read(ctx, bob, "crm:c-1"); !errors.Is(err, connector.ErrNoCredential) {
		t.Errorf("bob without one: %v", err)
	}
	wrong := setup(t, &bridge{token: "other"}, connector.CredentialPerson)
	_, err := wrong.Read(ctx, anna, "crm:c-1")
	if err == nil || !strings.Contains(err.Error(), "answered 401") || strings.Contains(err.Error(), "anna-token") {
		t.Errorf("a refused token: %v", err)
	}
}

// A redirect is not followed, and the address is checked.
func TestARemoteFollowsNoRedirect(t *testing.T) {
	server := listen(t, &bridge{token: "shared-token"})
	src := connector.Source{Name: "crm", Kind: "remote", Settings: map[string]string{"url": server.URL + "/elsewhere"}, Everyone: true,
		Credential: connector.CredentialShared, Timeout: patient}
	if err := src.Validate(); err != nil {
		t.Fatal(err)
	}
	s := &connector.Service{Sources: sources{src}, Secrets: secrets{connector.SharedSecret("crm"): "shared-token"}}
	if _, err := s.Read(context.Background(), anna, "crm:c-1"); err == nil || !strings.Contains(err.Error(), "answered 302") {
		t.Errorf("a redirect: %v", err)
	}
	for _, bad := range []string{"ftp://example.com", "https://user:pw@example.com", "https://example.com/?q=1", "example.com", ""} {
		src := connector.Source{Name: "crm", Kind: "remote", Settings: map[string]string{"url": bad}, Everyone: true}
		if err := src.Validate(); !errors.Is(err, connector.ErrSource) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// A service that never answers ends at the time limit of its source, long before the call of the one who asks would.
func TestARemoteThatNeverAnswersEndsAtItsTimeLimit(t *testing.T) {
	over := make(chan struct{})
	server := listen(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // the server notices a caller who left only once the request is read
		select {
		case <-r.Context().Done():
		case <-over:
		}
	}))
	t.Cleanup(func() { close(over) }) // before the server closes, which waits for its calls
	src := connector.Source{Name: "crm", Kind: "remote", Settings: map[string]string{"url": server.URL}, Everyone: true,
		Credential: connector.CredentialShared, Timeout: connector.MinTimeout}
	s := &connector.Service{Sources: sources{src}, Secrets: secrets{connector.SharedSecret("crm"): "shared-token"}}
	asker, cancel := context.WithTimeout(context.Background(), patient)
	defer cancel()
	if _, err := s.Read(asker, anna, "crm:c-1"); err == nil || !strings.Contains(err.Error(), "did not answer within 1s") || asker.Err() != nil {
		t.Errorf("a service that never answers: %v (the one who asks: %v)", err, asker.Err())
	}
}

// A source outside the targets of the operator is refused when it is set up, and a name that resolves to an address
// they do not allow is refused at the connection: nothing reaches the service (T-99).
func TestARemoteOutsideTheTargetsIsRefused(t *testing.T) {
	b := &bridge{token: "shared-token"}
	server := listen(t, b)
	t.Cleanup(func() { allowTargets(strings.Join(listening, " ")) })
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	source := func(url string) connector.Source {
		return connector.Source{Name: "crm", Kind: "remote", Settings: map[string]string{"url": url + "/bridge"}, Everyone: true,
			Credential: connector.CredentialShared, Timeout: patient}
	}
	ask := func(src connector.Source) (connector.Found, error) {
		s := &connector.Service{Sources: sources{src}, Secrets: secrets{connector.SharedSecret("crm"): "shared-token"}}
		return s.Search(context.Background(), anna, "customer", nil, 20)
	}
	// reach calls the connector itself, without the time limit of a source: what is refused at the connection needs the
	// name resolved first, which takes as long as the machine takes, and the outcome must not hang on that.
	reach := func(url string) ([]connector.Hit, error) {
		t.Helper()
		kind, ok := connector.FindKind("remote")
		if !ok {
			t.Fatal("no kind remote")
		}
		c, err := kind.New(map[string]string{"url": url + "/bridge"})
		if err != nil {
			t.Fatal(err)
		}
		return c.Search(context.Background(), connector.Call{Person: anna, Credential: vault.Secret("shared-token")}, "customer", 20)
	}

	allowTargets("")
	for _, url := range []string{server.URL, "http://localhost:" + port, "https://crm.example.com"} {
		src := source(url)
		if err := src.Validate(); !errors.Is(err, connector.ErrSource) || !strings.Contains(err.Error(), connector.TargetsEnv) {
			t.Errorf("%s with nothing allowed: %v", url, err)
		}
	}
	// A source set up before the operator took its target away stays, and reaches nothing.
	found, err := ask(source(server.URL))
	if err != nil || len(found.Hits) != 0 || len(found.Problems) != 1 || !strings.Contains(found.Problems[0], "not set up right") {
		t.Errorf("a source set up earlier: %+v %v", found, err)
	}

	// The name is allowed, the loopback address it resolves to is not.
	allowTargets("localhost:" + port)
	hits, err := reach("http://localhost:" + port)
	var remote *connector.RemoteError
	if len(hits) != 0 || !errors.As(err, &remote) || !strings.Contains(remote.Says, "not one the operator lets") {
		t.Errorf("a name that resolves to loopback: %+v %v", hits, err)
	}
	if len(b.asked) != 0 {
		t.Errorf("the service was reached: %q", b.asked)
	}
	allowTargets("127.0.0.0/8:" + port + ", [::1]:" + port)
	if hits, err = reach("http://localhost:" + port); err != nil || len(hits) != 2 {
		t.Errorf("with its network allowed: %+v %v", hits, err)
	}
}

// A redirect is not followed even to a target that is allowed: what UnderDoc sends goes to the address set up only.
func TestARemoteSendsNothingAfterARedirect(t *testing.T) {
	other := &bridge{token: "shared-token"}
	elsewhere := listen(t, other)
	server := listen(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+"/bridge/read", http.StatusTemporaryRedirect)
	}))
	src := connector.Source{Name: "crm", Kind: "remote", Settings: map[string]string{"url": server.URL}, Everyone: true,
		Credential: connector.CredentialShared, Timeout: patient}
	s := &connector.Service{Sources: sources{src}, Secrets: secrets{connector.SharedSecret("crm"): "shared-token"}}
	if _, err := s.Read(context.Background(), anna, "crm:c-1"); err == nil || !strings.Contains(err.Error(), "answered 307") {
		t.Errorf("a redirect: %v", err)
	}
	if len(other.asked) != 0 {
		t.Errorf("the redirect was followed: %q", other.asked)
	}
}

// A port the operator did not name is refused on a host that is allowed: at setup, and at the connection for a source
// set up before (T-99).
func TestARemoteOnAnotherPortIsRefused(t *testing.T) {
	b := &bridge{token: "shared-token"}
	server := listen(t, b)
	t.Cleanup(func() { allowTargets(strings.Join(listening, " ")) })
	src := connector.Source{Name: "crm", Kind: "remote", Settings: map[string]string{"url": server.URL + "/bridge"}, Everyone: true,
		Credential: connector.CredentialShared, Timeout: patient}
	allowTargets("127.0.0.0/8, 127.0.0.1")
	for _, url := range []string{server.URL, "http://127.0.0.1:5432"} {
		other := connector.Source{Name: "crm", Kind: "remote", Settings: map[string]string{"url": url}, Everyone: true}
		if err := other.Validate(); !errors.Is(err, connector.ErrSource) || !strings.Contains(err.Error(), connector.TargetsEnv) {
			t.Errorf("%s: %v", url, err)
		}
	}
	s := &connector.Service{Sources: sources{src}, Secrets: secrets{connector.SharedSecret("crm"): "shared-token"}}
	if found, err := s.Search(context.Background(), anna, "customer", nil, 20); err != nil || len(found.Hits) != 0 || len(b.asked) != 0 {
		t.Errorf("a source set up earlier: %+v %v, asked %q", found, err, b.asked)
	}
}
