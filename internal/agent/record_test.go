package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestRecordFailureStopsBeforeEffect(t *testing.T) {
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
	source := loopSource(func([]Message, []ToolSpec, bool) []TextEvent {
		return []TextEvent{{Calls: []ToolCall{{ID: "one", Name: "write", Arguments: json.RawMessage("{}")}}}}
	})
	decisionRecorded := false
	record := func(event Event) error {
		if event.Kind == ToolDecision {
			decisionRecorded = event.Decision == "approved"
		}
		if event.Kind == ToolExecuting {
			return errors.New("disk full")
		}
		return nil
	}
	_, events := StartRecordedLoop(t.Context(), source, []Message{{Role: User, Text: "test"}}, []RegisteredTool{tool}, DefaultLimits(), false, "", record)
	var last Event
	for event := range events {
		if event.Kind == ToolApproval {
			event.Approval.Resolve(true)
		}
		last = event
	}
	if !decisionRecorded || effects != 0 || last.Kind != TurnFailed {
		t.Fatalf("effect after storage failure: effects=%d decision=%t last=%+v", effects, decisionRecorded, last)
	}
}
