// Package telemetry projects operational events onto a content-free schema.
// Never serialize an agent.Event, model identity, error or tool payload as a log.
package telemetry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
)

type Classification struct {
	MS     int64        `json:"ms"`
	Manual bool         `json:"manual"`
	Failed bool         `json:"failed"`
	Usage  *agent.Usage `json:"usage"`
}

// Metadata is input to the projector, never persisted directly.
type Metadata struct {
	Provider, Model, Stage, Task string
	Revision                     int
	Benchmark                    bool
	Classification               *Classification
}

type Header struct {
	Provider       string          `json:"provider"`
	Model          string          `json:"model_ref"`
	Stage          string          `json:"stage"`
	Task           string          `json:"task_ref"`
	Revision       int             `json:"revision,omitempty"`
	Benchmark      bool            `json:"benchmark,omitempty"`
	Classification *Classification `json:"classification,omitempty"`
}

type Event struct {
	Seq      uint64          `json:"seq"`
	MS       int64           `json:"elapsed_ms"`
	Duration *int64          `json:"duration_ms,omitempty"`
	Kind     agent.EventKind `json:"kind"`
	Start    *Header         `json:"start,omitempty"`
	Tool     string          `json:"tool,omitempty"`
	Outcome  string          `json:"outcome,omitempty"`
	Usage    *agent.Usage    `json:"usage,omitempty"`
	Child    *agent.Subagent `json:"child,omitempty"`
}

func Ref(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

var providers = []string{"openai", "chatgpt", "anthropic", "ollama", "gemini", "openrouter", "simulator", "unknown"}
var stages = []string{"chat", "workspace", "read", "diagnostic", "recovery", "delegate", workflow.Direct, workflow.Spec, workflow.Implement, workflow.Verify}
var tools = []string{"read_file", "list_files", "search_files", "write_file", "edit_file", "run_command", "gear_test", "mcp", "other"}
var kinds = []agent.EventKind{
	agent.TurnStarted, agent.ModelRequested, agent.ModelCompleted, agent.ModelDelta, agent.ContextCompacted, agent.ContextOptional,
	agent.ToolRequested, agent.ToolApproval, agent.ToolDecision, agent.ToolExecuting, agent.ToolCompleted,
	agent.UsageUpdated, agent.SubagentStarted, agent.SubagentFailed, agent.SubagentCompleted,
	agent.TurnCompleted, agent.TurnFailed, agent.TurnCancelled,
}

func usage(u *agent.Usage) *agent.Usage {
	if u == nil || u.InputTokens < 0 || u.OutputTokens < 0 || u.InputTokens > 1<<50 || u.OutputTokens > 1<<50 {
		return nil
	}
	v := *u
	if !v.CachedKnown || v.CachedTokens < 0 || v.CachedTokens > v.InputTokens {
		v.CachedTokens, v.CachedKnown = 0, false
	}
	return &v
}

type Projector struct {
	Meta  Metadata
	first bool
}

// Project is owned by the single journal writer. Keep the first text timing
// only, so streaming does not create a second log entry per chunk.
func (p *Projector) Project(e agent.Event, elapsed int64, turn string) *Event {
	if !slices.Contains(kinds, e.Kind) {
		return nil
	}
	v := &Event{Seq: e.Sequence, MS: elapsed, Kind: e.Kind}
	switch e.Kind {
	case agent.TurnStarted:
		m := p.Meta
		if !slices.Contains(providers, m.Provider) {
			m.Provider = "unknown"
		}
		if !slices.Contains(stages, m.Stage) {
			m.Stage = "chat"
		}
		if m.Task == "" {
			m.Task = turn
		}
		v.Start = &Header{Provider: m.Provider, Model: Ref(m.Provider + "\x00" + m.Model), Stage: m.Stage, Task: Ref(m.Task), Revision: m.Revision, Benchmark: m.Benchmark}
		if m.Classification != nil {
			c := *m.Classification
			c.Usage = usage(c.Usage)
			v.Start.Classification = &c
		}
	case agent.ModelDelta:
		if p.first {
			return nil
		}
		p.first = true
	case agent.ToolRequested, agent.ToolApproval, agent.ToolDecision, agent.ToolExecuting:
		if e.Call != nil {
			name := e.Call.Name
			switch {
			case slices.Contains(tools, name):
				v.Tool = name
			case strings.HasPrefix(name, "mcp_"):
				v.Tool = "mcp"
			default:
				v.Tool = "other"
			}
		}
		if e.Kind == agent.ToolDecision {
			v.Outcome = "denied"
			if e.Decision == "approved" {
				v.Outcome = "approved"
			}
		}
	case agent.ToolCompleted:
		if e.Result == nil || e.Result.Failed {
			v.Outcome = "error"
		} else {
			v.Outcome = "ok"
		}
	case agent.TurnFailed:
		v.Outcome = "error"
		if errors.Is(e.Err, context.DeadlineExceeded) {
			v.Outcome = "timeout"
		}
	case agent.UsageUpdated, agent.ModelCompleted:
		v.Usage = usage(e.Usage)
	case agent.SubagentStarted, agent.SubagentCompleted, agent.SubagentFailed:
		if e.Child == nil || (e.Child.Role != "planner" && e.Child.Role != "reviewer") {
			return nil
		}
		child := *e.Child
		v.Child = &child
		v.Usage = usage(e.Usage)
	}
	return v
}

// Validate again after reading SQLite. A legacy or damaged log must not
// smuggle arbitrary strings through the export boundary.
func (e Event) Valid() bool {
	if !slices.Contains(kinds, e.Kind) || e.MS < 0 || (e.Kind == agent.TurnStarted) != (e.Start != nil) {
		return false
	}
	if e.Tool != "" && !slices.Contains(tools, e.Tool) {
		return false
	}
	switch e.Outcome {
	case "", "denied", "approved", "error", "ok", "timeout":
	default:
		return false
	}
	if e.Child != nil && e.Child.Role != "planner" && e.Child.Role != "reviewer" {
		return false
	}
	if h := e.Start; h != nil {
		if !slices.Contains(providers, h.Provider) || !slices.Contains(stages, h.Stage) {
			return false
		}
		for _, s := range []string{h.Task, h.Model} {
			if _, err := hex.DecodeString(s); len(s) != 16 || err != nil {
				return false
			}
		}
	}
	return true
}
