// SPDX-License-Identifier: MIT

package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/Ollornog/UnderDoc/internal/vault"
)

var (
	// ErrNotSetUp is a tenant without a model: nothing is sent anywhere.
	ErrNotSetUp = errors.New("no AI model is set up in this workspace")
	// ErrQuota is a use beyond the limits of the person or the tenant: nothing is sent.
	ErrQuota = errors.New("the AI was used as often as this workspace allows for now; try again later")
	// ErrQuestion is a question that is empty or too long.
	ErrQuestion = fmt.Errorf("a question has 1 to %d characters", MaxQuestion)
	// ErrNothing is a question nothing the person may read answers: no model is asked. It is the same whether nothing
	// matched or only what the person may not read, and it says no number.
	ErrNothing = errors.New("nothing you may read answers this")
)

// Setup is the model of the tenant of a context; ErrNotSetUp where there is none.
type Setup interface {
	AIModel(ctx context.Context) (Model, error)
}

// Keys opens the key of the model for UnderDoc to use, never to show (vault.Store).
type Keys interface {
	Use(ctx context.Context, name string) (vault.Secret, error)
}

// Ledger keeps the uses of a model in the log of the tenant (ADR-39), as the person of the context.
type Ledger interface {
	// Reserve writes the entry of a use before the call, if the limits of the model still let the person and the tenant
	// use it (ErrQuota otherwise). Where it cannot be written, nothing is sent.
	Reserve(ctx context.Context, m Model, detail string) error
	// Done writes how the call ended.
	Done(ctx context.Context, detail string)
}

// Gateway is the one way to a model.
type Gateway struct {
	Setup  Setup
	Keys   Keys
	Ledger Ledger
	// HTTP is the client to the model; nil is the client of the allowed targets (connector.HTTPClient) that follows no
	// redirect. Only tests set it, to count what would have left.
	HTTP *http.Client
}

// Ready tells whether the tenant of ctx has a model set up.
func (g *Gateway) Ready(ctx context.Context) bool {
	_, err := g.Setup.AIModel(ctx)
	return err == nil
}

// call sends messages to the model of the tenant for a purpose, with the number of passages they carry, after the use is
// written to the log within the limits. The log names the purpose, the model, the passages and the characters, never a
// word of them.
func (g *Gateway) call(ctx context.Context, purpose string, passages int, messages []Message) (Reply, error) {
	m, err := g.Setup.AIModel(ctx)
	if err != nil {
		return Reply{}, err
	}
	key, err := g.Keys.Use(ctx, KeyName)
	if err != nil {
		key = nil // the key is optional: a model of your own network may need none
	}
	chars := 0
	for _, msg := range messages {
		chars += len([]rune(msg.Content))
	}
	if err := g.Ledger.Reserve(ctx, m, fmt.Sprintf("%s · model %s · %d passages · %d chars", purpose, m.Name, passages, chars)); err != nil {
		return Reply{}, err
	}
	c := g.HTTP
	if c == nil {
		c = client()
	}
	reply, err := chat(ctx, c, m, key, messages)
	var failure *Failure
	switch {
	case errors.As(err, &failure):
		g.Ledger.Done(ctx, fmt.Sprintf("%s · failed: %s", purpose, failure.Short))
	case err != nil:
		g.Ledger.Done(ctx, purpose+" · failed")
	default:
		g.Ledger.Done(ctx, fmt.Sprintf("%s · %d+%d tokens", purpose, reply.Usage.In, reply.Usage.Out))
	}
	return reply, err
}
