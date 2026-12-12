package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestToolSpikeCorrelatesResult(t *testing.T) {
	for _, plan := range []bool{false, true} {
		t.Run(fmt.Sprint("plan=", plan), func(t *testing.T) {
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Header.Get("Authorization") != "Bearer "+fixtureKey {
					t.Error("wrong credential")
				}
				var body struct {
					Input  []map[string]any `json:"input"`
					Store  *bool            `json:"store"`
					Stream bool             `json:"stream"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				if body.Store == nil || *body.Store || !body.Stream {
					t.Errorf("unexpected request: %+v", body)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if calls == 1 {
					fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"output\":[{\"type\":\"function_call\",\"name\":\"gear_test\",\"call_id\":\"call_1\",\"arguments\":\"{}\"}]}}\n\n")
				} else {
					if len(body.Input) != 3 || body.Input[2]["call_id"] != "call_1" || body.Input[2]["output"] != "GEAR_TEST_OK" {
						t.Errorf("incorrect correlation: %+v", body.Input)
					}
					fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{}}\n\n")
				}
			}))
			defer server.Close()
			p := newOpenAI(server.URL+"/", fixtureKey, "model", server.Client())
			p.plan = plan
			var answer strings.Builder
			if err := p.ToolSpike(t.Context(), func(s string) { answer.WriteString(s) }); err != nil {
				t.Fatal(err)
			}
			if calls != 2 || answer.String() != "OK" {
				t.Fatalf("calls=%d answer=%q", calls, answer.String())
			}
		})
	}
}

func TestToolSpikeRejectsUnexpectedCall(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"output\":[{\"type\":\"function_call\",\"name\":\"other\",\"call_id\":\"call_1\",\"arguments\":\"{}\"}]}}\n\n")
	}))
	defer server.Close()
	err := newOpenAI(server.URL+"/", fixtureKey, "model", server.Client()).ToolSpike(t.Context(), func(string) {})
	if err == nil || calls != 1 {
		t.Fatalf("error=%v calls=%d", err, calls)
	}
}
