package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestRetryOnlyBeforePartialResponse(t *testing.T) {
	for _, partial := range []bool{false, true} {
		attempts := 0
		src := loopSource(func(_ []Message, _ []ToolSpec, _ bool) []TextEvent {
			attempts++
			if attempts == 1 {
				if partial {
					return []TextEvent{{Text: "partial"}, {Err: HTTPFailure(503, "temporary")}}
				}
				return []TextEvent{{Err: HTTPFailure(503, "temporary")}}
			}
			return []TextEvent{{Text: "ok"}}
		})
		_, events := StartLoop(t.Context(), src, []Message{{Role: User, Text: "test"}}, nil, DefaultLimits())
		var last Event
		for e := range events {
			last = e
		}
		if partial && (attempts != 1 || last.Kind != TurnFailed) {
			t.Fatalf("partial retried %d %+v", attempts, last)
		}
		if !partial && (attempts != 2 || last.Kind != TurnCompleted) {
			t.Fatalf("retry failed %d %+v", attempts, last)
		}
	}
}

func TestRetryBoundAndCancellation(t *testing.T) {
	for _, status := range []int{401, 429, 500, 503} {
		attempts := 0
		src := loopSource(func(_ []Message, _ []ToolSpec, _ bool) []TextEvent {
			attempts++
			return []TextEvent{{Err: HTTPFailure(status, "failure")}}
		})
		_, events := StartLoop(t.Context(), src, []Message{{Role: User, Text: "test"}}, nil, DefaultLimits())
		for range events {
		}
		want := 1
		if status == 503 {
			want = 3
		}
		if attempts != want {
			t.Fatalf("status %d got %d", status, attempts)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	src := loopSource(func(_ []Message, _ []ToolSpec, _ bool) []TextEvent {
		return []TextEvent{{Err: HTTPFailure(503, "failure")}}
	})
	_, events, done := StartManagedLoop(ctx, src, []Message{{Role: User, Text: "test"}}, nil, DefaultLimits(), false, "", nil)
	for e := range events {
		if e.Kind == ContextOptional {
			cancel()
			break
		}
	}
	wait, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if err := done.Wait(wait); err != nil {
		t.Fatal(err)
	}
}

func TestRetryAfterApprovedEffectDoesNotReplay(t *testing.T) {
	effects := 0
	tool := RegisteredTool{Spec: ToolSpec{Name: "write"}, Validate: func(json.RawMessage) error { return nil }, Prepare: func(context.Context, json.RawMessage) (PreparedTool, error) {
		return PreparedTool{Preview: "change", Run: func(context.Context) (string, error) { effects++; return "done", nil }}, nil
	}}
	requests := 0
	src := loopSource(func(_ []Message, _ []ToolSpec, _ bool) []TextEvent {
		requests++
		switch requests {
		case 1:
			return []TextEvent{{Calls: []ToolCall{{ID: "one", Name: "write", Arguments: json.RawMessage("{}")}}}}
		case 2:
			return []TextEvent{{Err: HTTPFailure(503, "failure")}}
		default:
			return []TextEvent{{Text: "complete", Usage: &Usage{InputTokens: 5}}}
		}
	})
	_, events := StartLoop(t.Context(), src, []Message{{Role: User, Text: "test"}}, []RegisteredTool{tool}, DefaultLimits())
	var last Event
	var usage *Usage
	for e := range events {
		if e.Approval != nil {
			e.Approval.Resolve(true)
		}
		if e.Kind == UsageUpdated {
			usage = e.Usage
		}
		last = e
	}
	if effects != 1 || requests != 3 || last.Kind != TurnCompleted || usage != nil {
		t.Fatalf("effects %d requests %d last %+v usage %+v", effects, requests, last, usage)
	}
}

func TestCheckpointFailureBlocksRetry(t *testing.T) {
	attempts := 0
	src := loopSource(func(_ []Message, _ []ToolSpec, _ bool) []TextEvent {
		attempts++
		return []TextEvent{{Err: HTTPFailure(503, "failure")}}
	})
	_, events, done := StartManagedLoop(t.Context(), src, []Message{{Role: User, Text: "test"}}, nil, DefaultLimits(), false, "", func(e Event) error {
		if e.Kind == ContextOptional {
			return errors.New("disk full")
		}
		return nil
	})
	for range events {
	}
	if done.Wait(t.Context()) != ErrCheckpoint || attempts != 1 {
		t.Fatalf("attempts %d", attempts)
	}
}

func TestNoRetryAfterCallsOrUsage(t *testing.T) {
	for _, first := range []TextEvent{{Usage: &Usage{InputTokens: 1}}, {Calls: []ToolCall{{ID: "one", Name: "gear_test", Arguments: json.RawMessage("{}")}}}} {
		requests := 0
		src := loopSource(func(_ []Message, _ []ToolSpec, _ bool) []TextEvent {
			requests++
			return []TextEvent{first, {Err: HTTPFailure(503, "error")}}
		})
		_, events := StartLoop(t.Context(), src, []Message{{Role: User, Text: "test"}}, DiagnosticTools(), DefaultLimits())
		var last Event
		for e := range events {
			last = e
		}
		if requests != 1 || last.Kind != TurnFailed {
			t.Fatalf("retried partial stream %d", requests)
		}
	}
}
