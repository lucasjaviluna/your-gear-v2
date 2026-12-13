package agent

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestPreparedToolGate(t *testing.T) {
	for _, mode := range []string{"allow", "deny", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			effects := 0
			tool := RegisteredTool{
				Spec:     ToolSpec{Name: "write"},
				Validate: func(json.RawMessage) error { return nil },
				Prepare: func(context.Context, json.RawMessage) (PreparedTool, error) {
					return PreparedTool{Preview: "diff", Run: func(context.Context) (string, error) {
						effects++
						return "written", nil
					}}, nil
				},
			}
			requests := 0
			source := loopSource(func(_ []Message, _ []ToolSpec, required bool) []TextEvent {
				requests++
				if required {
					t.Error("workspace forced a tool call")
				}
				if requests == 1 {
					return []TextEvent{{Calls: []ToolCall{{ID: "one", Name: "write", Arguments: json.RawMessage("{}")}}}}
				}
				return []TextEvent{{Text: "ok"}}
			})
			limits := DefaultLimits()
			limits.Timeout = 3 * time.Second
			_, events := StartLoopWithOptions(ctx, source, []Message{{Role: User, Text: "test"}}, []RegisteredTool{tool}, limits, false)
			seen := false
			var final Event
			for event := range events {
				if event.Kind == ToolApproval {
					seen = true
					if effects != 0 || event.Approval.Preview != "diff" {
						t.Fatal("effect before approval")
					}
					if mode == "cancel" {
						cancel()
					} else {
						if !event.Approval.Resolve(mode == "allow") || event.Approval.Resolve(true) {
							t.Fatal("approval was not one-shot")
						}
					}
				}
				if event.Kind == ToolCompleted && event.Result.Failed != (mode != "allow") {
					t.Fatal("incorrect result status")
				}
				final = event
			}
			if !seen || (mode == "allow" && effects != 1) || (mode != "allow" && effects != 0) {
				t.Fatalf("mode=%s seen=%v effects=%d", mode, seen, effects)
			}
			if mode != "cancel" && final.Kind != TurnCompleted {
				t.Fatalf("unexpected final: %+v", final)
			}
		})
	}
}

func TestOptionalToolsCanReturnText(t *testing.T) {
	source := loopSource(func(_ []Message, _ []ToolSpec, required bool) []TextEvent {
		if required {
			t.Error("unexpected forced tool call")
		}
		return []TextEvent{{Text: "hello"}}
	})
	_, events := StartLoopWithOptions(t.Context(), source, []Message{{Role: User, Text: "hello"}}, DiagnosticTools(), DefaultLimits(), false)
	var final Event
	for event := range events {
		final = event
	}
	if final.Kind != TurnCompleted {
		t.Fatalf("unexpected final: %+v", final)
	}
}
