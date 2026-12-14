// SPDX-License-Identifier: MIT

package connector_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/connector"
	_ "github.com/Ollornog/UnderDoc/internal/connector/builtin"
	"github.com/Ollornog/UnderDoc/internal/vault"
)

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

type logged struct {
	mu    sync.Mutex
	lines []string
}

func (l *logged) log(_ context.Context, detail string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, detail)
}

func (l *logged) all() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

const crmRecords = `[
	{"id": "4711", "title": "Offer for the pump", "text": "The pump of the north hall, offer 2026.", "fields": {"status": "open", "owner": "anna"}},
	{"id": "4712", "title": "Pump contract", "text": "Signed contract for the pump.", "fields": {"status": "signed"}, "groups": ["Sales"]},
	{"id": "4713", "title": "Pump salary note", "text": "Only for Anna.", "fields": {"status": "private"}, "logins": ["anna"]}
]`

var (
	anna  = connector.Person{ID: "1001", Login: "anna", Groups: []string{"Sales"}}
	bob   = connector.Person{ID: "1002", Login: "bob"}
	carl  = connector.Person{ID: "1003", Login: "carl", Groups: []string{"Sales"}}
	agent = connector.Person{ID: "1001", Login: "anna", Groups: []string{"Sales"}, Agent: true}
)

func service(t *testing.T, list ...connector.Source) (*connector.Service, *logged) {
	t.Helper()
	for i := range list {
		if err := list[i].Validate(); err != nil {
			t.Fatal(err)
		}
	}
	l := &logged{}
	return &connector.Service{Sources: sources(list), Secrets: secrets{}, Log: l.log}, l
}

func crm() connector.Source {
	return connector.Source{Name: "crm", Kind: "records", Settings: map[string]string{"records": crmRecords}, Everyone: true}
}

// A search shows only what the person may see: the audience of a record, as the outside system names it, is checked by
// UnderDoc again; a record read by its address answers the same whether it is not there or not for the person.
func TestASourceShowsNoMoreThanThePersonMaySee(t *testing.T) {
	s, l := service(t, crm())
	ctx := context.Background()
	refs := func(p connector.Person) string {
		found, err := s.Search(ctx, p, "pump", nil, 20)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, h := range found.Hits {
			out = append(out, h.URI())
		}
		return strings.Join(out, " ")
	}
	if got := refs(anna); got != "crm:4711 crm:4712 crm:4713" {
		t.Errorf("anna finds %q", got)
	}
	if got := refs(carl); got != "crm:4711 crm:4712" {
		t.Errorf("carl (Sales) finds %q", got)
	}
	if got := refs(bob); got != "crm:4711" {
		t.Errorf("bob finds %q", got)
	}
	if _, err := s.Read(ctx, bob, "crm:4713"); !errors.Is(err, connector.ErrNotFound) {
		t.Errorf("bob reads the note for anna: %v", err)
	}
	_, missing := s.Read(ctx, bob, "crm:9999")
	_, hidden := s.Read(ctx, bob, "crm:4712")
	if missing == nil || hidden == nil || missing.Error() != hidden.Error() {
		t.Errorf("a record not there and one not for bob answer differently: %v / %v", missing, hidden)
	}
	rec, err := s.Read(ctx, anna, "crm:4713")
	if err != nil || rec.Title != "Pump salary note" || !strings.Contains(rec.Text, "status: private") {
		t.Errorf("anna reads her note: %+v %v", rec, err)
	}
	values, err := s.Field(ctx, bob, "crm", "status", []string{"4711", "4712", "4713", "9999"})
	if err != nil || strings.Join(values, ",") != "open,,," {
		t.Errorf("fields for bob: %q %v", values, err)
	}
	values, _ = s.Field(ctx, anna, "crm", "status", []string{"4713", "4711"})
	if strings.Join(values, ",") != "private,open" {
		t.Errorf("fields for anna: %q", values)
	}
	if log := l.all(); !strings.Contains(log, "search crm: 3 hits") || !strings.Contains(log, "read crm:4713") || !strings.Contains(log, "field crm.status: 4 keys") {
		t.Errorf("every call is logged:\n%s", log)
	}
}

// A source shows only to whom it is set up for: named persons, groups or everyone, and agents unless kept out. Another
// source answers like one that is not there.
func TestASourceIsForWhomItIsSetUp(t *testing.T) {
	sales := crm()
	sales.Name, sales.Everyone, sales.Groups = "sales", false, []string{"Sales"}
	people := crm()
	people.Name, people.Everyone, people.Persons, people.NoAgents = "people", false, []string{bob.ID, anna.ID}, true
	s, _ := service(t, sales, people)
	ctx := context.Background()
	names := func(p connector.Person) string {
		usable, err := s.Usable(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, u := range usable {
			out = append(out, u.Name)
		}
		return strings.Join(out, " ")
	}
	for p, want := range map[string]string{"anna": "people sales", "bob": "people", "carl": "sales", "agent": "sales"} {
		person := map[string]connector.Person{"anna": anna, "bob": bob, "carl": carl, "agent": agent}[p]
		if got := names(person); got != want {
			t.Errorf("%s may use %q, want %q", p, got, want)
		}
	}
	if _, err := s.Read(ctx, bob, "sales:4711"); !errors.Is(err, connector.ErrNoSource) {
		t.Errorf("bob reads from sales: %v", err)
	}
	if _, err := s.Read(ctx, agent, "people:4711"); !errors.Is(err, connector.ErrNoSource) {
		t.Errorf("an agent reads from a source that keeps agents out: %v", err)
	}
	if _, err := s.Search(ctx, bob, "pump", []string{"sales"}, 20); !errors.Is(err, connector.ErrNoSource) {
		t.Errorf("bob searches sales by name: %v", err)
	}
	if _, err := s.Field(ctx, bob, "sales", "status", []string{"4711"}); !errors.Is(err, connector.ErrNoSource) {
		t.Errorf("bob reads a field of sales: %v", err)
	}
	if _, err := s.Read(ctx, connector.Person{}, "people:4711"); !errors.Is(err, connector.ErrNoSource) {
		t.Errorf("nobody reads: %v", err)
	}
}

// A slow source ends at its timeout and is told as a problem; the others still answer.
func TestASlowSourceEndsAtItsTimeout(t *testing.T) {
	connector.Register(connector.Kind{ID: "test-slow", Credentials: []string{connector.CredentialNone},
		New: func(map[string]string) (connector.Connector, error) { return slow{}, nil }})
	quick := crm()
	s, l := service(t, quick, connector.Source{Name: "slow", Kind: "test-slow", Everyone: true, Timeout: time.Second})
	type result struct {
		found connector.Found
		err   error
	}
	done := make(chan result, 1)
	go func() {
		found, err := s.Search(context.Background(), anna, "pump", nil, 20)
		done <- result{found, err}
	}()
	var found connector.Found
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		found = r.found
	case <-time.After(5 * time.Second):
		t.Fatal("the search still waits for the slow source after 5 s")
	}
	if len(found.Hits) != 3 || len(found.Problems) != 1 || !strings.Contains(found.Problems[0], "slow: did not answer within 1s") {
		t.Errorf("found %d hits, problems %q", len(found.Hits), found.Problems)
	}
	if !strings.Contains(l.all(), "search slow: failed (did not answer within 1s)") {
		t.Errorf("the timeout is not logged:\n%s", l.all())
	}
}

type slow struct{}

func (slow) Search(ctx context.Context, _ connector.Call, _ string, _ int) ([]connector.Hit, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (slow) Read(ctx context.Context, _ connector.Call, _ string) (connector.Record, error) {
	<-ctx.Done()
	return connector.Record{}, errors.New("secret-in-error " + ctx.Err().Error())
}

// What a connector says in an error never reaches the log or the answer: it could hold what the source should keep.
func TestTheWordsOfAFailingConnectorStayInside(t *testing.T) {
	connector.Register(connector.Kind{ID: "test-slow-read", Credentials: []string{connector.CredentialNone},
		New: func(map[string]string) (connector.Connector, error) { return slow{}, nil }})
	s, l := service(t, connector.Source{Name: "slowread", Kind: "test-slow-read", Everyone: true, Timeout: time.Second})
	_, err := s.Read(context.Background(), anna, "slowread:1")
	if err == nil || strings.Contains(err.Error(), "secret-in-error") || strings.Contains(l.all(), "secret-in-error") {
		t.Errorf("the words of the connector got out: %v\n%s", err, l.all())
	}
}

// A source checks its setup: a free name, a kind there is, its settings only, a way of the credential the kind takes,
// a timeout within the limits; a credential is never a setting.
func TestASourceChecksItsSetup(t *testing.T) {
	good := crm()
	if err := good.Validate(); err != nil || good.Timeout != connector.DefaultTimeout || good.Credential != connector.CredentialNone {
		t.Fatalf("a good source: %v %+v", err, good)
	}
	for what, change := range map[string]func(*connector.Source){
		"scheme of UnderDoc": func(s *connector.Source) { s.Name = "underdoc" },
		"scheme of the web":  func(s *connector.Source) { s.Name = "https" },
		"upper case":         func(s *connector.Source) { s.Name = "CRM" },
		"no kind":            func(s *connector.Source) { s.Kind = "nothing" },
		"unknown setting":    func(s *connector.Source) { s.Settings["password"] = "x" },
		"broken records":     func(s *connector.Source) { s.Settings["records"] = "[{" },
		"credential":         func(s *connector.Source) { s.Credential = connector.CredentialShared },
		"timeout":            func(s *connector.Source) { s.Timeout = 2 * time.Minute },
		"no setting":         func(s *connector.Source) { delete(s.Settings, "records") },
		"empty group":        func(s *connector.Source) { s.Groups = []string{""} },
	} {
		s := crm()
		change(&s)
		if err := s.Validate(); !errors.Is(err, connector.ErrSource) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// A source with a credential per person is ready only for those who gave theirs; each call carries the person's own.
func TestACredentialPerPerson(t *testing.T) {
	var seen []string
	var mu sync.Mutex
	connector.Register(connector.Kind{ID: "test-echo", Credentials: []string{connector.CredentialPerson},
		New: func(map[string]string) (connector.Connector, error) {
			return echo{see: func(c connector.Call) { mu.Lock(); seen = append(seen, string(c.Credential)); mu.Unlock() }}, nil
		}})
	src := connector.Source{Name: "mail", Kind: "test-echo", Everyone: true, Credential: connector.CredentialPerson}
	if err := src.Validate(); err != nil {
		t.Fatal(err)
	}
	s := &connector.Service{Sources: sources{src}, Secrets: secrets{connector.PersonSecret("mail", anna.ID): "anna-token"}}
	ctx := context.Background()
	usable, _ := s.Usable(ctx, bob)
	if len(usable) != 1 || usable[0].Ready {
		t.Errorf("bob without a credential: %+v", usable)
	}
	if _, err := s.Read(ctx, bob, "mail:1"); !errors.Is(err, connector.ErrNoCredential) {
		t.Errorf("bob reads without his credential: %v", err)
	}
	found, _ := s.Search(ctx, bob, "x", nil, 20)
	if len(found.Problems) != 1 || !strings.Contains(found.Problems[0], "credential") {
		t.Errorf("bob's search does not say what is missing: %+v", found)
	}
	if _, err := s.Read(ctx, anna, "mail:1"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "anna-token" {
		t.Errorf("the calls carried %q", seen)
	}
	if connector.PersonSecret("mail", anna.ID) == connector.PersonSecret("mail", bob.ID) || connector.PersonSecret("mail", anna.ID) == connector.SharedSecret("mail") {
		t.Error("the names of the credentials are not apart")
	}
}

type echo struct{ see func(connector.Call) }

func (e echo) Search(_ context.Context, c connector.Call, _ string, _ int) ([]connector.Hit, error) {
	e.see(c)
	return nil, nil
}

func (e echo) Read(_ context.Context, c connector.Call, ref string) (connector.Record, error) {
	e.see(c)
	return connector.Record{Ref: ref, Title: "x"}, nil
}
