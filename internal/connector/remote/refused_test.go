// SPDX-License-Identifier: MIT

package remote

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/connector"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A target the operator does not let sources reach is named as refused also where the time of the call ran out while
// the refusal was on its way, and never as a service that did not answer (T-99).
func TestARefusalIsNotATimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := source{base: "http://crm.example.com", client: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		cancel()
		return nil, connector.ErrTarget
	})}}
	_, err := s.Search(ctx, connector.Call{}, "x", 1)
	var remote *connector.RemoteError
	if !errors.As(err, &remote) {
		t.Errorf("a refusal after the time ran out: %v", err)
	}
}
