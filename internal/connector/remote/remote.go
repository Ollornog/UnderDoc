// SPDX-License-Identifier: MIT

// Package remote is the kind of connector for a service of one's own that speaks a small protocol over HTTPS (T-31,
// docs/connectors.md): a private connector plugs in there without a build of UnderDoc. UnderDoc posts JSON to
// <url>/search, <url>/read and <url>/field, with the person who asks and, where the source has one, the credential as a
// bearer token; the service answers JSON. It follows no redirect, reads at most 4 MiB of an answer and reaches only the
// targets the operator allows (connector.HTTPClient, T-99).
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/connector"
)

// Kind is the ID of the kind.
const Kind = "remote"

// maxAnswer is the most of an answer that is read.
const maxAnswer = 4 << 20

func init() {
	connector.Register(connector.Kind{
		ID:          Kind,
		Name:        "Service of your own",
		Description: "A service that speaks UnderDoc's protocol for sources over HTTPS (docs/connectors.md).",
		Settings: []connector.Setting{{Name: "url", Required: true,
			Description: "The address of the service, such as https://crm-bridge.example.com/underdoc; UnderDoc posts to /search, /read and /field below it."}},
		Credentials: []string{connector.CredentialNone, connector.CredentialShared, connector.CredentialPerson},
		New:         newSource,
	})
}

type source struct {
	base   string
	client *http.Client
}

func newSource(settings map[string]string) (connector.Connector, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(settings["url"]), "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("url: an address with https:// (or http:// inside your network), without user, query or fragment")
	}
	if err := connector.CheckTarget(u); err != nil {
		return nil, fmt.Errorf("url: %w", err)
	}
	client := connector.HTTPClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return source{base: u.String(), client: client}, nil
}

type person struct {
	Login  string   `json:"login"`
	Groups []string `json:"groups"`
	Agent  bool     `json:"agent"`
}

type hit struct {
	Ref     string   `json:"ref"`
	Title   string   `json:"title"`
	Excerpt string   `json:"excerpt"`
	Logins  []string `json:"logins"`
	Groups  []string `json:"groups"`
}

// post sends one request and decodes its answer. 404 is a record that is not there; any other answer than 200 is told
// by its status alone, so nothing the service says reaches the log or the person.
func (s source) post(ctx context.Context, c connector.Call, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if len(c.Credential) > 0 {
		req.Header.Set("Authorization", "Bearer "+string(c.Credential))
	}
	resp, err := s.client.Do(req)
	if err != nil {
		// A refusal is a refusal, also where the time of the call ran out meanwhile.
		if errors.Is(err, connector.ErrTarget) {
			return &connector.RemoteError{Says: "the address of the service is not one the operator lets sources reach"}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &connector.RemoteError{Says: "the service cannot be reached"}
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return connector.ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return &connector.RemoteError{Says: fmt.Sprintf("the service answered %d", resp.StatusCode)}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &connector.RemoteError{Says: "the answer of the service broke off"}
	}
	if len(raw) > maxAnswer {
		return &connector.RemoteError{Says: "the answer of the service is larger than 4 MiB"}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &connector.RemoteError{Says: "the service answered no JSON of the protocol"}
	}
	return nil
}

func who(c connector.Call) person {
	groups := c.Person.Groups
	if groups == nil {
		groups = []string{}
	}
	return person{Login: c.Person.Login, Groups: groups, Agent: c.Person.Agent}
}

func (s source) Search(ctx context.Context, c connector.Call, query string, limit int) ([]connector.Hit, error) {
	var out struct {
		Hits []hit `json:"hits"`
	}
	in := map[string]any{"query": query, "limit": limit, "person": who(c)}
	if err := s.post(ctx, c, "/search", in, &out); err != nil {
		return nil, err
	}
	hits := make([]connector.Hit, 0, len(out.Hits))
	for _, h := range out.Hits {
		hits = append(hits, connector.Hit{Ref: h.Ref, Title: h.Title, Excerpt: h.Excerpt,
			Audience: connector.Audience{Logins: h.Logins, Groups: h.Groups}})
	}
	return hits, nil
}

func (s source) Read(ctx context.Context, c connector.Call, ref string) (connector.Record, error) {
	var out struct {
		Ref    string   `json:"ref"`
		Title  string   `json:"title"`
		Text   string   `json:"text"`
		Logins []string `json:"logins"`
		Groups []string `json:"groups"`
	}
	if err := s.post(ctx, c, "/read", map[string]any{"ref": ref, "person": who(c)}, &out); err != nil {
		return connector.Record{}, err
	}
	return connector.Record{Ref: ref, Title: out.Title, Text: out.Text,
		Audience: connector.Audience{Logins: out.Logins, Groups: out.Groups}}, nil
}

func (s source) Field(ctx context.Context, c connector.Call, field string, keys []string) ([]connector.Value, error) {
	var out struct {
		Values []struct {
			Value  string   `json:"value"`
			Logins []string `json:"logins"`
			Groups []string `json:"groups"`
		} `json:"values"`
	}
	if err := s.post(ctx, c, "/field", map[string]any{"field": field, "keys": keys, "person": who(c)}, &out); err != nil {
		return nil, err
	}
	if len(out.Values) != len(keys) {
		return nil, &connector.RemoteError{Says: "the service answered another number of values than keys"}
	}
	values := make([]connector.Value, len(keys))
	for i, v := range out.Values {
		values[i] = connector.Value{Value: v.Value, Audience: connector.Audience{Logins: v.Logins, Groups: v.Groups}}
	}
	return values, nil
}
