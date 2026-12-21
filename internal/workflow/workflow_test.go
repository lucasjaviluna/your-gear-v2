package workflow

import (
	"strings"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func TestPlanValidation(t *testing.T) {
	const plan = "Objetivo: corregir total\nPasos: sumar productos\nCriterios: total([]) == 0"
	full := plan + strings.Repeat("x", MaxPlan-len(plan))
	for _, text := range []string{plan, full} {
		if !(State{Plan: text}).ValidPlan() {
			t.Errorf("rejected valid plan with %d bytes", len(text))
		}
	}
	for _, text := range []string{
		"Objetivo: \nPasos: leer\nCriterios: verificar",
		"Objetivo: revisar\nPasos:\t\nCriterios: verificar",
		"Objetivo: revisar\nPasos: leer\nCriterios: ",
		"Objetivo: revisar\nCriterios: verificar\nPasos: leer",
		plan + "\x1b", plan + "\u202e", full + "á",
	} {
		if (State{Plan: text}).ValidPlan() {
			t.Errorf("accepted invalid plan with %d bytes", len(text))
		}
	}
}

func TestTraceCommitsOnlyOnCompletion(t *testing.T) {
	run := Start(State{Task: "revisar"}, Spec)
	run.Observe(agent.Event{Kind: agent.ModelDelta})
	run.Observe(agent.Event{Kind: agent.ToolRequested})
	run.Observe(agent.Event{Kind: agent.ToolDecision})
	run.Observe(agent.Event{Kind: agent.UsageUpdated, Usage: &agent.Usage{InputTokens: 5}})
	run.Observe(agent.Event{Kind: agent.UsageUpdated, Usage: &agent.Usage{InputTokens: 12}})
	if run.State.Last() != "" || run.State.Revision != 0 {
		t.Fatal("partial plan was committed")
	}
	run.Observe(agent.Event{Kind: agent.TurnCompleted, History: []agent.Message{{Role: agent.Assistant, Text: "draft"}}})
	if run.State.Last() != Spec || run.State.Revision != 1 || run.State.Plan != "draft" {
		t.Fatalf("missing draft: %+v", run.State)
	}
	trace := run.State.Steps[0]
	if trace.FirstTextMS == nil || trace.Calls != 1 || trace.Decisions != 1 || trace.Usage == nil || trace.Usage.InputTokens != 12 {
		t.Fatalf("incorrect trace: %+v", trace)
	}
	interrupted := Start(run.State, Implement)
	interrupted.Observe(agent.Event{Kind: agent.TurnCancelled})
	if interrupted.State.Last() != Spec || len(interrupted.State.Steps) != 1 {
		t.Fatal("cancelled implementation advanced the workflow")
	}
}

func TestCompareSeparatesModesAndMissingUsage(t *testing.T) {
	usage := &agent.Usage{InputTokens: 10, OutputTokens: 5}
	report := Compare([]State{
		{Verdict: "pass", Steps: []Trace{{Stage: Direct, Millis: 10, Usage: usage}}},
		{Verdict: "fail", Steps: []Trace{{Stage: Direct, Millis: 30}}},
		{Verdict: "pass", Steps: []Trace{
			{Stage: Spec, Millis: 5, Usage: usage},
			{Stage: Implement, Millis: 40, Usage: usage},
			{Stage: Verify, Millis: 15, Usage: usage},
		}},
	})
	for _, want := range []string{
		"directo · éxito manual 1/2 · media 20 ms [10–30] · tokens medios 15 (1/2 con datos)",
		"SDD · éxito manual 1/1 · media 60 ms [60–60] · tokens medios 45 (1/1 con datos)",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %q in %s", want, report)
		}
	}
	partial := Compare([]State{{Verdict: "fail", Steps: []Trace{{Stage: Spec, Usage: usage}, {Stage: Implement}, {Stage: Verify, Usage: usage}}}})
	if !strings.Contains(partial, "directo · sin muestras") || !strings.Contains(partial, "tokens medios desconocidos") {
		t.Errorf("partial usage reported as complete: %s", partial)
	}
}
