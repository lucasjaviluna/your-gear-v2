package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type recallProbe struct {
	request []Message
}

func (p *recallProbe) Stream(_ context.Context, request []Message) <-chan TextEvent {
	p.request = request
	ch := make(chan TextEvent, 1)
	ch <- TextEvent{Text: "ok"}
	close(ch)
	return ch
}

func TestRecallIsOptionalAndTransient(t *testing.T) {
	for _, mode := range []string{"off", "active", "over-budget", "failed"} {
		t.Run(mode, func(t *testing.T) {
			limits := DefaultLimits()
			limits.ContextBytes = 1024
			calls := 0
			if mode != "off" {
				limits.Recall = func(context.Context) (string, error) {
					calls++
					switch mode {
					case "failed":
						return "private", errors.New("private")
					case "over-budget":
						return strings.Repeat("private", 300), nil
					default:
						return "private", nil
					}
				}
			}
			p := &recallProbe{}
			input := []Message{{Role: User, Text: "task"}}
			_, events := StartLoopWithContext(t.Context(), p, input, nil, limits, false, "policy")
			var history []Message
			for e := range events {
				if strings.Contains(e.Text, "private") {
					t.Fatal("evidence leaked into a recorded event")
				}
				if e.Kind == TurnCompleted {
					history = e.History
				}
			}
			if len(history) != 2 || history[0].Text != "task" || input[0].Text != "task" {
				t.Fatalf("history changed or turn failed: %+v", history)
			}
			if len(p.request) != 2 || p.request[0].Text != "policy" || p.request[1].Role != User {
				t.Fatalf("bad request: %+v", p.request)
			}
			if strings.Contains(p.request[1].Text, "private") != (mode == "active") {
				t.Fatalf("unexpected context: %+v", p.request)
			}
			if mode == "off" && calls != 0 || mode != "off" && calls != 1 {
				t.Fatalf("recall calls: %d", calls)
			}
		})
	}
}
