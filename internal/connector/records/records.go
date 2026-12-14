// SPDX-License-Identifier: MIT

// Package records is a kind of connector whose records stand in its setting (T-31): a list in JSON, each record with an
// ID, a title, a text, fields and who may see it. It needs no outside system, so it serves to try the connectors out, to
// show a short list from elsewhere, and to test everything around them.
package records

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Ollornog/UnderDoc/internal/connector"
)

// Kind is the ID of the kind.
const Kind = "records"

func init() {
	connector.Register(connector.Kind{
		ID:          Kind,
		Name:        "Records",
		Description: "Records written into the setting as a JSON list; no outside system.",
		Settings: []connector.Setting{{Name: "records", Required: true, Description: `A JSON list of records: ` +
			`[{"id": "4711", "title": "…", "text": "…", "fields": {"status": "open"}, "logins": ["anna"], "groups": ["Sales"]}]; ` +
			`without logins and groups a record is for everyone who may use the source.`}},
		Credentials: []string{connector.CredentialNone},
		New:         newSource,
	})
}

type record struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Text   string            `json:"text"`
	Fields map[string]string `json:"fields"`
	Logins []string          `json:"logins"`
	Groups []string          `json:"groups"`
}

type source struct{ records []record }

func newSource(settings map[string]string) (connector.Connector, error) {
	var list []record
	dec := json.NewDecoder(strings.NewReader(settings["records"]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&list); err != nil {
		return nil, fmt.Errorf("records: not a JSON list of records: %v", err)
	}
	seen := map[string]bool{}
	for _, r := range list {
		if r.ID == "" || seen[r.ID] || !utf8.ValidString(r.ID) || strings.ContainsAny(r.ID, " \t\r\n") {
			return nil, errors.New("records: every record has an ID of its own, without spaces")
		}
		seen[r.ID] = true
	}
	return source{records: list}, nil
}

func (r record) audience() connector.Audience {
	return connector.Audience{Logins: r.Logins, Groups: r.Groups}
}

// Search finds the records that hold every word of the query in their title, text or fields, ignoring case, and
// leaves out those the person is not of the audience of.
func (s source) Search(ctx context.Context, c connector.Call, query string, limit int) ([]connector.Hit, error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil, nil
	}
	var out []connector.Hit
	for _, r := range s.records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !r.audience().Admits(c.Person) {
			continue
		}
		hay := strings.ToLower(r.Title + "\n" + r.Text)
		for _, k := range sortedKeys(r.Fields) {
			hay += "\n" + strings.ToLower(r.Fields[k])
		}
		if !all(words, func(w string) bool { return strings.Contains(hay, w) }) {
			continue
		}
		out = append(out, connector.Hit{Ref: r.ID, Title: r.Title, Excerpt: excerpt(r.Text, 160), Audience: r.audience()})
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// Read gives one record with its fields after its text.
func (s source) Read(_ context.Context, c connector.Call, ref string) (connector.Record, error) {
	i := slices.IndexFunc(s.records, func(r record) bool { return r.ID == ref })
	if i < 0 || !s.records[i].audience().Admits(c.Person) {
		return connector.Record{}, connector.ErrNotFound
	}
	r := s.records[i]
	text := r.Text
	if len(r.Fields) > 0 {
		var b strings.Builder
		b.WriteString(text)
		if text != "" {
			b.WriteString("\n\n")
		}
		for _, k := range sortedKeys(r.Fields) {
			fmt.Fprintf(&b, "- %s: %s\n", k, r.Fields[k])
		}
		text = strings.TrimRight(b.String(), "\n")
	}
	return connector.Record{Ref: r.ID, Title: r.Title, Text: text, Audience: r.audience()}, nil
}

// Field gives one field of the records named by keys (their IDs).
func (s source) Field(_ context.Context, c connector.Call, field string, keys []string) ([]connector.Value, error) {
	out := make([]connector.Value, len(keys))
	for i, key := range keys {
		j := slices.IndexFunc(s.records, func(r record) bool { return r.ID == key })
		if j < 0 || !s.records[j].audience().Admits(c.Person) {
			continue
		}
		out[i] = connector.Value{Value: s.records[j].Fields[field], Audience: s.records[j].audience()}
	}
	return out, nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func all(words []string, f func(string) bool) bool {
	for _, w := range words {
		if !f(w) {
			return false
		}
	}
	return true
}

func excerpt(text string, n int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n]) + "…"
}
