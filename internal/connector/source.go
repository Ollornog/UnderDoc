// SPDX-License-Identifier: MIT

package connector

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Source is an outside system set up for a tenant: a name that is the scheme of its addresses, the kind and its
// settings, how long a call may take, how it holds its credential, and who may use it.
type Source struct {
	Name       string
	Kind       string
	Title      string
	Settings   map[string]string
	Timeout    time.Duration
	Credential string
	// Everyone of the tenant may use it, or the persons (account IDs) and the groups (names) named.
	Everyone bool
	Persons  []string
	Groups   []string
	// NoAgents keeps agents out (ADR-36): the source is for people in the browser only.
	NoAgents bool
}

// Limits of a source.
const (
	MinTimeout     = time.Second
	MaxTimeout     = time.Minute
	DefaultTimeout = 10 * time.Second
	maxSetting     = 1 << 20
	maxSettings    = 4 << 20
)

// sourceName is the scheme of a source's addresses: lower case, and none a browser or UnderDoc reads as its own.
var (
	sourceName = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	reserved   = []string{"underdoc", "http", "https", "mailto", "file", "data", "javascript", "blob", "ftp", "tel", "urn", "about", "folder"}
)

// Validate checks a source against its kind: a free name, a kind that exists, its settings and no others, a credential
// way the kind takes, a timeout within the limits. It fills in the timeout when none is given.
func (s *Source) Validate() error {
	if !sourceName.MatchString(s.Name) || slices.Contains(reserved, s.Name) {
		return fmt.Errorf("%w: the name is 2 to 31 lower case letters, digits and -, starting with a letter, and not one of %s", ErrSource, strings.Join(reserved, ", "))
	}
	k, ok := FindKind(s.Kind)
	if !ok {
		return fmt.Errorf("%w: no kind %q", ErrSource, s.Kind)
	}
	if len([]rune(s.Title)) > 200 {
		return fmt.Errorf("%w: the title has at most 200 characters", ErrSource)
	}
	total := 0
	for name, value := range s.Settings {
		if !slices.ContainsFunc(k.Settings, func(set Setting) bool { return set.Name == name }) {
			return fmt.Errorf("%w: the kind %s has no setting %q", ErrSource, k.ID, name)
		}
		if len(value) > maxSetting {
			return fmt.Errorf("%w: the setting %s is larger than 1 MiB", ErrSource, name)
		}
		total += len(value)
	}
	if total > maxSettings {
		return fmt.Errorf("%w: the settings are larger than 4 MiB", ErrSource)
	}
	for _, set := range k.Settings {
		if set.Required && strings.TrimSpace(s.Settings[set.Name]) == "" {
			return fmt.Errorf("%w: the setting %s is required", ErrSource, set.Name)
		}
	}
	if len(s.Persons) > 500 || len(s.Groups) > 500 || slices.ContainsFunc(append(slices.Clone(s.Persons), s.Groups...), func(x string) bool { return x == "" || len(x) > 200 }) {
		return fmt.Errorf("%w: at most 500 persons and 500 groups, each named by 1 to 200 characters", ErrSource)
	}
	if s.Credential == "" {
		s.Credential = CredentialNone
	}
	if !slices.Contains(k.Credentials, s.Credential) {
		return fmt.Errorf("%w: the kind %s takes a credential %s", ErrSource, k.ID, strings.Join(k.Credentials, " or "))
	}
	if s.Timeout == 0 {
		s.Timeout = DefaultTimeout
	}
	if s.Timeout < MinTimeout || s.Timeout > MaxTimeout {
		return fmt.Errorf("%w: the timeout is 1 to 60 seconds", ErrSource)
	}
	if _, err := k.New(s.Settings); err != nil {
		return fmt.Errorf("%w: %v", ErrSource, err)
	}
	return nil
}

// Admits tells whether a person may use the source: named, through a group, or as everyone of the tenant, and an agent
// only where agents are not kept out.
func (s Source) Admits(p Person) bool {
	if p.ID == "" || (p.Agent && s.NoAgents) {
		return false
	}
	if s.Everyone || slices.Contains(s.Persons, p.ID) {
		return true
	}
	for _, g := range s.Groups {
		if slices.Contains(p.Groups, g) {
			return true
		}
	}
	return false
}

// SharedSecret is the name under which the vault keeps the credential of a source for everyone.
func SharedSecret(source string) string { return "connector:" + source }

// PersonSecret is the name under which the vault keeps a person's credential of a source; the account ID is hashed,
// so any ID fits the names of secrets.
func PersonSecret(source, accountID string) string {
	sum := sha256.Sum256([]byte(accountID))
	return "connector:" + source + ":" + hex.EncodeToString(sum[:16])
}

// SecretOf is the name of the credential a call of a person uses, or "" for a source without one.
func (s Source) SecretOf(p Person) string {
	switch s.Credential {
	case CredentialShared:
		return SharedSecret(s.Name)
	case CredentialPerson:
		return PersonSecret(s.Name, p.ID)
	}
	return ""
}
