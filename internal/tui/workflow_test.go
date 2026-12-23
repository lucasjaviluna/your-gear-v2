package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/classify"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
)

func TestClassificationCancelAndOverride(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{})
	const draft = "/classify Corregí el total"
	first := m.startTurn(draft)
	if first == nil || m.review == nil {
		t.Fatal("classification did not start")
	}
	late := first()
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.review != nil || m.input.Value() != draft {
		t.Fatal("cancellation lost the draft")
	}
	second := m.startTurn("/classify Hacelo")
	if second == nil || m.review == nil {
		t.Fatal("second classification did not start")
	}
	m.Update(late)
	if m.review == nil || m.review.cancel == nil || m.review.choice.Class != "" {
		t.Fatal("late response changed the active review")
	}
	m.Update(second())
	if m.review == nil || m.review.choice.Class != "incierta" {
		t.Fatal("ambiguous task was not classified as uncertain")
	}
	if m.reviewKey("ctrl+y") != nil || m.review == nil {
		t.Fatal("ambiguous task must stay in review")
	}
	m.reviewKey("3")
	m.reviewKey("s")
	if m.review.choice.Route() != classify.Work || m.reviewKey("ctrl+y") != nil || m.review == nil {
		t.Fatal("change without workspace was accepted")
	}
	m.reviewKey("c")
	if !m.review.manual || m.review.choice.Route() != classify.Plan || m.review.result.Class != "incierta" {
		t.Fatal("override did not preserve the initial decision")
	}
	finishWorkflowTurn(t, m, m.reviewKey("ctrl+y"))
	if m.flow.Last() != workflow.Spec || m.planScreen == nil || m.flow.Task != "Hacelo" {
		t.Fatalf("manual route did not open a plan: %+v", m.flow)
	}
}

func finishWorkflowTurn(t *testing.T, m *chat, next tea.Cmd) {
	t.Helper()
	if next == nil {
		t.Fatalf("turn not started: %s", m.status)
	}
	for i := 0; next != nil && i < 40; i++ {
		_, next = m.Update(next())
		if m.approval != nil {
			t.Fatal("unexpected approval")
		}
	}
	if next != nil || m.cancel != nil {
		t.Fatalf("turn did not terminate: %s", m.status)
	}
}

type planProvider struct {
	provider.Fake
	tools  []string
	prompt string
}

func (p *planProvider) StreamTools(ctx context.Context, messages []agent.Message, tools []agent.ToolSpec, required bool) <-chan agent.TextEvent {
	last := messages[len(messages)-1]
	if last.Role == agent.User {
		p.prompt = last.Text
		p.tools = nil
		for _, tool := range tools {
			p.tools = append(p.tools, tool.Name)
		}
		slices.Sort(p.tools)
		if strings.HasPrefix(last.Text, "Implementá la revisión") {
			out := make(chan agent.TextEvent, 1)
			call := agent.ToolCall{ID: "write-1", Name: "write_file", Arguments: []byte("{\"path\":\"total.txt\",\"content\":\"42\"}")}
			out <- agent.TextEvent{Calls: []agent.ToolCall{call}}
			close(out)
			return out
		}
	}
	return p.Fake.StreamTools(ctx, messages, tools, required)
}

func TestPlanEditResumeApproveAndVerify(t *testing.T) {
	ctx, project := t.Context(), t.TempDir()
	store, err := session.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := &planProvider{}
	m := newChat(ctx, source)
	m.store = store
	m.startTurn("/workspace " + project)
	m.startTurn("/shell on")
	readOnly := []string{"list_files", "read_file", "search_files"}
	finishWorkflowTurn(t, m, m.startTurn("/plan Corregí el total"))
	if m.planScreen == nil || m.flow.Revision != 1 || !slices.Equal(source.tools, readOnly) {
		t.Fatalf("unexpected specification: %+v tools %v", m.flow, source.tools)
	}
	if m.startStage(m.flow, workflow.Verify, "", "") != nil {
		t.Fatal("verification started before implementation")
	}
	m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	if m.planScreen.editor == nil {
		t.Fatal("editor did not open")
	}
	m.planScreen.editor.SetValue("Objetivo: incompleto")
	m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.flow.Revision != 1 || m.planScreen.editor == nil {
		t.Fatal("invalid edit replaced the draft")
	}
	const edited = "Objetivo: recalcular\nPasos: guardar total\nCriterios: resultado 42"
	m.planScreen.editor.SetValue(edited)
	m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.flow.Revision != 2 || m.flow.Plan != edited || m.cancel != nil {
		t.Fatalf("unexpected edited draft: %+v", m.flow)
	}

	restored := newChat(ctx, source)
	restored.store = store
	restored.startTurn("/resume " + m.saved.ID)
	if !restored.resumePending || restored.shellEnabled || restored.flow.Plan != edited || restored.flow.Revision != 2 {
		t.Fatalf("invalid restored plan: %+v", restored.flow)
	}
	restored.startTurn("/workspace " + t.TempDir())
	if restored.workspace != nil {
		t.Fatal("restored plan accepted a different workspace")
	}
	restored.startTurn("/workspace " + project)
	restored.startTurn("/shell on")
	if restored.startTurn("/plan approve") != nil || restored.planScreen == nil {
		t.Fatal("approval must wait for explicit confirmation")
	}
	_, next := restored.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	for i := 0; i < 20 && next != nil && restored.approval == nil; i++ {
		_, next = restored.Update(next())
	}
	if restored.approval == nil {
		t.Fatalf("write did not request its own approval: %s", restored.status)
	}
	if !strings.Contains(source.prompt, "revisión 2") || !strings.HasSuffix(source.prompt, edited) || !slices.Contains(source.tools, "run_command") {
		t.Fatalf("incorrect implementation request: %q %v", source.prompt, source.tools)
	}
	restored.Update(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	finishWorkflowTurn(t, restored, next)
	if _, err := os.Stat(filepath.Join(project, "total.txt")); !os.IsNotExist(err) {
		t.Fatalf("denied write affected workspace: %v", err)
	}
	if restored.flow.Last() != workflow.Implement {
		t.Fatalf("missing implementation trace: %s", restored.status)
	}
	finishWorkflowTurn(t, restored, restored.startTurn("/plan verify"))
	if !slices.Equal(source.tools, readOnly) || !strings.HasSuffix(source.prompt, edited) {
		t.Fatalf("invalid verification request: %q %v", source.prompt, source.tools)
	}
	saved, err := store.Load(ctx, restored.scope(), m.saved.ID)
	if err != nil || saved.Workflow.Last() != workflow.Verify || len(saved.Workflow.Steps) != 3 || saved.Workflow.Revision != 2 {
		t.Fatalf("missing durable workflow: %+v %v", saved.Workflow, err)
	}
	report, err := store.Metrics(ctx, restored.scope(), m.saved.ID)
	if err != nil || len(report.Tasks) != 1 || len(report.Turns) != 3 || report.Summary.Denied != 1 || report.Summary.ToolErrors != 1 || report.Turns[0].Revision != 2 || report.Turns[1].Revision != 2 {
		t.Fatalf("missing correlated SDD metrics: %+v %v", report, err)
	}
	trace := report.Trace("")
	if strings.Contains(trace, edited) || !strings.Contains(trace, "tool.decision write_file denied") || strings.Index(trace, workflow.Spec) > strings.Index(trace, workflow.Verify) {
		t.Fatalf("invalid SDD trace: %s", trace)
	}
}
