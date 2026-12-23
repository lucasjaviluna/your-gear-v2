package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func TestProjectionNeverCopiesPayload(t *testing.T) {
	const secret = "SECRET_example"
	p := Projector{Meta: Metadata{Provider: secret, Model: secret, Stage: secret, Task: secret}}
	r := Report{Version: 1}
	turn := NewTurn(secret, "turn.failed")
	for i, k := range kinds {
		e := agent.Event{Sequence: uint64(i + 1), Kind: k, Text: secret, Decision: secret, Err: errors.New(secret),
			Call:   &agent.ToolCall{Name: "mcp_" + secret, ID: secret, Arguments: json.RawMessage(secret)},
			Result: &agent.ToolResult{CallID: secret, Output: secret}, Child: &agent.Subagent{Role: "planner"}, History: []agent.Message{{Text: secret}}}
		ev := p.Project(e, int64(i), secret)
		if ev == nil || !ev.Valid() {
			t.Fatalf("invalid projection %s", k)
		}
		turn.Events = append(turn.Events, *ev)
	}
	for _, event := range []agent.Event{{Kind: agent.EventKind(secret)}, {Kind: agent.ModelDelta, Text: secret}, {Kind: agent.SubagentStarted, Child: &agent.Subagent{Role: secret}}} {
		if p.Project(event, 100, secret) != nil {
			t.Errorf("unexpected log %+v", event)
		}
	}
	r.Add(turn)
	dir := t.TempDir()
	path, err := r.write(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !json.Valid(data) || strings.Contains(string(data)+r.Trace("")+r.Overview(), secret) || !strings.Contains(string(data), `"tool": "mcp"`) {
		t.Fatalf("unsafe report %v", err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal("permissions")
		}
	}
	if next, err := r.write(dir); err != nil || next == path {
		t.Fatalf("report replaced %v", err)
	}
	other := t.TempDir()
	if err := os.Symlink(dir, filepath.Join(other, "exports")); err == nil {
		if _, err := r.write(other); err == nil {
			t.Fatal("followed symlink")
		}
	}
}

func TestMetricsPerTaskAndCoverage(t *testing.T) {
	r := Report{Version: 1}
	u := &agent.Usage{InputTokens: 12, OutputTokens: 3, CachedKnown: true, CachedTokens: 5}
	c := &Classification{MS: 7, Manual: true, Usage: &agent.Usage{InputTokens: 4, OutputTokens: 2, CachedKnown: true}}
	p := Projector{Meta: Metadata{Provider: "chatgpt", Model: "test", Task: "same", Stage: "implementación", Classification: c}}
	turn := NewTurn("first", "completed")
	for i, e := range []agent.Event{
		{Kind: agent.TurnStarted}, {Kind: agent.ModelRequested}, {Kind: agent.ModelDelta}, {Kind: agent.ModelDelta},
		{Kind: agent.UsageUpdated, Usage: &agent.Usage{InputTokens: 3}}, {Kind: agent.ModelCompleted},
		{Kind: agent.ToolRequested, Call: &agent.ToolCall{Name: "edit_file"}}, {Kind: agent.ToolApproval},
		{Kind: agent.ToolDecision, Decision: "denied"}, {Kind: agent.ToolCompleted, Result: &agent.ToolResult{Failed: true}},
		{Kind: agent.UsageUpdated}, {Kind: agent.ModelRequested}, {Kind: agent.UsageUpdated, Usage: u}, {Kind: agent.ModelCompleted}, {Kind: agent.TurnCompleted},
	} {
		if v := p.Project(e, int64(i*10), "first"); v != nil {
			turn.Events = append(turn.Events, *v)
		}
	}
	r.Add(turn)
	got := r.Turns[0]
	if got.First == nil || *got.First != 20 || *got.Duration != 140 || got.Wait != 10 || got.Denied != 1 || got.Errors != 1 || got.Requests != 2 || got.Calls != 1 || len(got.Events) != 14 {
		t.Fatalf("bad timings %+v", got)
	}
	s := r.Summary
	if s.Requests != 3 || s.MS != 147 || s.Input != 16 || s.Output != 5 || s.Cached != 5 || s.Known != 1 || s.CacheKnown != 1 {
		t.Fatalf("bad totals %+v", s)
	}
	p = Projector{Meta: Metadata{Stage: "verificación", Task: "same"}}
	next := NewTurn("second", "completed")
	for _, e := range []agent.Event{{Kind: agent.TurnStarted}, {Kind: agent.UsageUpdated, Usage: u}, {Kind: agent.UsageUpdated}, {Kind: agent.TurnCompleted}} {
		next.Events = append(next.Events, *p.Project(e, 1, "second"))
	}
	r.Add(next)
	if len(r.Tasks) != 1 || r.Tasks[Ref("same")].Turns != 2 || r.Summary.Known != 1 || r.Summary.Input != 16 || r.Turns[1].Usage != nil {
		t.Fatalf("partial usage became total %+v", r.Summary)
	}
	if !strings.Contains(r.Trace(""), "edit_file error · 30 ms") || !strings.Contains(r.Trace(""), "model.completed · 40 ms") || !strings.Contains(r.Overview(), "1/2 turnos") {
		t.Fatal(r.Trace(""))
	}
}

func TestDelegationLatencyAndNoDoubleCounting(t *testing.T) {
	child := &agent.Subagent{ID: 9, Role: "reviewer", Requests: 2, Calls: 1}
	u := &agent.Usage{InputTokens: 15, OutputTokens: 7}
	p := Projector{Meta: Metadata{Stage: "delegate"}}
	var r Report
	turn := NewTurn("turn", "completed")
	for i, e := range []agent.Event{{Kind: agent.TurnStarted}, {Kind: agent.SubagentStarted, Child: child}, {Kind: agent.SubagentCompleted, Child: child, Usage: u}, {Kind: agent.UsageUpdated, Usage: u}, {Kind: agent.TurnCompleted}} {
		turn.Events = append(turn.Events, *p.Project(e, int64(i*50), "turn"))
	}
	r.Add(turn)
	if s := r.Summary; s.MS != 200 || s.Input != 15 || s.Output != 7 || s.Requests != 2 || s.Calls != 1 || s.CacheKnown != 0 || !strings.Contains(r.Trace(""), "reviewer #9") || *r.Turns[0].Events[2].Duration != 50 {
		t.Fatalf("bad aggregation %+v", s)
	}
	for _, status := range []string{"turn.failed", "turn.cancelled", "interrupted"} {
		other := NewTurn(status, status)
		other.Events = []Event{turn.Events[0], turn.Events[3]}
		if status == "turn.failed" {
			other.Events = append(other.Events, *p.Project(agent.Event{Kind: agent.TurnFailed, Err: context.DeadlineExceeded}, 42, status))
		}
		r.Add(other)
	}
	if s := r.Summary; s.Failed != 1 || s.Cancelled != 1 || s.Interrupted != 1 || s.Measured != 2 || s.Known != 1 || s.MS != 242 || s.Input != 15 {
		t.Fatalf("partial turns %+v", s)
	}
}
