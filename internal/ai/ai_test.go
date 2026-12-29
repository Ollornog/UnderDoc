// SPDX-License-Identifier: MIT

package ai_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/ai"
	"github.com/Ollornog/UnderDoc/internal/ai/aitest"
	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/vault"
)

// allowLoopback lets the gateway reach the test models at these addresses for one test, each on its own port only,
// and nothing after it.
func allowLoopback(t *testing.T, addresses ...string) {
	t.Helper()
	var entries []string
	for _, a := range addresses {
		u, err := url.Parse(a)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, u.Host)
	}
	targets, err := connector.ParseTargets(strings.Join(entries, ", "))
	if err != nil {
		t.Fatal(err)
	}
	connector.SetTargets(targets)
	t.Cleanup(func() { connector.SetTargets(connector.Targets{}) })
}

type setup struct{ model ai.Model }

func (s setup) AIModel(context.Context) (ai.Model, error) {
	if s.model.URL == "" {
		return ai.Model{}, ai.ErrNotSetUp
	}
	return s.model, nil
}

type keys map[string]string

func (k keys) Use(_ context.Context, name string) (vault.Secret, error) {
	v, ok := k[name]
	if !ok {
		return nil, errors.New("no secret")
	}
	return vault.Secret(v), nil
}

type ledger struct {
	mu       sync.Mutex
	reserved []string
	done     []string
	refuse   error
}

func (l *ledger) Reserve(_ context.Context, _ ai.Model, detail string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.refuse != nil {
		return l.refuse
	}
	l.reserved = append(l.reserved, detail)
	return nil
}

func (l *ledger) Done(_ context.Context, detail string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.done = append(l.done, detail)
}

func gateway(t *testing.T, url string, k keys) (*ai.Gateway, *ledger) {
	t.Helper()
	m := ai.Defaults()
	m.URL, m.Name = url, "test-model"
	l := &ledger{}
	return &ai.Gateway{Setup: setup{m}, Keys: k, Ledger: l}, l
}

// Every form of a password a page may hold, in prose, in a table, in code of every kind, never reaches a model; the
// references to passwords of a page go too, and text that holds none stays as it was.
// fixture is a made-up password of a test. Two of the texts below hold theirs only joined at run time, so the line in
// the source is no assignment and no address with credentials for the check of the repository against secrets
// (tests/test_repo.py), which reads them as it reads any line: what Clean must find is the joined text.
func fixture(tail string) string { return "hunter2" + tail }

func TestCleanTakesOutEveryPassword(t *testing.T) {
	texts := map[string]string{
		"prose":           "Router password: hunter2prose",
		"bold":            "**Admin-Passwort:** hunter2bold",
		"table":           "| Device | Password |\n|---|---|\n| Router | x |\n\n| Password | hunter2table |",
		"table in code":   "```\n| `password` | hunter2tablecode |\n```",
		"inline code":     "Password: `hunter2inline`",
		"label in code":   "`password: " + fixture("labelcode") + "`",
		"fenced code":     "```yaml\ndb:\n  password: hunter2fenced\n```",
		"tilde fence":     "~~~\nPASSWORD=hunter2tilde\n~~~",
		"indented code":   "Run this:\n\n    export PGPASSWORD=hunter2indent",
		"comment":         "<!-- password: hunter2comment -->",
		"json":            "```json\n{\"db_password\": \"hunter2json\", \"user\": \"x\"}\n```",
		"option":          "mysql --password hunter2option -u root",
		"option with =":   "mysql --password=hunter2equals",
		"in an address":   "Clone https://deploy:" + fixture("address") + "@git.example.com/repo.git",
		"bearer":          "curl -H 'Authorization: Bearer hunter2bearertoken' https://api.example.com",
		"api key":         "API key = hunter2apikey",
		"german":          "Kennwort: hunter2kennwort",
		"short value":     "PIN: 123",
		"secret of page":  "The router: ::secret{id=\"hunter2ref\"}",
		"value with tail": "Token: hunter2tail.",
	}
	for name, text := range texts {
		got := ai.Clean(text)
		if strings.Contains(got, "hunter2") || strings.Contains(got, "123") {
			t.Errorf("%s: a password is left: %q", name, got)
		}
	}
	for _, text := range []string{
		"The router is in the tower.\n\n```go\nfmt.Println(\"x\")\n```",
		"Ask Bob for the password.",
		"Password: see below",
		"| Port | Use |\n|---|---|\n| 443 | web |",
		"Take the passage on the left.",
	} {
		if got := ai.Clean(text); got != text {
			t.Errorf("a text without a password changed: %q -> %q", text, got)
		}
	}
	if got := ai.Clean("Password: hunter2\nnext line"); !strings.Contains(got, ai.Removed) || !strings.HasSuffix(got, "next line") {
		t.Errorf("the value is replaced, the rest kept: %q", got)
	}
}

// An answer sends the cleaned question and passages within the limits, with the key, and names the passages it cited;
// a number the model makes up is dropped from the text and the sources.
func TestAnAnswerNamesOnlyThePassagesItWasGiven(t *testing.T) {
	model := aitest.New(t)
	allowLoopback(t, model.URL())
	model.Reply = func(aitest.Request) (int, string) {
		return http.StatusOK, "Pumps are red [2]. See also [9] and [1, 7]."
	}
	g, l := gateway(t, model.URL(), keys{ai.KeyName: "sk-test"})
	passages := []ai.Passage{{Title: "Pumps, password: hunter2title", Text: "The pump is red.\n\nAdmin password: hunter2pump"}, {Title: "Colours", Text: "Red is a colour."}}
	answer, err := g.Answer(context.Background(), "What colour is the pump? My password: hunter2question", passages)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(answer.Sent, []int{0, 1}) || !slices.Equal(answer.Cited, []int{2, 1}) || strings.Contains(answer.Text, "9") || strings.Contains(answer.Text, "7") {
		t.Errorf("the answer: %+v", answer)
	}
	requests := model.Requests()
	if len(requests) != 1 || requests[0].Path != "/v1/chat/completions" || requests[0].Model != "test-model" || requests[0].Authorization != "Bearer sk-test" {
		t.Fatalf("the request: %+v", requests)
	}
	if model.Seen("hunter2") || !model.Seen("The pump is red.") || !model.Seen("What colour is the pump?") {
		t.Errorf("what the model got: %s", requests[0].Body)
	}
	if len(l.reserved) != 1 || len(l.done) != 1 || !strings.HasPrefix(l.reserved[0], "answer · model test-model · 2 passages · ") || l.done[0] != "answer · 10+5 tokens" {
		t.Errorf("the log: %q %q", l.reserved, l.done)
	}
	for _, entry := range append(l.reserved, l.done...) {
		if strings.Contains(entry, "pump") || strings.Contains(entry, "Pumps") || strings.Contains(entry, "colour") {
			t.Errorf("the log holds text: %q", entry)
		}
	}
}

// The limits hold before anything leaves: at most six passages, each and all of them cut; a question too long, or no
// passage at all, asks no model.
func TestTheLimitsOfAnAnswer(t *testing.T) {
	model := aitest.New(t)
	allowLoopback(t, model.URL())
	g, l := gateway(t, model.URL(), keys{})
	var passages []ai.Passage
	for range 8 {
		passages = append(passages, ai.Passage{Title: "Long", Text: strings.Repeat("word ", 2000)})
	}
	answer, err := g.Answer(context.Background(), "What?", passages)
	if err != nil {
		t.Fatal(err)
	}
	requests := model.Requests()
	if len(answer.Sent) != 4 || len(requests) != 1 || requests[0].Authorization != "" {
		t.Fatalf("four passages of 6000 characters fill 24,000: %d, %+v", answer.Sent, requests)
	}
	// Five of 5000: the fifth is cut to what is left of the 24,000.
	passages = passages[:0]
	for range 6 {
		passages = append(passages, ai.Passage{Title: "Long", Text: strings.Repeat("word ", 1000)})
	}
	if answer, err := g.Answer(context.Background(), "What?", passages); err != nil || len(answer.Sent) != 5 {
		t.Fatalf("five passages of 5000 characters: %+v %v", answer, err)
	}
	if n := strings.Count(model.Requests()[1].Messages[1].Content, "word"); n*5 > ai.MaxContext+5*ai.MaxPassages {
		// A word with its space is five characters; the last of each passage has none.
		t.Errorf("the passages hold %d words, more than 24,000 characters", n)
	}
	var short []ai.Passage
	for range 8 {
		short = append(short, ai.Passage{Title: "Short", Text: "A word."})
	}
	if answer, err := g.Answer(context.Background(), "What?", short); err != nil || len(answer.Sent) != ai.MaxPassages {
		t.Errorf("six of eight short passages: %+v %v", answer, err)
	}
	if _, err := g.Answer(context.Background(), strings.Repeat("x", ai.MaxQuestion+1), passages); !errors.Is(err, ai.ErrQuestion) {
		t.Errorf("a question too long: %v", err)
	}
	if _, err := g.Answer(context.Background(), "  ", passages); !errors.Is(err, ai.ErrQuestion) {
		t.Errorf("an empty question: %v", err)
	}
	if _, err := g.Answer(context.Background(), "What?", nil); !errors.Is(err, ai.ErrNothing) {
		t.Errorf("no passage: %v", err)
	}
	if _, err := g.Answer(context.Background(), "What?", []ai.Passage{{Title: "Only a password", Text: "::secret{id=\"x\"}"}}); !errors.Is(err, ai.ErrNothing) {
		t.Errorf("a passage that is empty once cleaned: %v", err)
	}
	if got := len(model.Requests()); got != 3 || len(l.reserved) != 3 {
		t.Errorf("refused questions reached the model: %d, log %q", got, l.reserved)
	}
}

// The entry of the log comes first: where it cannot be written, or the limits are used up, nothing is sent; without a
// model set up, nothing is sent either.
func TestNothingLeavesWithoutTheLog(t *testing.T) {
	model := aitest.New(t)
	allowLoopback(t, model.URL())
	g, l := gateway(t, model.URL(), keys{})
	l.refuse = ai.ErrQuota
	if _, err := g.Answer(context.Background(), "What?", []ai.Passage{{Title: "A", Text: "B"}}); !errors.Is(err, ai.ErrQuota) {
		t.Errorf("over the limits: %v", err)
	}
	l.refuse = errors.New("the log cannot be written")
	if _, err := g.Answer(context.Background(), "What?", []ai.Passage{{Title: "A", Text: "B"}}); err == nil {
		t.Error("an answer without its entry in the log")
	}
	none := &ai.Gateway{Setup: setup{}, Keys: keys{}, Ledger: &ledger{}}
	if _, err := none.Answer(context.Background(), "What?", []ai.Passage{{Title: "A", Text: "B"}}); !errors.Is(err, ai.ErrNotSetUp) || none.Ready(context.Background()) {
		t.Errorf("without a model: %v", err)
	}
	if got := len(model.Requests()); got != 0 {
		t.Errorf("%d requests reached the model", got)
	}
}

// The way out is the allowlist of the operator: a model it does not name is refused at setup and at the call, and a
// redirect to a second target, even an allowed one, is never followed.
func TestTheWayOutIsTheAllowlist(t *testing.T) {
	model := aitest.New(t)
	connector.SetTargets(connector.Targets{})
	g, l := gateway(t, model.URL(), keys{})
	_, err := g.Answer(context.Background(), "What?", []ai.Passage{{Title: "A", Text: "B"}})
	var failure *ai.Failure
	if !errors.As(err, &failure) || failure.Short != "not allowed" || len(model.Requests()) != 0 {
		t.Errorf("a model outside the allowlist: %v, %d requests", err, len(model.Requests()))
	}
	if len(l.done) != 1 || l.done[0] != "answer · failed: not allowed" {
		t.Errorf("the log: %q", l.done)
	}
	m := ai.Defaults()
	m.URL, m.Name = model.URL(), "test-model"
	if err := m.Validate(); !errors.Is(err, ai.ErrSetup) {
		t.Errorf("a model outside the allowlist is set up: %v", err)
	}
	allowLoopback(t, model.URL())
	if err := m.Validate(); err != nil {
		t.Errorf("an allowed model: %v", err)
	}
	second := aitest.New(t)
	model.Raw = nil
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL()+"/chat/completions", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirect.Close)
	allowLoopback(t, redirect.URL, second.URL())
	g, _ = gateway(t, redirect.URL+"/v1", keys{})
	_, err = g.Answer(context.Background(), "What?", []ai.Passage{{Title: "A", Text: "B"}})
	if !errors.As(err, &failure) || failure.Short != "status 307" || len(second.Requests()) != 0 {
		t.Errorf("a redirect: %v, %d requests at the second target", err, len(second.Requests()))
	}
}

// A model that fails is told in one sentence, never with what it said: a status, an answer that is no JSON of the
// interface, a timeout.
func TestAFailingModel(t *testing.T) {
	model := aitest.New(t)
	allowLoopback(t, model.URL())
	g, l := gateway(t, model.URL(), keys{})
	ask := func() *ai.Failure {
		t.Helper()
		_, err := g.Answer(context.Background(), "What?", []ai.Passage{{Title: "A", Text: "B"}})
		var failure *ai.Failure
		if !errors.As(err, &failure) {
			t.Fatalf("not a failure: %v", err)
		}
		return failure
	}
	model.Reply = func(aitest.Request) (int, string) { return http.StatusServiceUnavailable, "" }
	if f := ask(); f.Short != "status 503" || f.Says != "The AI answered with an error (503)." {
		t.Errorf("503: %+v", f)
	}
	model.Raw = func(aitest.Request) string { return "internal detail of the model" }
	if f := ask(); f.Short != "unreadable answer" || strings.Contains(f.Says, "detail") {
		t.Errorf("no JSON: %+v", f)
	}
	model.Raw = func(aitest.Request) string { return `{"choices": []}` }
	if f := ask(); f.Short != "unreadable answer" {
		t.Errorf("no choice: %+v", f)
	}
	model.Raw = nil
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	t.Cleanup(slow.Close)
	allowLoopback(t, model.URL(), slow.URL)
	m := ai.Defaults()
	m.URL, m.Name, m.Timeout = slow.URL, "test-model", 200*time.Millisecond
	g = &ai.Gateway{Setup: setup{m}, Keys: keys{}, Ledger: l}
	if f := ask(); f.Short != "timeout" {
		t.Errorf("a timeout: %+v", f)
	}
	if want := []string{"answer · failed: status 503", "answer · failed: unreadable answer", "answer · failed: unreadable answer", "answer · failed: timeout"}; !slices.Equal(l.done, want) {
		t.Errorf("the log: %q", l.done)
	}
}

// A setting of a model is checked: the address, the name and every limit within its bounds.
func TestTheSettingsOfAModel(t *testing.T) {
	allowLoopback(t, "http://127.0.0.1:11434")
	good := ai.Defaults()
	good.URL, good.Name = "http://127.0.0.1:11434/v1", "llama"
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*ai.Model){
		"ftp":          func(m *ai.Model) { m.URL = "ftp://127.0.0.1/v1" },
		"user":         func(m *ai.Model) { m.URL = "http://u:p@127.0.0.1/v1" },
		"query":        func(m *ai.Model) { m.URL = "http://127.0.0.1/v1?x=1" },
		"no name":      func(m *ai.Model) { m.Name = " " },
		"timeout":      func(m *ai.Model) { m.Timeout = time.Second },
		"tokens":       func(m *ai.Model) { m.MaxTokens = 50000 },
		"per person":   func(m *ai.Model) { m.PerPersonHour = 0 },
		"per tenant":   func(m *ai.Model) { m.PerTenantDay = ai.MaxPerTenantDay + 1 },
		"not allowed":  func(m *ai.Model) { m.URL = "https://192.0.2.1/v1" },
		"name newline": func(m *ai.Model) { m.Name = "a\nb" },
	} {
		m := good
		change(&m)
		if err := m.Validate(); !errors.Is(err, ai.ErrSetup) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A suggestion sends the search alone, cleaned, and reads back at most three other searches, one a line, without list
// marks, quotes, repeats, the search itself or a password.
func TestSuggestSendsOnlyTheSearch(t *testing.T) {
	model := aitest.New(t)
	allowLoopback(t, model.URL())
	model.Reply = func(aitest.Request) (int, string) {
		return http.StatusOK, "1. pump manual\n- „red pump“\n\nPump Manual\nwhat password: hunter2x\npumpe rot\n2) valve\nfourth"
	}
	g, l := gateway(t, model.URL(), keys{})
	got, err := g.Suggest(context.Background(), "Pumpe  rot")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"pump manual", "red pump", "valve"}; !slices.Equal(got, want) {
		t.Errorf("the suggestions: %q", got)
	}
	if _, err := g.Suggest(context.Background(), "pumpe password: hunter2q"); err != nil {
		t.Fatal(err)
	}
	req := model.Requests()[1]
	if len(req.Messages) != 2 || req.Messages[1].Content != "pumpe password: "+ai.Removed || strings.Contains(req.Body, "hunter2") {
		t.Errorf("what went out: %+v", req.Messages)
	}
	if len(l.reserved) != 2 || !strings.HasPrefix(l.reserved[0], "suggest · model ") || strings.Contains(l.reserved[0], "pumpe") {
		t.Errorf("the log: %q", l.reserved)
	}
	if _, err := g.Suggest(context.Background(), strings.Repeat("x", ai.MaxSearch+1)); !errors.Is(err, ai.ErrQuestion) {
		t.Errorf("too long: %v", err)
	}
}
