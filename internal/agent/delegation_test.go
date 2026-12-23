package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDelegationConcurrentPrivateLoops(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	limits := DefaultLimits()
	limits.SummaryText, limits.SummaryCovered, limits.Skill = "privado", 2, "privado"
	limits.Recall = func(context.Context) (string, error) {
		t.Error("child attempted memory recall")
		return "", nil
	}
	previous := []Message{{Role: User, Text: "privado"}, {Role: Assistant, Text: "privado"}}
	read := DiagnosticTools()[0]
	read.Spec.Name = "read_file"
	var arrived atomic.Int32
	barrier := make(chan struct{})
	source := loopSource(func(messages []Message, specs []ToolSpec, required bool) []TextEvent {
		if len(specs) != 1 || specs[0].Name != "read_file" || required {
			t.Errorf("unexpected tools %v", specs)
		}
		if len(messages) < 2 || messages[0].Role != Developer || !strings.Contains(messages[0].Text, "regla raíz") ||
			messages[1].Role != User || messages[1].Text != "tarea" || strings.Contains(fmt.Sprint(messages), "privado") {
			t.Errorf("context leaked %v", messages)
		}
		role := "planner"
		if strings.Contains(messages[0].Text, "Rol reviewer.") {
			role = "reviewer"
		}
		usage := &Usage{InputTokens: 3, OutputTokens: 2, CachedKnown: true, CachedTokens: 1}
		if len(messages) == 2 {
			if arrived.Add(1) == 2 {
				close(barrier)
			}
			select {
			case <-barrier:
			case <-ctx.Done():
				t.Error("delegates did not overlap")
				return nil
			}
			// Identical call IDs are legal across independent child histories.
			call := ToolCall{ID: "same", Name: "read_file", Arguments: json.RawMessage("{}")}
			return []TextEvent{{Text: role + " internal", Calls: []ToolCall{call}, Usage: usage}}
		}
		if len(messages) != 4 || messages[2].Text != role+" internal" || messages[3].Result == nil || messages[3].Result.Output != "GEAR_TEST_OK" {
			t.Errorf("wrong child history %v", messages)
		}
		return []TextEvent{{Text: "informe " + role, Usage: usage}}
	})
	d := Delegation{Mode: "both", Task: "tarea"}
	id, events, done := StartDelegation(ctx, source, previous, []RegisteredTool{read}, limits, "regla raíz", nil, d)
	children := map[string]TurnID{}
	var last Event
	var total *Usage
	finished := 0
	for e := range events {
		if e.Turn != id || e.Sequence != last.Sequence+1 {
			t.Fatalf("broken parent correlation %+v", e)
		}
		switch e.Kind {
		case SubagentStarted:
			children[e.Child.Role] = e.Child.ID
		case SubagentCompleted:
			if children[e.Child.Role] != e.Child.ID || e.Child.ID == id || e.Usage == nil || e.Usage.InputTokens != 6 {
				t.Errorf("missing child correlation or usage %+v", e)
			}
			finished++
		case UsageUpdated:
			total = e.Usage
		case ModelDelta:
			if strings.Contains(e.Text, "internal") || strings.Contains(e.Text, "GEAR_TEST_OK") {
				t.Error("private intermediate content published")
			}
		case TurnStarted, TurnCompleted:
		default:
			t.Errorf("unexpected event %+v", e)
		}
		last = e
	}
	if done.Wait(ctx) != nil || len(children) != 2 || children["planner"] == children["reviewer"] || finished != 2 ||
		total == nil || *total != (Usage{InputTokens: 12, OutputTokens: 8, CachedTokens: 4, CachedKnown: true}) {
		t.Fatalf("children=%v finished=%d usage=%+v", children, finished, total)
	}
	want := fmt.Sprintf("[planner #%d]\ninforme planner\n\n[reviewer #%d]\ninforme reviewer", children["planner"], children["reviewer"])
	if last.Kind != TurnCompleted || len(last.History) != 4 || last.History[0].Text != "privado" || last.History[2].Text != d.Command() || last.History[3].Text != want || ValidateMessages(last.History) != nil {
		t.Fatalf("invalid committed history %+v", last)
	}
}

func TestDelegationRejectsEscalation(t *testing.T) {
	for _, name := range []string{"write_file", "edit_file", "run_command", "mcp_external", "delegate", "read_file", "list_files"} {
		t.Run(name, func(t *testing.T) {
			tool := DiagnosticTools()[0]
			tool.Spec.Name = name
			tool.Execute = func(context.Context, json.RawMessage) (string, error) {
				t.Error("unauthorized execution")
				return "", nil
			}
			if name == "read_file" {
				tool.Execute = nil
				tool.Prepare = func(context.Context, json.RawMessage) (PreparedTool, error) {
					t.Error("approval tool reached child")
					return PreparedTool{}, nil
				}
			}
			registry := []RegisteredTool{tool}
			if name == "list_files" {
				registry = nil // missing from parent
			}
			source := loopSource(func(_ []Message, tools []ToolSpec, _ bool) []TextEvent {
				if len(tools) != 0 {
					t.Errorf("exposed tool %s", name)
				}
				return []TextEvent{{Calls: []ToolCall{{ID: "x", Name: name, Arguments: json.RawMessage("{}")}}}}
			})
			_, events, _ := StartDelegation(t.Context(), source, nil, registry, DefaultLimits(), "", nil, Delegation{"planner", "revisá"})
			var last Event
			for e := range events {
				last = e
			}
			if last.Kind != TurnFailed || len(last.History) != 0 || !strings.Contains(last.Err.Error(), "no autorizada") {
				t.Fatalf("unexpected result %+v", last)
			}
		})
	}
}

func TestDelegationSharedLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Limits)
		want   string
	}{
		{"tokens", func(l *Limits) { l.ReportTokens = 10 }, "tokens"},
		{"rounds", func(l *Limits) { l.Rounds = 2 }, "presupuesto agotado"},
		{"calls", func(l *Limits) { l.Calls = 2 }, "límite de llamadas"},
		{"text", func(l *Limits) { l.TextBytes = 100 }, "límite de texto"},
		{"context", func(l *Limits) { l.ContextBytes = 10 }, "contexto"},
		{"insufficient", func(l *Limits) { l.Rounds = 1 }, "insuficiente"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limits := DefaultLimits()
			tc.change(&limits)
			tool := DiagnosticTools()[0]
			tool.Spec.Name = "read_file"
			tool.Execute = func(context.Context, json.RawMessage) (string, error) {
				t.Error("over-budget call executed")
				return "", nil
			}
			source := loopSource(func(_ []Message, _ []ToolSpec, _ bool) []TextEvent {
				calls := []ToolCall{{ID: "a", Name: "read_file", Arguments: json.RawMessage("{}")}, {ID: "b", Name: "read_file", Arguments: json.RawMessage("{}")}}
				return []TextEvent{{Usage: &Usage{InputTokens: 6}, Text: strings.Repeat("x", 51), Calls: calls}}
			})
			_, events, _ := StartDelegation(t.Context(), source, nil, []RegisteredTool{tool}, limits, "", nil, Delegation{"both", "test"})
			var last Event
			for e := range events {
				last = e
			}
			if last.Kind != TurnFailed || !strings.Contains(last.Err.Error(), tc.want) || len(last.History) > 0 {
				t.Fatalf("unexpected %+v", last)
			}
		})
	}
}

func TestDelegationUnknownUsage(t *testing.T) {
	source := loopSource(func(m []Message, _ []ToolSpec, _ bool) []TextEvent {
		var u *Usage
		if strings.Contains(m[0].Text, "Rol planner.") {
			u = &Usage{InputTokens: 1}
		}
		return []TextEvent{{Text: "ok", Usage: u}}
	})
	_, events, _ := StartDelegation(t.Context(), source, nil, nil, DefaultLimits(), "", nil, Delegation{"both", "test"})
	var last Event
	for e := range events {
		if e.Kind == UsageUpdated && e.Usage != nil {
			t.Error("partial total presented as known")
		}
		last = e
	}
	if last.Kind != TurnCompleted {
		t.Fatal(last)
	}
}

func TestDelegationStopsChildren(t *testing.T) {
	for _, mode := range []string{"cancel", "failure", "deadline", "checkpoint"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			limits := DefaultLimits()
			if mode == "deadline" {
				limits.Timeout = 100 * time.Millisecond
			}
			started := make(chan context.Context, 2)
			release := make(chan struct{})
			source := streamer(func(run context.Context, m []Message) <-chan TextEvent {
				started <- run
				out := make(chan TextEvent, 1)
				if mode == "failure" && strings.Contains(m[0].Text, "Rol reviewer.") {
					go func() {
						select {
						case <-release:
							out <- TextEvent{Err: errors.New("synthetic")}
						case <-run.Done():
						}
						close(out)
					}()
				}
				return out
			})
			var terminal EventKind
			record := func(e Event) error {
				if mode == "checkpoint" && e.Kind == SubagentStarted {
					return errors.New("disk full")
				}
				terminal = e.Kind
				return nil
			}
			_, events, done := StartDelegation(ctx, source, nil, nil, limits, "", record, Delegation{"both", "test"})
			var runs []context.Context
			if mode == "cancel" || mode == "failure" {
				for range 3 {
					<-events
				} // parent and two starts
				for range 2 {
					select {
					case run := <-started:
						runs = append(runs, run)
					case <-time.After(3 * time.Second):
						t.Fatal("missing child")
					}
				}
				if mode == "cancel" {
					cancel()
				} else {
					close(release)
				}
			}
			var last Event
			if mode != "cancel" {
				for e := range events {
					if len(e.History) > 0 || e.Kind == ModelDelta {
						t.Error("partial response committed")
					}
					last = e
				}
			}
			wait, stop := context.WithTimeout(t.Context(), 3*time.Second)
			defer stop()
			err := done.Wait(wait)
			if mode == "checkpoint" {
				if err != ErrCheckpoint || len(started) != 0 || last.Err != ErrCheckpoint {
					t.Fatalf("bad checkpoint failover %+v %v", last, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, run := range runs {
				if run.Err() == nil {
					t.Error("child outlived parent")
				}
			}
			switch mode {
			case "cancel":
				if terminal != TurnCancelled {
					t.Fatal(terminal)
				}
			case "failure":
				if terminal != TurnFailed || !strings.Contains(last.Err.Error(), "reviewer") {
					t.Fatal(last)
				}
			case "deadline":
				if terminal != TurnFailed || !errors.Is(last.Err, context.DeadlineExceeded) {
					t.Fatal(last)
				}
			}
		})
	}
}
