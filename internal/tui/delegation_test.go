package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

func TestDelegateWorkspaceSessionAndResume(t *testing.T) {
	m := memoryTestChat(t, provider.Fake{})
	path := filepath.Join(m.workspace.Path(), "example.txt")
	if err := os.WriteFile(path, []byte("lectura delegada"), 0600); err != nil {
		t.Fatal(err)
	}
	m.startTurn("/shell on")
	m.startTurn("/classify on")
	m.compactNext = true
	const command = `/delegate both tool: read_file {"path":"example.txt"}`
	finishWorkflowTurn(t, m, m.startTurn(command))
	if m.status != "Completado" || m.review != nil || !m.compactNext || !m.shellEnabled || m.planScreen != nil {
		t.Fatalf("unexpected UI state %s", m.status)
	}
	item, err := m.store.Load(t.Context(), m.scope(), m.saved.ID)
	if err != nil || item.State != "ready" || len(item.History) != 2 || item.History[0].Text != command || item.Workflow.Last() != "" {
		t.Fatalf("unexpected durable session %+v %v", item, err)
	}
	report := item.History[1].Text
	if strings.Count(report, "lectura delegada") != 2 || !strings.HasPrefix(report, "[planner #") || !strings.Contains(report, "[reviewer #") || !strings.Contains(m.transcript.String(), report) {
		t.Fatalf("incomplete report %s", report)
	}
	inspection, err := m.store.Inspect(t.Context(), m.saved)
	if err != nil || strings.Count(inspection, "subagent.started") != 2 || strings.Count(inspection, "subagent.completed") != 2 || strings.Contains(inspection, "tool.requested") {
		t.Fatalf("unexpected diagnostics %s %v", inspection, err)
	}
	m.startTurn("/new")
	m.startTurn("/resume " + item.ID)
	if !m.resumePending || m.shellEnabled || !strings.Contains(m.transcript.String(), report) || m.startTurn(command) != nil {
		t.Fatal("resume lost report or granted access")
	}
}

func TestDelegateRouting(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{})
	m.autoClassify = true
	if m.startTurn("/delegate planner tarea") != nil || !strings.Contains(m.status, "/workspace") {
		t.Fatal("workspace required")
	}
	m.startTurn("/workspace " + t.TempDir())
	for _, cmd := range []string{"/delegate", "/delegate both", "/delegate worker tarea", "/DELEGATE\nunknown tarea"} {
		if m.startTurn(cmd) != nil || m.review != nil || !strings.Contains(m.status, "Usá /delegate") {
			t.Fatalf("invalid command forwarded %q", cmd)
		}
	}
	m.readOnly = true
	if m.startTurn("/delegate both tarea") != nil {
		t.Fatal("delegation bypassed read-only state")
	}
	m.readOnly = false
	for _, role := range []string{"planner", "reviewer"} {
		finishWorkflowTurn(t, m, m.startTurn("/delegate "+role+" tarea"))
		if text := m.messages[len(m.messages)-1].Text; !strings.HasPrefix(text, "["+role+" #") || strings.Count(text, " #") != 1 {
			t.Fatalf("role %s received %s", role, text)
		}
	}
	finishWorkflowTurn(t, m, m.startTurn("/plan una tarea"))
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.startTurn("/delegate reviewer tarea") != nil || !strings.Contains(m.status, "Flujo pendiente") {
		t.Fatal("delegation bypassed pending plan")
	}
}

func TestDelegateCancelAndRecovery(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEscape}, {Code: 'c', Mod: tea.ModCtrl}} {
		t.Run(key.String(), func(t *testing.T) {
			m := memoryTestChat(t, provider.Fake{})
			finishWorkflowTurn(t, m, m.startTurn("historial previo"))
			m.source = provider.Fake{Delay: time.Hour}
			const cmd = "/delegate both tarea"
			next := m.startTurn(cmd)
			for range 3 {
				_, next = m.Update(next())
			}
			if strings.Count(m.transcript.String(), "en curso") != 2 {
				t.Fatal("missing live status")
			}
			m.Update(key)
			finishWorkflowTurn(t, m, next)
			item, err := m.store.Load(t.Context(), m.scope(), m.saved.ID)
			if err != nil || item.State != "review" || len(item.History) != 2 || len(m.messages) != 2 || m.status != "Cancelado" {
				t.Fatalf("cancel state %+v %s %v", item, m.status, err)
			}
			m.Update(agent.Event{Turn: m.turn, Kind: agent.ModelDelta, Text: "late"})
			if strings.Contains(m.transcript.String(), "late") {
				t.Fatal("late event published")
			}
			if err := m.store.Review(t.Context(), item); err != nil {
				t.Fatal(err)
			}
			if m.startTurn(cmd) != nil || !strings.Contains(m.status, "recuperación") {
				t.Fatal("recovery was bypassed")
			}
		})
	}
}
