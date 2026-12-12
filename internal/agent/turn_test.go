package agent

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

type streamer func(context.Context, []Message) <-chan TextEvent

func (s streamer) Stream(ctx context.Context, messages []Message) <-chan TextEvent {
	return s(ctx, messages)
}

func TestTextTurnEventOrder(t *testing.T) {
	source := streamer(func(context.Context, []Message) <-chan TextEvent {
		out := make(chan TextEvent, 1)
		out <- TextEvent{Text: "hola", Usage: &Usage{InputTokens: 2}}
		close(out)
		return out
	})
	id, stream := StartText(t.Context(), source, []Message{{Role: User, Text: "hola"}})
	var kinds []EventKind
	for event := range stream {
		kinds = append(kinds, event.Kind)
		if event.Turn != id || event.Sequence != uint64(len(kinds)) {
			t.Fatalf("invalid event identity: %+v", event)
		}
	}
	if !slices.Equal(kinds, []EventKind{TurnStarted, UsageUpdated, ModelDelta, TurnCompleted}) {
		t.Fatalf("unexpected events: %v", kinds)
	}
}

func TestValidateMessagesRequiresOneResultPerCall(t *testing.T) {
	calls := Message{Role: Assistant, Calls: []ToolCall{
		{ID: "one", Name: "test", Arguments: json.RawMessage("{}")},
		{ID: "two", Name: "test", Arguments: json.RawMessage("{}")},
	}}
	one := Message{Role: Tool, Result: &ToolResult{CallID: "one", Output: "ok"}}
	two := Message{Role: Tool, Result: &ToolResult{CallID: "two", Output: "ok"}}
	if err := ValidateMessages([]Message{calls, two, one}); err != nil {
		t.Fatal(err)
	}
	for _, history := range [][]Message{{calls, one}, {calls, one, one}, {one}, {calls, one, {Role: User, Text: "hola"}}} {
		if err := ValidateMessages(history); err == nil {
			t.Fatalf("accepted uncorrelated history: %+v", history)
		}
	}
}
