package agent

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type loopSource func([]Message, []ToolSpec, bool) []TextEvent

func (s loopSource) Stream(ctx context.Context, messages []Message) <-chan TextEvent {
	return s.StreamTools(ctx, messages, nil, false)
}

func (s loopSource) StreamTools(_ context.Context, messages []Message, tools []ToolSpec, required bool) <-chan TextEvent {
	items := s(messages, tools, required)
	out := make(chan TextEvent, len(items))
	for _, item := range items {
		out <- item
	}
	close(out)
	return out
}

func TestLoopCorrelatesAndCommitsHistory(t *testing.T) {
	requests := 0
	source := loopSource(func(history []Message, tools []ToolSpec, required bool) []TextEvent {
		requests++
		if requests == 1 {
			if !required || len(tools) != 1 {
				t.Error("missing diagnostic")
			}
			return []TextEvent{{Calls: []ToolCall{{ID: "one", Name: "gear_test", Arguments: json.RawMessage("{}")}}}, {Usage: &Usage{InputTokens: 3, OutputTokens: 2}}}
		}
		if required || len(history) != 3 || history[2].Result.CallID != "one" || history[2].Result.Output != "GEAR_TEST_OK" {
			t.Error("incorrect follow-up")
		}
		return []TextEvent{{Text: "ok"}, {Usage: &Usage{InputTokens: 5, OutputTokens: 1}}}
	})
	id, events := StartLoop(t.Context(), source, []Message{{Role: User, Text: "test"}}, DiagnosticTools(), DefaultLimits())
	var sequence uint64
	var final Event
	var usage *Usage
	for event := range events {
		sequence++
		if event.Turn != id || event.Sequence != sequence {
			t.Error("invalid event ordering")
		}
		if event.Kind == UsageUpdated {
			usage = event.Usage
		}
		final = event
	}
	if requests != 2 || final.Kind != TurnCompleted || len(final.History) != 4 || ValidateMessages(final.History) != nil || usage == nil || *usage != (Usage{InputTokens: 8, OutputTokens: 3}) {
		t.Fatalf("requests=%d final=%+v usage=%+v", requests, final, usage)
	}
}

func TestLoopRejectsBeforeExecution(t *testing.T) {
	for _, tc := range []struct {
		name   string
		call   ToolCall
		rounds int
	}{
		{"unknown", ToolCall{ID: "one", Name: "shell", Arguments: json.RawMessage("{}")}, 4},
		{"invalid arguments", ToolCall{ID: "one", Name: "gear_test", Arguments: json.RawMessage("[]")}, 4},
		{"round limit", ToolCall{ID: "one", Name: "gear_test", Arguments: json.RawMessage("{}")}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := loopSource(func([]Message, []ToolSpec, bool) []TextEvent {
				return []TextEvent{{Calls: []ToolCall{tc.call}}}
			})
			limits := DefaultLimits()
			limits.Rounds = tc.rounds
			_, events := StartLoop(t.Context(), source, []Message{{Role: User, Text: "test"}}, DiagnosticTools(), limits)
			var final Event
			for event := range events {
				if event.Kind == ToolRequested || event.Kind == ToolCompleted {
					t.Error("invalid call reached execution")
				}
				final = event
			}
			if final.Kind != TurnFailed || len(final.History) != 0 {
				t.Fatalf("unexpected final: %+v", final)
			}
		})
	}
}

func TestLoopDeadline(t *testing.T) {
	source := streamer(func(context.Context, []Message) <-chan TextEvent { return make(chan TextEvent) })
	limits := DefaultLimits()
	limits.Timeout = time.Millisecond
	_, events := StartLoop(t.Context(), source, []Message{{Role: User, Text: "test"}}, nil, limits)
	var final Event
	for event := range events {
		final = event
	}
	if final.Kind != TurnFailed || final.Err != context.DeadlineExceeded {
		t.Fatalf("unexpected final: %+v", final)
	}
}
