// SPDX-License-Identifier: MIT

// Package aitest is the test model of the gateway (ADR-39): a small server of its own that speaks the OpenAI-compatible
// interface and keeps every request it gets, so a test can hold what reached a model and what never did. No test calls
// a real API.
package aitest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Request is one request the test model got.
type Request struct {
	Path          string
	Authorization string
	Body          string
	Model         string
	Messages      []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
}

// Server is the test model. Reply decides what it answers; by default the text "Answer [1]." with a usage of 10 and 5
// tokens.
type Server struct {
	*httptest.Server
	mu       sync.Mutex
	requests []Request
	// Reply answers a request: a status and the text of the choice; a status other than 200 sends no body.
	Reply func(Request) (status int, text string)
	// Raw, where set, is sent as the body instead of the JSON of the interface.
	Raw func(Request) string
}

// New starts a test model, stopped at the end of the test.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{Reply: func(Request) (int, string) { return http.StatusOK, "Answer [1]." }}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	got := Request{Path: r.URL.Path, Authorization: r.Header.Get("Authorization"), Body: string(raw)}
	_ = json.Unmarshal(raw, &got)
	s.mu.Lock()
	s.requests = append(s.requests, got)
	reply, rawReply := s.Reply, s.Raw
	s.mu.Unlock()
	if rawReply != nil {
		_, _ = io.WriteString(w, rawReply(got))
		return
	}
	status, text := reply(got)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": text}}},
		"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 5},
	})
}

// Requests are the requests the test model got so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Seen tells whether any request the test model got holds the text, anywhere in its body.
func (s *Server) Seen(text string) bool {
	for _, r := range s.Requests() {
		if strings.Contains(r.Body, text) {
			return true
		}
	}
	return false
}

// URL is the address of the API of the test model, as a tenant sets it up.
func (s *Server) URL() string { return s.Server.URL + "/v1" }
