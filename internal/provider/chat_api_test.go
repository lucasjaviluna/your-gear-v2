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

func TestChatAPIContract(t *testing.T) {
	for _, router := range []bool{false, true} {
		t.Run(fmt.Sprint(router), func(t *testing.T) {
			var rounds atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Header.Get("Authorization") != "Bearer synthetic-key" {
					t.Error("wrong credential")
				}
				switch req.URL.Path {
				case "/key":
					fmt.Fprint(w, `{"data":{}}`)
				case "/models":
					fmt.Fprint(w, `{"data":[{"id":"test-model"}]}`)
				case "/chat/completions":
					var body map[string]json.RawMessage
					if json.NewDecoder(req.Body).Decode(&body) != nil {
						t.Error("invalid request")
					}
					if string(body["model"]) != `"test-model"` {
						t.Error("unexpected model")
					}
					if router && !strings.Contains(string(body["provider"]), `"allow_fallbacks":false`) {
						t.Error("fallback not disabled")
					}
					w.Header().Set("Content-Type", "text/event-stream")
					send := func(event string) { fmt.Fprintf(w, "data: %s\n\n", event) }
					if rounds.Add(1) == 1 {
						if string(body["tool_choice"]) != `"required"` {
							t.Error("required tool missing")
						}
						send(`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call-1","type":"function","function":{"name":"gear_test","arguments":"{"}}]}}]}`)
						send(`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"}"}}]},"finish_reason":"tool_calls"}]}`)
					} else {
						if !strings.Contains(string(body["messages"]), `"tool_call_id":"call-1"`) || !strings.Contains(string(body["messages"]), "GEAR_TEST_OK") {
							t.Error("missing correlated result")
						}
						send(`{"choices":[{"index":0,"delta":{"content":"GEAR_TEST_OK"},"finish_reason":"stop"}]}`)
					}
					send(`{"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3,"prompt_tokens_details":{"cached_tokens":0}}}`)
					send("[DONE]")
				default:
					http.NotFound(w, req)
				}
			}))
			defer server.Close()
			p := NewGemini("synthetic-key", "test-model")
			if router {
				p = NewOpenRouter("synthetic-key", "test-model")
			}
			p.base, p.client = server.URL, server.Client()
			if err := p.Validate(t.Context()); err != nil {
				t.Fatal(err)
			}
			var output strings.Builder
			if err := p.ToolSpike(t.Context(), func(s string) { output.WriteString(s) }); err != nil || rounds.Load() != 2 || output.String() != "GEAR_TEST_OK" {
				t.Fatalf("spike: %v / %q / %d", err, output.String(), rounds.Load())
			}
		})
	}
}

func TestChatAPIRejectsUnsafeOrIncompleteStream(t *testing.T) {
	cases := []string{
		`{"choices":[{"delta":{"content":"partial"}}]}`,
		`{"choices":[{"delta":{"content":"partial"},"finish_reason":"length"}]}`,
		`{"error":{"message":"secret detail"}}`,
		`{"choices":[{"delta":{"reasoning_details":[{"type":"opaque"}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"x","arguments":"{}"},"extra_content":{"google":{"thought_signature":"opaque"}}}]},"finish_reason":"tool_calls"}]}`,
	}
	for _, item := range cases {
		var calls []agent.ToolCall
		err := readChatSSE(strings.NewReader("data: "+item+"\n\ndata: [DONE]\n\n"), true, false, func(e Event) bool {
			calls = append(calls, e.Calls...)
			return true
		})
		if err == nil || len(calls) != 0 || strings.Contains(err.Error(), "secret detail") {
			t.Fatalf("unsafe stream accepted: %v, calls=%v", err, calls)
		}
	}
}

func TestChatAPIUsageAndMissingTerminal(t *testing.T) {
	body := "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":3,\"prompt_tokens_details\":{\"cached_tokens\":0}}}\n\n"
	var usage *Usage
	emit := func(e Event) bool {
		if e.Usage != nil {
			usage = e.Usage
		}
		return true
	}
	if err := readChatSSE(strings.NewReader(body), false, false, emit); err == nil {
		t.Fatal("accepted missing DONE")
	}
	if err := readChatSSE(strings.NewReader(body+"data: [DONE]\n\n"), false, false, emit); err != nil || usage == nil || usage.InputTokens != 12 || !usage.CachedKnown || usage.CachedTokens != 0 {
		t.Fatalf("usage: %+v err=%v", usage, err)
	}
}
