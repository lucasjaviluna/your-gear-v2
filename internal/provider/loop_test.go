package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func TestResponsesAgentLoop(t *testing.T) {
	for _, plan := range []bool{false, true} {
		t.Run(fmt.Sprint("plan=", plan), func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := requests.Add(1)
				if r.Header.Get("Authorization") != "Bearer "+fixtureKey {
					t.Error("incorrect credential")
				}
				var body struct {
					Input      []map[string]any `json:"input"`
					Tools      []map[string]any `json:"tools"`
					ToolChoice string           `json:"tool_choice"`
					Store      *bool            `json:"store"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				if body.Store == nil || *body.Store || len(body.Tools) != 1 {
					t.Errorf("unexpected request: %+v", body)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				switch n {
				case 1:
					if body.ToolChoice != "required" || len(body.Input) != 1 {
						t.Errorf("unexpected initial input: %+v", body)
					}
					fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"output\":[{\"type\":\"function_call\",\"name\":\"gear_test\",\"call_id\":\"call_1\",\"arguments\":\"{}\"}]}}\n\n")
				case 2:
					if len(body.Input) != 3 || body.Input[1]["call_id"] != "call_1" || body.Input[2]["call_id"] != "call_1" || body.Input[2]["output"] != "GEAR_TEST_OK" {
						t.Errorf("incorrect correlation: %+v", body.Input)
					}
					fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{}}\n\n")
				default:
					t.Error("unexpected request")
				}
			}))
			defer server.Close()
			p := newOpenAI(server.URL+"/", fixtureKey, "model", server.Client())
			p.plan = plan
			_, events := agent.StartLoop(t.Context(), p, []Message{{Role: agent.User, Text: "test"}}, agent.DiagnosticTools(), agent.DefaultLimits())
			var final agent.Event
			for event := range events {
				final = event
			}
			if requests.Load() != 2 || final.Kind != agent.TurnCompleted || len(final.History) != 4 {
				t.Fatalf("requests=%d final=%+v", requests.Load(), final)
			}
		})
	}
}

func TestRuntimeContextTransport(t *testing.T) {
	for _, plan := range []bool{false, true} {
		t.Run(fmt.Sprint("plan=", plan), func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Input []map[string]any `json:"input"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(w, "invalid request", http.StatusBadRequest)
					return
				}
				if len(body.Input) != 2 || body.Input[0]["role"] != "developer" || body.Input[0]["content"] != "runtime facts" || body.Input[1]["role"] != "user" {
					t.Errorf("incorrect context encoding: %+v", body.Input)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{}}\n\n")
			}))
			defer server.Close()
			p := newOpenAI(server.URL+"/", fixtureKey, "model", server.Client())
			p.plan = plan
			_, events := agent.StartLoopWithContext(t.Context(), p, []Message{{Role: agent.User, Text: "test"}}, nil, agent.DefaultLimits(), false, "runtime facts")
			var final agent.Event
			for event := range events {
				final = event
			}
			if final.Kind != agent.TurnCompleted || len(final.History) != 2 {
				t.Fatalf("unexpected final: %+v", final)
			}
		})
	}
}
