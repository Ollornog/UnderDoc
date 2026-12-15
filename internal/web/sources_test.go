// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/connector"
	_ "github.com/Ollornog/UnderDoc/internal/connector/builtin"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/sheet"
	"github.com/Ollornog/UnderDoc/internal/vault"
)

// The sources of outside systems (T-31, docs/connectors.md) through the web and MCP.

type sourceSite struct {
	*site
	db *db.DB
}

func withSources(t *testing.T, modules string) *sourceSite {
	t.Helper()
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	v, err := vault.New(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatal(err)
	}
	policy, err := module.ParsePolicy(modules)
	if err != nil {
		t.Fatal(err)
	}
	return &sourceSite{site: newSite(t, Options{DB: database, Vault: v, Modules: policy}, sample), db: database}
}

const crmSetup = `{"kind": "records", "title": "Customers", "groups": ["editors"], "settings": {"records": ` +
	`"[{\"id\": \"4711\", \"title\": \"Pump offer\", \"text\": \"Offer for the pump.\", \"fields\": {\"status\": \"open\"}}, ` +
	`{\"id\": \"4712\", \"title\": \"Pump salary\", \"text\": \"Only for anna.\", \"logins\": [\"anna\"]}]"}}`

func init() {
	// A kind that takes a credential per person and tells only whether one came with the call, never its value.
	connector.Register(connector.Kind{ID: "test-credential", Credentials: []string{connector.CredentialPerson, connector.CredentialShared},
		New: func(map[string]string) (connector.Connector, error) { return credentialSource{}, nil }})
}

type credentialSource struct{}

func (credentialSource) Search(_ context.Context, c connector.Call, _ string, _ int) ([]connector.Hit, error) {
	return []connector.Hit{{Ref: "1", Title: map[bool]string{true: "with a credential", false: "without"}[len(c.Credential) > 0]}}, nil
}

func (credentialSource) Actions() []connector.Action {
	return []connector.Action{{Name: "note", Description: "Leave a note.", Inputs: []connector.Setting{{Name: "text", Required: true}},
		Run: func(_ context.Context, c connector.Call, input map[string]string) (string, error) {
			return "noted for " + c.Person.Login + ": " + input["text"], nil
		}}}
}

func (credentialSource) Read(_ context.Context, c connector.Call, ref string) (connector.Record, error) {
	return connector.Record{Ref: ref, Title: "record", Text: map[bool]string{true: "with a credential", false: "without"}[len(c.Credential) > 0]}, nil
}

// Administrators set a source up; it is for whom it is set up, and each sees only the records the outside system names
// them for. Others do not learn that it exists; agents, keys and people who do not administer set nothing up.
func TestSourcesThroughTheWeb(t *testing.T) {
	s := withSources(t, "documents,files,sources")
	if r := s.send(http.MethodPut, "/api/sources/crm", crmSetup, carlOf); r.Code != http.StatusForbidden {
		t.Errorf("carl sets up a source: %d", r.Code)
	}
	if r := s.send(http.MethodPut, "/api/sources/crm", crmSetup, merged2(annasAgent, sameSite)); r.Code != http.StatusForbidden {
		t.Errorf("anna's agent sets up a source: %d", r.Code)
	}
	if r := s.send(http.MethodPut, "/api/sources/crm", strings.Replace(crmSetup, `"settings"`, `"settings": {"password": "x"}, "x"`, 1), sameSite); r.Code != http.StatusBadRequest {
		t.Errorf("a setting the kind does not name: %d %s", r.Code, r.Body)
	}
	if r := s.send(http.MethodPut, "/api/sources/underdoc", crmSetup, sameSite); r.Code != http.StatusBadRequest {
		t.Errorf("a source named like UnderDoc's own addresses: %d", r.Code)
	}
	if r := s.send(http.MethodPut, "/api/sources/crm", crmSetup, sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("anna sets up crm: %d %s", r.Code, r.Body)
	}
	type listing struct {
		Sources []apiSource      `json:"sources"`
		Setup   []apiSourceSetup `json:"setup"`
		Kinds   []apiKind        `json:"kinds"`
	}
	if l := decode[listing](t, s.getWith("/api/sources", carlOf)); len(l.Sources) != 1 || !l.Sources[0].Ready || l.Setup != nil || l.Kinds != nil {
		t.Errorf("carl's sources: %+v", l)
	}
	if l := decode[listing](t, s.getWith("/api/sources", plain)); len(l.Sources) != 0 {
		t.Errorf("bob sees a source not for him: %+v", l)
	}
	// A local group of UnderDoc lets in as a group of the gate does.
	bobID := decode[apiState](t, s.getWith("/api/state", plain)).User.ID
	field, err := s.db.CreateGroup(inMain(), db.Actor{ID: "1007", Admin: true}, "Field team", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.SetMember(inMain(), db.Actor{ID: "1007", Admin: true}, field.ID, bobID, true); err != nil {
		t.Fatal(err)
	}
	if r := s.send(http.MethodPut, "/api/sources/field", strings.Replace(crmSetup, `"editors"`, `"Field team"`, 1), sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("anna sets up field: %d %s", r.Code, r.Body)
	}
	if l := decode[listing](t, s.getWith("/api/sources", plain)); len(l.Sources) != 1 || l.Sources[0].Name != "field" {
		t.Errorf("bob, in the local group Field team: %+v", l)
	}
	if l := decode[listing](t, s.getWith("/api/sources", carlOf)); len(l.Sources) != 1 || l.Sources[0].Name != "crm" {
		t.Errorf("carl, not in Field team: %+v", l)
	}
	type found struct {
		Hits []apiSourceHit `json:"hits"`
	}
	hits := decode[found](t, s.getWith("/api/sources/search?q=pump", carlOf)).Hits
	if len(hits) != 1 || hits[0].URI != "crm:4711" {
		t.Errorf("carl finds %+v", hits)
	}
	if r := s.getWith("/api/sources/search?q=pump&source=crm", plain); r.Code != http.StatusNotFound {
		t.Errorf("bob searches crm by name: %d", r.Code)
	}
	if r := s.getWith("/api/sources/read?uri="+url.QueryEscape("crm:4712"), carlOf); r.Code != http.StatusNotFound {
		t.Errorf("carl reads anna's record: %d", r.Code)
	}
	missing := s.getWith("/api/sources/read?uri="+url.QueryEscape("crm:9999"), carlOf)
	hidden := s.getWith("/api/sources/read?uri="+url.QueryEscape("crm:4712"), carlOf)
	if missing.Code != hidden.Code || missing.Body.String() != hidden.Body.String() {
		t.Errorf("a record not there and one not for carl answer differently: %s / %s", missing.Body, hidden.Body)
	}
	if r := s.getWith("/api/sources/read?uri="+url.QueryEscape("crm:4711"), carlOf); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "status: open") {
		t.Errorf("carl reads 4711: %d %s", r.Code, r.Body)
	}
	// Every call is logged as the person's.
	entries, err := s.db.LogEntries(inMain(), db.Actor{Admin: true}, db.LogFilter{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	var details []string
	for _, e := range entries {
		if e.Action == db.LogSource {
			details = append(details, e.Detail)
		}
	}
	for _, want := range []string{"set up crm (records)", "search crm: 1 hits", "read crm:4711", "read crm:4712: not found"} {
		if !slices.Contains(details, want) {
			t.Errorf("the log has no %q: %q", want, details)
		}
	}
	if r := s.send(http.MethodDelete, "/api/sources/crm", "", carlOf); r.Code != http.StatusForbidden {
		t.Errorf("carl removes crm: %d", r.Code)
	}
	if r := s.send(http.MethodDelete, "/api/sources/crm", "", sameSite); r.Code != http.StatusNoContent {
		t.Errorf("anna removes crm: %d", r.Code)
	}
	if l := decode[listing](t, s.getWith("/api/sources", carlOf)); len(l.Sources) != 0 {
		t.Errorf("crm is still there: %+v", l)
	}
}

// A credential goes in and never comes out: not in an answer, not in the log; per person each gives their own in the
// browser, never an agent; removing the source takes every credential of it.
func TestASourceCredentialNeverComesOut(t *testing.T) {
	s := withSources(t, "documents,files,sources")
	const setup = `{"kind": "test-credential", "everyone": true, "credential": "person"}`
	if r := s.send(http.MethodPut, "/api/sources/mail", setup, sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("set up: %d %s", r.Code, r.Body)
	}
	// A value made for this run, so nothing in the code looks like a credential and every leak of it is this one.
	mark := "given-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	if r := s.send(http.MethodPut, "/api/sources/mail/my-secret", `{"value": "`+mark+`"}`, merged2(bobsAgent, sameSite)); r.Code != http.StatusForbidden {
		t.Errorf("bob's agent gives a credential: %d", r.Code)
	}
	if r := s.send(http.MethodPut, "/api/sources/mail/secret", `{"value": "`+mark+`"}`, sameSite); r.Code != http.StatusNotFound {
		t.Errorf("a credential for everyone on a source per person: %d", r.Code)
	}
	if r := s.getWith("/api/sources/read?uri=mail:1", plain); r.Code != http.StatusConflict || !strings.Contains(r.Body.String(), "credential") {
		t.Errorf("bob without his credential: %d %s", r.Code, r.Body)
	}
	if r := s.send(http.MethodPut, "/api/sources/mail/my-secret", `{"value": "`+mark+`"}`, plain); r.Code != http.StatusNoContent {
		t.Fatalf("bob gives his credential: %d %s", r.Code, r.Body)
	}
	if r := s.getWith("/api/sources/read?uri=mail:1", plain); !strings.Contains(r.Body.String(), "with a credential") {
		t.Errorf("bob's call carries no credential: %s", r.Body)
	}
	if r := s.getWith("/api/sources/read?uri=mail:1", carlOf); r.Code != http.StatusConflict {
		t.Errorf("carl uses bob's credential: %d %s", r.Code, r.Body)
	}
	for _, target := range []string{"/api/sources", "/api/sources/search?q=x", "/api/sources/read?uri=mail:1"} {
		for _, headers := range []map[string]string{plain, gateHeaders} {
			if r := s.getWith(target, headers); strings.Contains(r.Body.String(), mark) {
				t.Errorf("%s answers the credential: %s", target, r.Body)
			}
		}
	}
	entries, _ := s.db.LogEntries(inMain(), db.Actor{Admin: true}, db.LogFilter{Limit: 500})
	for _, e := range entries {
		if strings.Contains(e.Detail, mark) {
			t.Errorf("the log holds the credential: %+v", e)
		}
	}
	bobID := decode[apiState](t, s.getWith("/api/state", plain)).User.ID
	if _, err := s.db.SealedSecret(inMain(), connector.PersonSecret("mail", bobID)); err != nil {
		t.Fatalf("bob's credential is not kept sealed under its name: %v", err)
	}
	if r := s.send(http.MethodDelete, "/api/sources/mail", "", sameSite); r.Code != http.StatusNoContent {
		t.Fatal(r.Code)
	}
	if _, err := s.db.SealedSecret(inMain(), connector.PersonSecret("mail", bobID)); err == nil {
		t.Error("bob's credential outlives the source")
	}
}

// Agents reach the sources through source_search and source_read, only where they may use one; a source that keeps
// agents out, and the module switched off, leave no tool.
func TestSourcesThroughMCP(t *testing.T) {
	s := withSources(t, "documents,files,sources")
	if r := s.send(http.MethodPut, "/api/sources/crm", strings.Replace(crmSetup, `"groups": ["editors"]`, `"everyone": true`, 1), sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("set up: %d %s", r.Code, r.Body)
	}
	tools := func(headers map[string]string) []string {
		list, err := mcpSession(t, s.http, headers).ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range list.Tools {
			names = append(names, tool.Name)
		}
		return names
	}
	if names := tools(annasAgent); !slices.Contains(names, "source_search") || !slices.Contains(names, "source_read") {
		t.Fatalf("anna's agent has no source tools: %q", names)
	}
	session := mcpSession(t, s.http, bobsAgent)
	out, isErr := call(t, session, "source_search", map[string]any{"query": "pump"})
	if isErr || !strings.HasPrefix(out, "Search for: pump\n") || !strings.Contains(out, "crm:4711") || strings.Contains(out, "4712") || !strings.Contains(out, "1 of 1 found.") {
		t.Errorf("bob's agent searches: %s", out)
	}
	if !strings.Contains(out, "<<<") {
		t.Errorf("the hits of an outside system stand outside the border: %s", out)
	}
	if out, isErr := call(t, session, "source_search", map[string]any{"query": "  "}); !isErr || !strings.Contains(out, "query") {
		t.Errorf("an empty search: %s", out)
	}
	out, isErr = call(t, session, "source_read", map[string]any{"uri": "crm:4711"})
	if isErr || !strings.Contains(out, "Offer for the pump.") || !strings.Contains(out, "<<<") {
		t.Errorf("bob's agent reads 4711: %s", out)
	}
	missing, _ := call(t, session, "source_read", map[string]any{"uri": "crm:9999"})
	hidden, _ := call(t, session, "source_read", map[string]any{"uri": "crm:4712"})
	if strings.ReplaceAll(missing, "9999", "x") != strings.ReplaceAll(hidden, "4712", "x") {
		t.Errorf("not there and not for bob answer differently: %s / %s", missing, hidden)
	}
	// Kept out of agents: the tools go.
	if r := s.send(http.MethodPut, "/api/sources/crm", strings.Replace(crmSetup, `"groups": ["editors"]`, `"everyone": true, "no_agents": true`, 1), sameSite); r.Code != http.StatusNoContent {
		t.Fatal(r.Code)
	}
	if names := tools(annasAgent); slices.Contains(names, "source_search") {
		t.Errorf("a source that keeps agents out leaves a tool: %q", names)
	}
	if r := s.getWith("/api/sources/read?uri=crm:4711", merged2(bobsAgent, sameSite)); r.Code != http.StatusNotFound {
		t.Errorf("an agent through the API: %d", r.Code)
	}
}

// source_search takes its arguments as agents send them, as search does (T-62): the words also as q, text, suche or
// begriff, the sources as a list, a string of names or a JSON list in a string, empty names dropped. A source the
// person may not use stays refused in every form.
func TestSourceSearchTakesArgumentsAsAgentsSend(t *testing.T) {
	s := withSources(t, "documents,files,sources")
	if r := s.send(http.MethodPut, "/api/sources/crm", strings.Replace(crmSetup, `"groups": ["editors"]`, `"everyone": true`, 1), sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("set up: %d %s", r.Code, r.Body)
	}
	session := mcpSession(t, s.http, bobsAgent)
	for _, args := range []map[string]any{
		{"q": "pump"}, {"text": "pump"}, {"suche": "pump"}, {"begriff": "pump"},
		{"query": "pump", "sources": []string{"crm"}}, {"query": "pump", "sources": "crm"},
		{"query": "pump", "sources": `["crm"]`}, {"query": "pump", "sources": "crm, "}, {"query": "pump", "sources": ""},
	} {
		if out, isErr := call(t, session, "source_search", args); isErr || !strings.HasPrefix(out, "Search for: pump\n") || !strings.Contains(out, "crm:4711") {
			t.Errorf("source_search %v: %s", args, out)
		}
	}
	for _, sources := range []any{"crm other", []string{"other"}, `["crm","other"]`} {
		if out, isErr := call(t, session, "source_search", map[string]any{"query": "pump", "sources": sources}); !isErr || !strings.Contains(out, "sources:") {
			t.Errorf("a source bob may not use, as %#v: %s", sources, out)
		}
	}
}

// Switched off, the module leaves no route and no tool, and its sources stay as they were (ADR-25).
func TestSourcesOff(t *testing.T) {
	s := withSources(t, "documents,files,sources:off")
	for _, target := range []string{"/api/sources", "/api/sources/search?q=x", "/api/sources/read?uri=crm:1"} {
		if r := s.get(target); r.Code != http.StatusNotFound {
			t.Errorf("%s answers %d with the module off", target, r.Code)
		}
	}
	if r := s.send(http.MethodPut, "/api/sources/crm", crmSetup, sameSite); r.Code != http.StatusNotFound {
		t.Errorf("a source set up with the module off: %d", r.Code)
	}
	list, err := mcpSession(t, s.http, annasAgent).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if strings.HasPrefix(tool.Name, "source_") {
			t.Errorf("the tool %s with the module off", tool.Name)
		}
	}
}

// A kind may bring actions that act in the outside system: each a tool of its own for whoever may use the source, the
// same through the API, with only the inputs it names, every run logged.
func TestSourceActions(t *testing.T) {
	s := withSources(t, "documents,files,sources")
	if r := s.send(http.MethodPut, "/api/sources/desk", `{"kind": "test-credential", "groups": ["editors", "ops"], "credential": "shared"}`, sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("set up: %d %s", r.Code, r.Body)
	}
	if r := s.send(http.MethodPut, "/api/sources/desk/secret", `{"value": "shared-token"}`, sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("the credential for everyone: %d %s", r.Code, r.Body)
	}
	if r := s.send(http.MethodPut, "/api/sources/desk/my-secret", `{"value": "own"}`, carlOf); r.Code != http.StatusNotFound {
		t.Errorf("a credential of one's own on a source with one for everyone: %d", r.Code)
	}
	list, err := mcpSession(t, s.http, annasAgent).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(list.Tools, func(tool *mcp.Tool) bool { return tool.Name == "act_desk_note" }) {
		t.Fatalf("anna's agent (ops) has no act_desk_note")
	}
	out, isErr := call(t, mcpSession(t, s.http, annasAgent), "act_desk_note", map[string]any{"input": map[string]any{"text": "call back"}})
	if isErr || !strings.Contains(out, "noted for anna: call back") || !strings.Contains(out, "<<<") {
		t.Errorf("the action through MCP: %s", out)
	}
	list, _ = mcpSession(t, s.http, bobsAgent).ListTools(context.Background(), nil)
	if slices.ContainsFunc(list.Tools, func(tool *mcp.Tool) bool { return strings.HasPrefix(tool.Name, "act_") }) {
		t.Error("bob's agent gets an action of a source not for him")
	}
	if r := s.send(http.MethodPost, "/api/sources/desk/actions/note", `{"input": {"text": "x"}}`, plain); r.Code != http.StatusNotFound {
		t.Errorf("bob runs the action: %d", r.Code)
	}
	if r := s.send(http.MethodPost, "/api/sources/desk/actions/note", `{"input": {"text": "x", "to": "everyone"}}`, carlOf); r.Code != http.StatusBadRequest {
		t.Errorf("an input the action does not name: %d %s", r.Code, r.Body)
	}
	if r := s.send(http.MethodPost, "/api/sources/desk/actions/note", `{"input": {}}`, carlOf); r.Code != http.StatusBadRequest {
		t.Errorf("without the required input: %d %s", r.Code, r.Body)
	}
	if r := s.send(http.MethodPost, "/api/sources/desk/actions/note", `{"input": {"text": "hello"}}`, carlOf); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "noted for carl: hello") {
		t.Errorf("carl runs it: %d %s", r.Code, r.Body)
	}
	entries, _ := s.db.LogEntries(inMain(), db.Actor{Admin: true}, db.LogFilter{Limit: 500})
	n := 0
	for _, e := range entries {
		if e.Action == db.LogSource && e.Detail == "act desk.note" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d runs of desk.note logged, want 2", n)
	}
}

// A data page reads the fields of an outside system, <system>:<field>, for its reader (T-30, T-31): keyed by a column
// of its file, each reader sees only the values of the records the system names them for; a reader the source is not
// for gets the same sentence as for a system that is not there; with the module off the table says it is not connected.
func TestDataPageFieldsOfASource(t *testing.T) {
	f := withFiles(t)
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	v, err := vault.New(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatal(err)
	}
	site := func(modules string) {
		policy, err := module.ParsePolicy(modules)
		if err != nil {
			t.Fatal(err)
		}
		options := Options{DB: f.db, Store: f.store, Vault: v, Modules: policy}
		options.Sheets = sheet.NewCache(f.store, slog.New(slog.DiscardHandler))
		f.db.SetSheets(options.Sheets)
		f.site = newSite(t, options, sample)
	}
	site("documents,files,sources")
	f.send(http.MethodGet, "/api/state", "", plain)
	f.send(http.MethodGet, "/api/state", "", carlOf)
	if r := f.send(http.MethodPut, "/api/sources/crm", strings.Replace(crmSetup, `"groups": ["editors"]`, `"everyone": true`, 1), sameSite); r.Code != http.StatusNoContent {
		t.Fatalf("set up: %d %s", r.Code, r.Body)
	}
	team := f.sharedCollection(`{"title":"Team"}`, sameSite)
	files := f.root(nil, "tenant")
	csv := decode[finished](t, f.put(nil, `"parent":"`+files.ID+`"`, "offers.csv", []byte("Offer,Number\nPump,4711\nSalary,4712\n"), 1<<16)).ID
	page := dataPage(t, f, team.ID, "Offers", "```data\nsource: underdoc:"+csv+"\nkey: Number\ncolumns: Offer, crm:status, crm:title\n```",
		"```data\nsource: underdoc:"+csv+"\nkey: Number\ncolumns: Offer, nowhere:status\n```")
	table := func(headers map[string]string, block int) string {
		return decode[apiDocument](t, f.getWith("/api/doc/"+page, headers)).Blocks[block].HTML
	}
	if got := table(gateHeaders, 0); !strings.Contains(got, "<td>Pump</td><td>open</td><td></td>") || !strings.Contains(got, "<td>Salary</td><td></td><td></td>") {
		t.Errorf("anna's table:\n%s", got)
	}
	if got := table(carlOf, 0); !strings.Contains(got, "<td>Pump</td><td>open</td>") {
		t.Errorf("carl's table:\n%s", got)
	}
	// Bob may not use crm: the same sentence as for a system that is not there.
	if r := f.send(http.MethodPut, "/api/sources/crm", strings.Replace(crmSetup, `"groups": ["editors"]`, `"groups": ["ops"]`, 1), sameSite); r.Code != http.StatusNoContent {
		t.Fatal(r.Code)
	}
	bobs, missing := table(plain, 0), table(plain, 1)
	if strings.Contains(bobs, "<td>open</td>") || !strings.Contains(bobs, "crm is no source you may use") || !strings.Contains(missing, "nowhere is no source you may use") {
		t.Errorf("bob's tables:\n%s\n%s", bobs, missing)
	}
	// Off: not connected, nothing asked.
	site("documents,files,sources:off")
	if got := table(gateHeaders, 0); strings.Contains(got, "<td>open</td>") || !strings.Contains(got, "not connected yet") {
		t.Errorf("with the module off:\n%s", got)
	}
}
