package agent

import (
	"context"
	"strings"
	"testing"
)

func TestContextLimitStopsBeforeProvider(t *testing.T) {
	source := streamer(func(context.Context, []Message) <-chan TextEvent {
		t.Error("oversized request reached the provider")
		stream := make(chan TextEvent)
		close(stream)
		return stream
	})
	limits := DefaultLimits()
	limits.ContextBytes = 1024
	_, events := StartLoopWithContext(t.Context(), source,
		[]Message{{Role: User, Text: "hola"}}, nil, limits, false, strings.Repeat("x", 1024))
	var last Event
	for event := range events {
		last = event
	}
	if last.Kind != TurnFailed || last.Err == nil || !strings.Contains(last.Err.Error(), "límite local") {
		t.Fatalf("expected context limit failure, got %+v", last)
	}
}

func TestCompactionPreservesDurableHistory(t *testing.T) {
	history := []Message{{Role: User, Text: strings.Repeat("a", 2048)}, {Role: Assistant, Text: "resultado"}, {Role: User, Text: "continuá"}}
	source := streamer(func(_ context.Context, request []Message) <-chan TextEvent {
		if len(request) != 2 || !strings.Contains(request[0].Text, "Extracto histórico") || request[1].Text != "continuá" {
			t.Errorf("unexpected projection: %+v", request)
		}
		stream := make(chan TextEvent, 1)
		stream <- TextEvent{Text: "listo"}
		close(stream)
		return stream
	})
	limits := DefaultLimits()
	limits.ContextBytes = 1600
	_, events := StartLoop(t.Context(), source, history, nil, limits)
	var compacted bool
	var last Event
	for event := range events {
		last = event
		if event.Kind == ContextCompacted {
			compacted = event.Covered == 2
		}
	}
	if !compacted || last.Kind != TurnCompleted || len(last.History) != 4 || last.History[0].Text != history[0].Text {
		t.Fatalf("expected original history and recorded coverage, got %+v", last)
	}
}
