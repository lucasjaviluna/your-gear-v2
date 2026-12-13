package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const fixtureKey = "synthetic-test-key"

func TestOpenAIUsesExplicitProfileAndStreamsUsage(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "unexpected")
	t.Setenv("OPENAI_BASE_URL", "https://invalid.example")
	t.Setenv("OPENAI_ORG_ID", "unexpected")
	t.Setenv("OPENAI_PROJECT_ID", "unexpected")
	t.Setenv("OPENAI_CUSTOM_HEADERS", "X-Unexpected: yes")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+fixtureKey || r.Header.Get("OpenAI-Organization") != "" ||
			r.Header.Get("OpenAI-Project") != "" || r.Header.Get("X-Unexpected") != "" {
			t.Error("request used auth or headers outside the selected profile")
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/models/test-model":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintln(w, `{"id":"test-model","object":"model","created":1,"owned_by":"test"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/responses":
			var request struct {
				Model  string `json:"model"`
				Store  *bool  `json:"store"`
				Stream bool   `json:"stream"`
				Input  []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"input"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Errorf("invalid JSON request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if request.Model != "test-model" || request.Store == nil || *request.Store || !request.Stream ||
				len(request.Input) != 3 || request.Input[1].Role != "assistant" || request.Input[2].Content != "nuevo" {
				t.Errorf("unexpected Responses request: %+v", request)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ho\"}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"la\"}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_test\",\"usage\":{\"input_tokens\":8,\"output_tokens\":2,\"input_tokens_details\":{\"cached_tokens\":3}}}}\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	source := newOpenAI(server.URL+"/v1/", fixtureKey, "test-model", server.Client())
	if err := source.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	var answer strings.Builder
	var usage *Usage
	var deltas int
	for event := range source.Stream(t.Context(), []Message{
		{Role: "user", Text: "hola"}, {Role: "assistant", Text: "previo"}, {Role: "user", Text: "nuevo"},
	}) {
		if event.Err != nil {
			t.Fatal(event.Err)
		}
		if event.Text != "" {
			deltas++
			answer.WriteString(event.Text)
		}
		if event.Usage != nil {
			usage = event.Usage
		}
	}
	if answer.String() != "hola" || deltas != 2 || usage == nil || *usage != (Usage{InputTokens: 8, OutputTokens: 2, CachedTokens: 3, CachedKnown: true}) {
		t.Fatalf("answer=%q, deltas=%d, usage=%+v", answer.String(), deltas, usage)
	}
}

func TestOpenAIFailuresDoNotRetryOrExposeRawErrors(t *testing.T) {
	messages := []Message{{Role: "user", Text: "hola"}}
	for _, tc := range []struct {
		name string
		code int
		body string
		want string
	}{
		{"invalid key", 401, `{"error":{"message":"synthetic-test-key"}}`, "rechazó la API key"},
		{"no model access", 404, `{"error":{"message":"synthetic-test-key"}}`, "no tiene acceso"},
		{"rate limit", 429, `{"error":{"message":"synthetic-test-key"}}`, "límite de uso"},
		{"broken stream", 200, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"parcial\"}\n\n", "antes de completar"},
		{"incomplete", 200, "data: {\"type\":\"response.incomplete\",\"response\":{}}\n\n", "incompleta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tc.code == 200 {
					w.Header().Set("Content-Type", "text/event-stream")
				} else {
					w.Header().Set("Content-Type", "application/json")
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			var reported error
			for event := range newOpenAI(server.URL+"/", fixtureKey, "test-model", server.Client()).Stream(t.Context(), messages) {
				if event.Err != nil {
					reported = event.Err
				}
			}
			if calls.Load() != 1 || reported == nil || !strings.Contains(reported.Error(), tc.want) ||
				strings.Contains(reported.Error(), fixtureKey) {
				t.Fatalf("calls=%d, error=%v", calls.Load(), reported)
			}
		})
	}
}

func TestOpenAIStreamCancelsRequest(t *testing.T) {
	disconnected := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"primero\"}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			close(disconnected)
		case <-time.After(5 * time.Second):
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	events := newOpenAI(server.URL+"/", fixtureKey, "test-model", server.Client()).Stream(ctx, []Message{{Role: "user", Text: "hola"}})
	if event := <-events; event.Text != "primero" {
		t.Fatalf("first event: %+v", event)
	}
	cancel()
	select {
	case <-disconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("server request wasn't cancelled")
	}
	for range events {
	}
}
