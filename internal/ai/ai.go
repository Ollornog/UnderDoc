// SPDX-License-Identifier: MIT

// Package ai is the one gateway of UnderDoc to a language model (ADR-39, docs/ai.md). Every call to a model goes through
// it: it takes only text already checked for the rights of the person and cleaned of passwords, writes the entry of the
// log before anything is sent, keeps to the limits, and reaches the model only through the targets the operator allows
// (connector.HTTPClient). It knows neither the database nor the web; those hand it what it needs.
package ai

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
	"time"

	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/vault"
)

// KeyName is the name of the key of the model in the vault of the tenant.
const KeyName = "ai:key"

// Bounds of the settings, and their defaults.
const (
	MinTimeout, MaxTimeout, DefaultTimeout = 5 * time.Second, 120 * time.Second, 60 * time.Second
	MinTokens, MaxTokens, DefaultTokens    = 100, 4000, 800
	MaxPerPersonHour, DefaultPerPersonHour = 1000, 30
	MaxPerTenantDay, DefaultPerTenantDay   = 100000, 1000
)

// Limits of what one call sends and reads (ADR-39).
const (
	// MaxQuestion is the length of a question, in characters.
	MaxQuestion = 1000
	// MaxPassages is how many passages one answer sends, each at most MaxPassage characters, at most MaxContext in all.
	MaxPassages = 6
	MaxPassage  = 6000
	MaxContext  = 24000
	// maxReply is how much of an answer of the model is read.
	maxReply = 1 << 20
)

// Model is the model a tenant set up: an OpenAI-compatible API at an address, under a name, with its limits.
type Model struct {
	// URL is the base of the API, such as https://models.example.com/v1; UnderDoc posts to URL/chat/completions.
	URL string
	// Name is the model as the API knows it.
	Name    string
	Timeout time.Duration
	// MaxTokens is the longest answer asked for.
	MaxTokens int
	// PerPersonHour and PerTenantDay are how many uses one person has an hour and the whole tenant a day.
	PerPersonHour, PerTenantDay int
}

// Defaults returns a model with the default limits, at no address.
func Defaults() Model {
	return Model{Timeout: DefaultTimeout, MaxTokens: DefaultTokens, PerPersonHour: DefaultPerPersonHour, PerTenantDay: DefaultPerTenantDay}
}

// ErrSetup is a setting of a model that is not one.
var ErrSetup = errors.New("not a setting of a model")

// Validate checks a model before it is kept: the address as for the kind remote of the sources (https, or http inside
// your network; no user, query or fragment), a name, the limits within their bounds, and a host the operator lets
// UnderDoc reach (UNDERDOC_SOURCE_TARGETS).
func (m Model) Validate() error {
	u, err := url.Parse(m.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return fmt.Errorf("%w: the address is one with https:// (or http:// inside your network), without user, query or fragment", ErrSetup)
	}
	if len(m.URL) > 500 {
		return fmt.Errorf("%w: the address is longer than 500 characters", ErrSetup)
	}
	if name := strings.TrimSpace(m.Name); name == "" || len(name) > 200 || strings.ContainsAny(name, "\n\r\t") {
		return fmt.Errorf("%w: the model needs a name of at most 200 characters", ErrSetup)
	}
	switch {
	case m.Timeout < MinTimeout || m.Timeout > MaxTimeout:
		return fmt.Errorf("%w: the timeout is %d to %d seconds", ErrSetup, MinTimeout/time.Second, MaxTimeout/time.Second)
	case m.MaxTokens < MinTokens || m.MaxTokens > MaxTokens:
		return fmt.Errorf("%w: the answer length is %d to %d tokens", ErrSetup, MinTokens, MaxTokens)
	case m.PerPersonHour < 1 || m.PerPersonHour > MaxPerPersonHour:
		return fmt.Errorf("%w: uses per person and hour are 1 to %d", ErrSetup, MaxPerPersonHour)
	case m.PerTenantDay < 1 || m.PerTenantDay > MaxPerTenantDay:
		return fmt.Errorf("%w: uses of the workspace per day are 1 to %d", ErrSetup, MaxPerTenantDay)
	}
	if err := connector.CheckTarget(u); err != nil {
		return fmt.Errorf("%w: the operator does not let UnderDoc reach %s (UNDERDOC_SOURCE_TARGETS)", ErrSetup, u.Hostname())
	}
	return nil
}

// Message is one message of a chat, by role: system, user or assistant.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Usage is what a call cost, as the model counts it.
type Usage struct {
	In, Out int
}

// Reply is what a model answered.
type Reply struct {
	Text  string
	Usage Usage
}

// Failure is a call that did not get an answer, told in one sentence that names no word of what the model said.
type Failure struct {
	// Short is for the log: timeout, status 503, unreadable answer, not reachable, not allowed.
	Short string
	// Says is the sentence for the person.
	Says string
}

func (f *Failure) Error() string { return f.Says }

// chat posts the messages to the model and reads its answer. It follows no redirect, reads at most 1 MiB, and tells a
// failure by its kind only.
func chat(ctx context.Context, client *http.Client, m Model, key vault.Secret, messages []Message) (Reply, error) {
	body, err := json.Marshal(map[string]any{"model": m.Name, "messages": messages, "max_tokens": m.MaxTokens, "stream": false})
	if err != nil {
		return Reply{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, m.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(m.URL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Reply{}, &Failure{Short: "not reachable", Says: "The AI cannot be reached: its address is not right."}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if len(key) > 0 {
		req.Header.Set("Authorization", "Bearer "+string(key))
	}
	resp, err := client.Do(req)
	if err != nil {
		switch {
		case errors.Is(err, connector.ErrTarget):
			return Reply{}, &Failure{Short: "not allowed", Says: "The operator does not let UnderDoc reach the AI (UNDERDOC_SOURCE_TARGETS)."}
		case ctx.Err() != nil:
			return Reply{}, &Failure{Short: "timeout", Says: "The AI did not answer in time."}
		}
		return Reply{}, &Failure{Short: "not reachable", Says: "The AI cannot be reached."}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Reply{}, &Failure{Short: fmt.Sprintf("status %d", resp.StatusCode), Says: fmt.Sprintf("The AI answered with an error (%d).", resp.StatusCode)}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil {
		if ctx.Err() != nil {
			return Reply{}, &Failure{Short: "timeout", Says: "The AI did not answer in time."}
		}
		return Reply{}, &Failure{Short: "unreadable answer", Says: "The answer of the AI broke off."}
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			Prompt     int `json:"prompt_tokens"`
			Completion int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if len(raw) > maxReply || json.Unmarshal(raw, &out) != nil || len(out.Choices) == 0 {
		return Reply{}, &Failure{Short: "unreadable answer", Says: "The AI gave no answer UnderDoc can read."}
	}
	return Reply{Text: out.Choices[0].Message.Content, Usage: Usage{In: out.Usage.Prompt, Out: out.Usage.Completion}}, nil
}

// client is the client of the allowed targets that follows no redirect: a prompt never goes on to a second target.
func client() *http.Client {
	c := connector.HTTPClient()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}
