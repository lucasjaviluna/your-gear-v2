package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func TestNativeAnthropicStreamAndToolCorrelation(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		number := requests.Add(1)
		if req.Header.Get("x-api-key") != "synthetic-key" || req.Header.Get("anthropic-version") != "2023-06-01" || req.URL.Path != "/v1/messages" {
			t.Error("wrong Anthropic request")
		}
		var body map[string]json.RawMessage
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		send := func(events ...string) {
			for _, event := range events {
				fmt.Fprintf(w, "data: %s\n\n", event)
			}
		}
		send(`{"type":"message_start","message":{"usage":{"input_tokens":5,"output_tokens":0,"cache_read_input_tokens":2,"cache_creation_input_tokens":3}}}`)
		if number == 1 {
			send(
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call-1","name":"gear_test","input":{}}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{"}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"}"}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":4}}`,
			)
		} else {
			if !strings.Contains(string(body["messages"]), `"tool_use_id":"call-1"`) || !strings.Contains(string(body["messages"]), "GEAR_TEST_OK") {
				t.Error("tool result not correlated")
			}
			send(
				`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"GEAR_TEST_OK"}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":4}}`,
			)
		}
		send(`{"type":"message_stop"}`)
	}))
	defer server.Close()
	p := NewAnthropic("synthetic-key", "claude-test")
	p.base, p.client = server.URL, server.Client()
	var text strings.Builder
	if err := p.ToolSpike(t.Context(), func(s string) { text.WriteString(s) }); err != nil || text.String() != "GEAR_TEST_OK" || requests.Load() != 2 {
		t.Fatalf("spike: %v, %q, requests=%d", err, text.String(), requests.Load())
	}
}

func TestNativeOllamaToolCorrelationAndUsage(t *testing.T) {
	p := NewOllama("local:model")
	history := []Message{{Role: agent.Developer, Text: "host context"}, {Role: agent.User, Text: "test"}}
	var calls []agent.ToolCall
	var usage *Usage
	stream := "{\"message\":{\"tool_calls\":[{\"function\":{\"name\":\"gear_test\",\"arguments\":{}}}]},\"done\":false}\n" +
		"{\"done\":true,\"done_reason\":\"stop\",\"prompt_eval_count\":11,\"eval_count\":4}\n"
	if err := readOllama(strings.NewReader(stream), true, true, func(e Event) bool {
		calls = append(calls, e.Calls...)
		if e.Usage != nil {
			usage = e.Usage
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].ID == "" || usage == nil || usage.InputTokens != 11 || usage.CachedKnown {
		t.Fatalf("calls=%+v usage=%+v", calls, usage)
	}
	history = append(history, Message{Role: agent.Assistant, Calls: calls}, Message{Role: agent.Tool, Result: &agent.ToolResult{CallID: calls[0].ID, Output: "ok"}})
	body, err := p.payload(history, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(body)
	if err != nil || !strings.Contains(string(raw), `"tool_name":"gear_test"`) || !strings.Contains(string(raw), `"role":"system"`) {
		t.Fatalf("payload=%s err=%v", raw, err)
	}
}

func TestNativeRejectsIncompleteStreams(t *testing.T) {
	for _, ollama := range []bool{false, true} {
		var err error
		if ollama {
			err = readOllama(strings.NewReader(`{"message":{"content":"partial"},"done":false}`), false, false, func(Event) bool { return true })
		} else {
			err = readAnthropic(strings.NewReader("data: {\"type\":\"message_start\"}\n\n"), false, false, func(Event) bool { return true })
		}
		if err == nil {
			t.Fatal("accepted a stream without terminal event")
		}
	}
}

func TestNativeOllamaCatalogNoCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "" || req.Header.Get("x-api-key") != "" {
			t.Error("local request leaked credentials")
		}
		switch req.URL.Path {
		case "/api/tags":
			fmt.Fprint(w, `{"models":[{"name":"local:model"}]}`)
		case "/api/show":
			fmt.Fprint(w, `{"details":{"family":"test"}}`)
		default:
			http.NotFound(w, req)
		}
	}))
	defer server.Close()
	p := NewOllama("local:model")
	p.base, p.client = server.URL, server.Client()
	models, err := p.Models(t.Context())
	if err != nil || len(models) != 1 || models[0] != "local:model" {
		t.Fatalf("catalog=%v err=%v", models, err)
	}
	if err := p.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAnthropicUsage(t *testing.T) {
	input, output, read, creation := int64(5), int64(4), int64(2), int64(3)
	u := (nativeUsage{Input: &input, Output: &output, Read: &read, Creation: &creation}).report()
	if u == nil || u.InputTokens != 10 || u.OutputTokens != 4 || !u.CachedKnown || u.CachedTokens != 2 {
		t.Fatalf("unexpected usage: %+v", u)
	}
}
