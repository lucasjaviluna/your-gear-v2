package agent

import (
	"context"
	"errors"
	"sync/atomic"
)

type Usage struct {
	InputTokens  int64
	OutputTokens int64
	CachedTokens int64 `json:",omitempty"`
	CachedKnown  bool  `json:",omitempty"`
}

type EventKind string

const (
	SubagentStarted   EventKind = "subagent.started"
	SubagentCompleted EventKind = "subagent.completed"
	SubagentFailed    EventKind = "subagent.failed"
	TurnStarted       EventKind = "turn.started"
	ContextOptional   EventKind = "context.optional"
	ContextCompacted  EventKind = "context.compacted"
	ModelCompleted    EventKind = "model.completed"
	ModelRequested    EventKind = "model.requested"
	ModelDelta        EventKind = "model.delta"
	ToolRequested     EventKind = "tool.requested"
	ToolApproval      EventKind = "tool.approval"
	ToolDecision      EventKind = "tool.decision"
	ToolExecuting     EventKind = "tool.executing"
	ToolCompleted     EventKind = "tool.completed"
	UsageUpdated      EventKind = "usage.updated"
	TurnCompleted     EventKind = "turn.completed"
	TurnFailed        EventKind = "turn.failed"
	TurnCancelled     EventKind = "turn.cancelled"
)

type TurnID uint64

// Event kinds determine which payload is present. IDs are unique within the
// process and sequences are consecutive within a turn.
type Event struct {
	Child    *Subagent
	Turn     TurnID
	Sequence uint64
	Kind     EventKind
	Text     string
	Usage    *Usage
	Call     *ToolCall
	Result   *ToolResult
	Err      error
	History  []Message
	Approval *Approval
	Decision string
	Covered  int
}

// TextEvent carries text, reported usage and complete calls from a model.
// Closing the stream without an error signals completion.
type TextEvent struct {
	Text  string
	Usage *Usage
	Calls []ToolCall
	Err   error
}

type TextStreamer interface {
	Stream(context.Context, []Message) <-chan TextEvent
}

var turnIDs atomic.Uint64

// StartText adapts an existing text stream to the turn event contract. If
// cancellation interrupts delivery, the stream can close without a terminal
// event. Consumers that cancel may stop reading immediately.
func StartText(ctx context.Context, source TextStreamer, messages []Message) (TurnID, <-chan Event) {
	id := TurnID(turnIDs.Add(1))
	out := make(chan Event, 1)
	go func() {
		defer close(out)
		var sequence uint64
		emit := func(event Event) bool {
			event.Turn, event.Sequence = id, sequence+1
			select {
			case out <- event:
				sequence++
				return true
			case <-ctx.Done():
				return false
			}
		}
		cancelled := func() {
			// A caller that stops draining after cancellation must not block us.
			select {
			case out <- Event{Turn: id, Sequence: sequence + 1, Kind: TurnCancelled}:
			default:
			}
		}
		if !emit(Event{Kind: TurnStarted}) {
			cancelled()
			return
		}
		if err := ValidateMessages(messages); err != nil {
			emit(Event{Kind: TurnFailed, Err: err})
			return
		}
		for _, message := range messages {
			if len(message.Calls) != 0 || message.Role == Tool {
				emit(Event{Kind: TurnFailed, Err: errors.New("el transporte de texto no admite mensajes de herramientas")})
				return
			}
		}
		stream := source.Stream(ctx, messages)
		var hasText bool
		for {
			select {
			case <-ctx.Done():
				cancelled()
				return
			case item, open := <-stream:
				if ctx.Err() != nil {
					cancelled()
					return
				}
				switch {
				case !open && hasText:
					emit(Event{Kind: TurnCompleted})
					return
				case !open:
					emit(Event{Kind: TurnFailed, Err: errors.New("la respuesta terminó sin texto")})
					return
				case errors.Is(item.Err, context.Canceled):
					emit(Event{Kind: TurnCancelled})
					return
				case item.Err != nil:
					emit(Event{Kind: TurnFailed, Err: item.Err})
					return
				}
				if item.Usage != nil && !emit(Event{Kind: UsageUpdated, Usage: item.Usage}) {
					cancelled()
					return
				}
				if item.Text != "" {
					hasText = true
					if !emit(Event{Kind: ModelDelta, Text: item.Text}) {
						cancelled()
						return
					}
				}
			}
		}
	}()
	return id, out
}
