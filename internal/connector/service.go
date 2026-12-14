// SPDX-License-Identifier: MIT

package connector

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Ollornog/UnderDoc/internal/vault"
)

// Sources are the sources of the tenant of a context.
type Sources interface {
	Sources(ctx context.Context) ([]Source, error)
}

// Secrets opens a sealed credential for UnderDoc to use (vault.Store).
type Secrets interface {
	Use(ctx context.Context, name string) (vault.Secret, error)
}

// Service searches and reads the sources of a tenant for a person: one way for all of them, with one check of rights
// (ADR-34). Every call to a source is logged, with the source and what was asked for, never with a credential.
type Service struct {
	Sources Sources
	Secrets Secrets
	// Log writes an entry of the log of the tenant (ADR-11) as the person of the context; nil logs nothing.
	Log func(ctx context.Context, detail string)
}

// Usable is a source a person may use, and whether it is ready for them: a source that needs their credential is not
// until they gave it.
type Usable struct {
	Source
	Ready bool
}

// Usable returns the sources a person may use, by name.
func (s *Service) Usable(ctx context.Context, p Person) ([]Usable, error) {
	all, err := s.Sources.Sources(ctx)
	if err != nil {
		return nil, err
	}
	var out []Usable
	for _, src := range all {
		if !src.Admits(p) {
			continue
		}
		if _, ok := FindKind(src.Kind); !ok {
			continue // a kind this program does not carry: the source rests until it does
		}
		u := Usable{Source: src, Ready: true}
		if src.Credential == CredentialPerson {
			if _, err := s.Secrets.Use(ctx, src.SecretOf(p)); err != nil {
				u.Ready = false
			}
		}
		out = append(out, u)
	}
	slices.SortFunc(out, func(a, b Usable) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// source finds a source a person may use and makes its connector with the credential for them. A source the person may
// not use answers like one that is not there.
func (s *Service) source(ctx context.Context, p Person, name string) (Source, Connector, Call, error) {
	all, err := s.Sources.Sources(ctx)
	if err != nil {
		return Source{}, nil, Call{}, err
	}
	i := slices.IndexFunc(all, func(src Source) bool { return src.Name == name })
	if i < 0 || !all[i].Admits(p) {
		return Source{}, nil, Call{}, ErrNoSource
	}
	src := all[i]
	k, ok := FindKind(src.Kind)
	if !ok {
		return Source{}, nil, Call{}, ErrNoSource
	}
	call := Call{Person: p}
	if name := src.SecretOf(p); name != "" {
		secret, err := s.Secrets.Use(ctx, name)
		if err != nil {
			if src.Credential == CredentialPerson {
				return Source{}, nil, Call{}, ErrNoCredential
			}
			return Source{}, nil, Call{}, fmt.Errorf("%w: %s has no credential yet", ErrSource, src.Name)
		}
		call.Credential = secret
	}
	c, err := k.New(src.Settings)
	if err != nil {
		return Source{}, nil, Call{}, fmt.Errorf("%w: %s: %v", ErrSource, src.Name, err)
	}
	return src, c, call, nil
}

// Found is what a search over several sources found: the hits of each source in their order, and a sentence for each
// source that did not answer.
type Found struct {
	Hits     []SourceHit
	Problems []string
}

// SourceHit is a hit with its source.
type SourceHit struct {
	Source string
	Hit
}

// URI is the address of a record: the name of its source as the scheme, then its reference.
func (h SourceHit) URI() string { return h.Source + ":" + h.Ref }

// Search asks every source the person may use and that is ready for them (or those named in only) at once, each within
// its timeout, and keeps of their hits only those whose audience admits the person, at most limit per source.
func (s *Service) Search(ctx context.Context, p Person, query string, only []string, limit int) (Found, error) {
	usable, err := s.Usable(ctx, p)
	if err != nil {
		return Found{}, err
	}
	for _, name := range only {
		if !slices.ContainsFunc(usable, func(u Usable) bool { return u.Name == name }) {
			return Found{}, fmt.Errorf("%w: %s", ErrNoSource, name)
		}
	}
	type answer struct {
		name    string
		hits    []SourceHit
		problem string
	}
	var picked []Usable
	for _, u := range usable {
		if len(only) == 0 || slices.Contains(only, u.Name) {
			picked = append(picked, u)
		}
	}
	answers := make([]answer, len(picked))
	var wg sync.WaitGroup
	for i, u := range picked {
		if !u.Ready {
			answers[i] = answer{name: u.Name, problem: u.Name + ": " + ErrNoCredential.Error()}
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			hits, problem := s.searchOne(ctx, p, u.Source, query, limit)
			answers[i] = answer{name: u.Name, hits: hits, problem: problem}
		}()
	}
	wg.Wait()
	var out Found
	for _, a := range answers {
		out.Hits = append(out.Hits, a.hits...)
		if a.problem != "" {
			out.Problems = append(out.Problems, a.problem)
		}
	}
	return out, nil
}

func (s *Service) searchOne(ctx context.Context, p Person, src Source, query string, limit int) ([]SourceHit, string) {
	_, c, call, err := s.source(ctx, p, src.Name)
	if err != nil {
		s.log(ctx, "search "+src.Name+": failed ("+reason(err, src)+")")
		return nil, src.Name + ": " + reason(err, src)
	}
	ctx, cancel := context.WithTimeout(ctx, src.Timeout)
	defer cancel()
	hits, err := c.Search(ctx, call, query, limit)
	if err != nil {
		s.log(ctx, "search "+src.Name+": failed ("+reason(err, src)+")")
		return nil, src.Name + ": " + reason(err, src)
	}
	var out []SourceHit
	for _, h := range hits {
		if h.Ref == "" || !h.Audience.Admits(p) {
			continue
		}
		out = append(out, SourceHit{Source: src.Name, Hit: h})
		if len(out) == limit {
			break
		}
	}
	s.log(ctx, fmt.Sprintf("search %s: %d hits", src.Name, len(out)))
	return out, ""
}

// SplitURI splits the address of a record into the name of its source and its reference.
func SplitURI(uri string) (source, ref string, ok bool) {
	source, ref, ok = strings.Cut(uri, ":")
	if !ok || !sourceName.MatchString(source) || ref == "" {
		return "", "", false
	}
	return source, ref, true
}

// Read reads one record by its address. A record that is not there, one the person is not of the audience of, and one
// of a source they may not use all answer ErrNotFound or ErrNoSource, so the answer tells nothing of what exists.
func (s *Service) Read(ctx context.Context, p Person, uri string) (Record, error) {
	name, ref, ok := SplitURI(uri)
	if !ok {
		return Record{}, ErrNoSource
	}
	src, c, call, err := s.source(ctx, p, name)
	if err != nil {
		return Record{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, src.Timeout)
	defer cancel()
	rec, err := c.Read(cctx, call, ref)
	switch {
	case errors.Is(err, ErrNotFound):
		s.log(ctx, "read "+name+":"+ref+": not found")
		return Record{}, ErrNotFound
	case err != nil:
		s.log(ctx, "read "+name+":"+ref+": failed ("+reason(err, src)+")")
		return Record{}, fmt.Errorf("%s: %s", name, reason(err, src))
	case !rec.Audience.Admits(p):
		s.log(ctx, "read "+name+":"+ref+": not found")
		return Record{}, ErrNotFound
	}
	rec.Ref = ref
	s.log(ctx, "read "+name+":"+ref)
	return rec, nil
}

// Field gives the values of one field of the records named by keys, from a source that gives fields, for a data page:
// one per key in their order, "" for a key the source does not know and for a record the person may not see.
func (s *Service) Field(ctx context.Context, p Person, source, field string, keys []string) ([]string, error) {
	src, c, call, err := s.source(ctx, p, source)
	if err != nil {
		return nil, err
	}
	f, ok := c.(Fielder)
	if !ok {
		return nil, fmt.Errorf("%s gives no fields", source)
	}
	cctx, cancel := context.WithTimeout(ctx, src.Timeout)
	defer cancel()
	values, err := f.Field(cctx, call, field, keys)
	if err != nil {
		s.log(ctx, "field "+source+"."+field+": failed ("+reason(err, src)+")")
		return nil, fmt.Errorf("%s: %s", source, reason(err, src))
	}
	out := make([]string, len(keys))
	for i := range keys {
		if i < len(values) && values[i].Audience.Admits(p) {
			out[i] = values[i].Value
		}
	}
	s.log(ctx, fmt.Sprintf("field %s.%s: %d keys", source, field, len(keys)))
	return out, nil
}

// SourceAction is an action of a source a person may use.
type SourceAction struct {
	Source string
	Action
}

// actionName is the name of an action.
var actionName = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

// Actions returns the actions of the sources a person may use and that are ready for them, by source.
func (s *Service) Actions(ctx context.Context, p Person) ([]SourceAction, error) {
	usable, err := s.Usable(ctx, p)
	if err != nil {
		return nil, err
	}
	var out []SourceAction
	for _, u := range usable {
		if !u.Ready {
			continue
		}
		k, _ := FindKind(u.Kind)
		c, err := k.New(u.Settings)
		if err != nil {
			continue
		}
		if a, ok := c.(Actor); ok {
			for _, action := range a.Actions() {
				if actionName.MatchString(action.Name) && action.Run != nil {
					out = append(out, SourceAction{Source: u.Name, Action: action})
				}
			}
		}
	}
	return out, nil
}

// Act runs one action of a source for a person, within the timeout of the source, with only the inputs the action
// names. It answers what the outside system said, which is content, never UnderDoc's word.
func (s *Service) Act(ctx context.Context, p Person, source, action string, input map[string]string) (string, error) {
	src, c, call, err := s.source(ctx, p, source)
	if err != nil {
		return "", err
	}
	a, ok := c.(Actor)
	if !ok {
		return "", ErrNoSource
	}
	i := slices.IndexFunc(a.Actions(), func(x Action) bool { return x.Name == action })
	if i < 0 {
		return "", ErrNoSource
	}
	act := a.Actions()[i]
	for name := range input {
		if !slices.ContainsFunc(act.Inputs, func(in Setting) bool { return in.Name == name }) {
			return "", fmt.Errorf("%s.%s takes no input %q", source, action, name)
		}
	}
	for _, in := range act.Inputs {
		if in.Required && strings.TrimSpace(input[in.Name]) == "" {
			return "", fmt.Errorf("%s.%s needs the input %s", source, action, in.Name)
		}
	}
	cctx, cancel := context.WithTimeout(ctx, src.Timeout)
	defer cancel()
	out, err := act.Run(cctx, call, input)
	if err != nil {
		s.log(ctx, "act "+source+"."+action+": failed ("+reason(err, src)+")")
		return "", fmt.Errorf("%s: %s", source, reason(err, src))
	}
	s.log(ctx, "act "+source+"."+action)
	return out, nil
}

func (s *Service) log(ctx context.Context, detail string) {
	if s.Log != nil {
		s.Log(context.WithoutCancel(ctx), detail)
	}
}

// RemoteError is an error a connector got from its outside system, in words that hold no credential and no content.
type RemoteError struct{ Says string }

func (e *RemoteError) Error() string { return e.Says }

// reason says why a call failed, in words that may stand in the log and in an answer: a timeout, what the outside
// system answered, or that the source is not set up right; never the text of an error a connector passed on, which
// could hold what the source should keep.
func reason(err error, src Source) string {
	var remote *RemoteError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "did not answer within " + src.Timeout.Round(time.Second).String()
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, ErrNoCredential):
		return ErrNoCredential.Error()
	case errors.As(err, &remote):
		return remote.Says
	case errors.Is(err, ErrSource):
		return "the source is not set up right; an administrator can check its settings"
	}
	return "the source failed"
}
