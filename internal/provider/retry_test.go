package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func TestHTTPFailureClassification(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer server.Close()
	anthropic := NewAnthropic("key", "model")
	anthropic.base = server.URL
	anthropic.client = server.Client()
	gemini := NewGemini("key", "model")
	gemini.base = server.URL
	gemini.client = server.Client()
	for _, source := range []agent.TextStreamer{anthropic, gemini} {
		_, events := agent.StartLoop(context.Background(), source, []agent.Message{{Role: agent.User, Text: "hello"}}, nil, agent.DefaultLimits())
		attempts := 0
		var last agent.Event
		for e := range events {
			if e.Kind == agent.ModelRequested {
				attempts++
			}
			last = e
		}
		if attempts != 3 || last.Kind != agent.TurnFailed {
			t.Fatalf("%T attempts=%d final=%v", source, attempts, last.Kind)
		}
	}
}
