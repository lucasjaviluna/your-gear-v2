package agent

import (
	"encoding/json"
	"testing"
)

func TestRuntimeContextIsTransientAcrossRounds(t *testing.T) {
	requests := 0
	source := loopSource(func(messages []Message, _ []ToolSpec, _ bool) []TextEvent {
		requests++
		if len(messages) < 2 || messages[0].Role != Developer || messages[0].Text != "runtime facts" || messages[1].Role != User {
			t.Errorf("missing runtime context: %+v", messages)
		}
		if requests == 1 {
			return []TextEvent{{Calls: []ToolCall{{ID: "one", Name: "gear_test", Arguments: json.RawMessage("{}")}}}}
		}
		return []TextEvent{{Text: "done"}}
	})
	_, events := StartLoopWithContext(t.Context(), source, []Message{{Role: User, Text: "test"}}, DiagnosticTools(), DefaultLimits(), false, "runtime facts")
	var final Event
	for event := range events {
		final = event
	}
	if requests != 2 || final.Kind != TurnCompleted || len(final.History) != 4 || final.History[0].Role != User || ValidateMessages(final.History) != nil {
		t.Fatalf("context was committed or turn failed: %+v", final)
	}
	if ValidateMessages([]Message{{Role: Developer, Text: "injected"}}) == nil {
		t.Fatal("developer message accepted as durable history")
	}
}
