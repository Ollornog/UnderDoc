// SPDX-License-Identifier: MIT

// Package connector reaches outside systems through one extension point (T-31, ADR-34): a kind of connector knows how
// to search and read one sort of system, and an administrator of a tenant sets up sources of a kind, each under a name
// that is the scheme of its addresses (crm:4711). Search and read go one way for every source, with one check of
// rights: whoever asks must be let in to the source, and sees only the records the outside system names them for.
//
// A kind registers itself (Register), from a package of its own that the program imports; only the sources a tenant
// set up are made, per call. A private connector is a package of its own with a Kind, imported by a build of the
// program, or a service that speaks the protocol of the kind "remote" (docs/connectors.md), which needs no build.
package connector

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/Ollornog/UnderDoc/internal/vault"
)

// Person is who asks: an account with its login and the names of its groups, and whether an agent asks for it.
type Person struct {
	ID     string
	Login  string
	Groups []string
	Agent  bool
}

// Audience is who may see a record, as the outside system says: the logins and the names of groups. Empty, it is
// everyone who may use the source.
type Audience struct {
	Logins []string `json:"logins,omitempty"`
	Groups []string `json:"groups,omitempty"`
}

// Admits tells whether a person is of the audience.
func (a Audience) Admits(p Person) bool {
	if len(a.Logins) == 0 && len(a.Groups) == 0 {
		return true
	}
	if p.Login != "" && slices.ContainsFunc(a.Logins, func(l string) bool { return strings.EqualFold(l, p.Login) }) {
		return true
	}
	for _, g := range a.Groups {
		if slices.Contains(p.Groups, g) {
			return true
		}
	}
	return false
}

// Hit is one record a search found: its reference within the source, a title, a short excerpt and its audience.
type Hit struct {
	Ref      string
	Title    string
	Excerpt  string
	Audience Audience
}

// Record is one record read whole: its reference, title, text and audience.
type Record struct {
	Ref      string
	Title    string
	Text     string
	Audience Audience
}

// Value is the value of a field of one record, with the audience of the record.
type Value struct {
	Value    string
	Audience Audience
}

// Call is what a connector gets with each call: who asks, and the credential of the source for them (nil without).
type Call struct {
	Person     Person
	Credential vault.Secret
}

// Connector is a source made from its settings: it searches and reads. It answers ErrNotFound for a reference it does
// not know. A connector filters by the person as far as the outside system can; UnderDoc checks the audience of what
// comes back again.
type Connector interface {
	Search(ctx context.Context, c Call, query string, limit int) ([]Hit, error)
	Read(ctx context.Context, c Call, ref string) (Record, error)
}

// Fielder is a connector that also gives the fields of records by their keys, for data pages (T-30): one value per
// key, in the order of the keys, the zero Value for a key it does not know.
type Fielder interface {
	Field(ctx context.Context, c Call, field string, keys []string) ([]Value, error)
}

// Action is a tool that acts in an outside system, which a kind brings (ADR-34): a name of lower case letters, digits
// and _, what it does, the inputs it takes by name, and what runs it. It shows only to whoever may use the source, and
// every run is logged.
type Action struct {
	Name        string
	Description string
	Inputs      []Setting
	Run         func(ctx context.Context, c Call, input map[string]string) (string, error)
}

// Actor is a connector that brings actions.
type Actor interface {
	Actions() []Action
}

// Setting is one setting of a kind, which the administrator gives as text. A credential is never a setting: it has a
// place of its own, sealed (ADR-7).
type Setting struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// The ways a source holds its credential.
const (
	CredentialNone   = "none"   // the outside system needs none
	CredentialShared = "shared" // one for the source, given by an administrator
	CredentialPerson = "person" // one per person, given by each in their profile
)

// Kind is a sort of outside system: its ID, what it is, its settings, which ways of holding a credential it takes,
// and how a source of it is made.
type Kind struct {
	ID          string
	Name        string
	Description string
	Settings    []Setting
	Credentials []string
	New         func(settings map[string]string) (Connector, error)
}

var (
	kindsMu sync.RWMutex
	kinds   = map[string]Kind{}
	kindID  = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
)

// Register adds a kind; a package of a kind calls it from its init. A second kind of the same ID, or one without a way
// to make it, is a mistake of the program and panics.
func Register(k Kind) {
	kindsMu.Lock()
	defer kindsMu.Unlock()
	if !kindID.MatchString(k.ID) || k.New == nil || len(k.Credentials) == 0 {
		panic(fmt.Sprintf("connector: kind %q is not valid", k.ID))
	}
	if _, ok := kinds[k.ID]; ok {
		panic(fmt.Sprintf("connector: kind %q registered twice", k.ID))
	}
	kinds[k.ID] = k
}

// Kinds returns the kinds registered, by ID.
func Kinds() []Kind {
	kindsMu.RLock()
	defer kindsMu.RUnlock()
	out := make([]Kind, 0, len(kinds))
	for _, k := range kinds {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// FindKind returns a kind by its ID.
func FindKind(id string) (Kind, bool) {
	kindsMu.RLock()
	defer kindsMu.RUnlock()
	k, ok := kinds[id]
	return k, ok
}

// Errors a caller can tell apart.
var (
	// ErrNotFound is a record that is not there, or not there for whoever asks: both answer the same.
	ErrNotFound = errors.New("no such record")
	// ErrNoSource is a source that is not there, or that whoever asks may not use: both answer the same.
	ErrNoSource = errors.New("no such source")
	// ErrNoCredential is a source that needs a credential of the person, who has not given one yet.
	ErrNoCredential = errors.New("this source needs your credential first: give it in your profile under Sources")
	// ErrSource is a source that is not set up right.
	ErrSource = errors.New("not a valid source")
)
