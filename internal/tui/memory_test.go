package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
)

func memoryTestChat(t *testing.T, source provider.Streamer) *chat {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, root)
	}
	store, err := session.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	m := newChat(t.Context(), source)
	m.store = store
	m.startTurn("/workspace " + t.TempDir())
	if m.workspace == nil || m.knowledge != nil {
		t.Fatal("expected memory off in new project")
	}
	return m
}

func TestMemoryConsentAndStaleResult(t *testing.T) {
	m := memoryTestChat(t, provider.Fake{})
	m.autoClassify = true
	m.startTurn("/memory install")
	if m.memoryJob == nil || m.memoryJob.cancel != nil || m.review != nil {
		t.Fatal("installation must wait for approval without classification")
	}
	old := m.memoryJob
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.Update(memoryResult{op: old, message: "stale"})
	if m.memoryJob != nil || strings.Contains(m.transcript.String(), "stale") {
		t.Fatal("cancelled operation affected the chat")
	}
	if m.startTurn("/memory save decision Secret | token=private") != nil || m.review != nil || m.saved.ID != "" {
		t.Fatal("disabled command reached a model or created a session")
	}
}

type memoryProbe struct {
	provider.Fake
	prompt string
}

func (p *memoryProbe) StreamTools(_ context.Context, messages []agent.Message, _ []agent.ToolSpec, _ bool) <-chan agent.TextEvent {
	p.prompt = messages[len(messages)-1].Text
	out := make(chan agent.TextEvent, 1)
	out <- agent.TextEvent{Text: "ok"}
	close(out)
	return out
}

func TestSignedYTKChat(t *testing.T) {
	if os.Getenv("GEAR_TEST_SIGNED_YTK") != "1" {
		t.Skip("opt-in signed release test")
	}
	probe := &memoryProbe{}
	m := memoryTestChat(t, probe)
	command := func(text string, approve bool) {
		t.Helper()
		if next := m.startTurn(text); next != nil {
			m.Update(next())
		}
		if approve {
			if m.memoryJob == nil || m.memoryJob.cancel != nil {
				t.Fatalf("%s: missing preview: %s", text, m.status)
			}
			_, next := m.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
			if next == nil {
				t.Fatal("approval did not start operation")
			}
			m.Update(next())
		}
		if m.memoryJob != nil || !strings.Contains(m.status, "operación completada") {
			t.Fatalf("%s: %s", text, m.status)
		}
	}
	command("/memory install", true)
	command("/memory on", true)
	command("/memory doctor", false)
	finishWorkflowTurn(t, m, m.startTurn("hola"))
	m.startTurn("/memory save decision Test | token=private")
	if m.memoryJob != nil || strings.Contains(m.transcript.String(), "token=private") {
		t.Fatal("credential shown or accepted")
	}
	command("/memory save decision Facturación | Importes en centavos", true)
	linked, err := m.store.Load(t.Context(), m.scope(), m.saved.ID)
	if err != nil || linked.ExternalID == "" || linked.ExternalID != m.saved.ExternalID {
		t.Fatal("missing durable link:", err, m.status)
	}
	finishWorkflowTurn(t, m, m.startTurn("facturación"))
	if !strings.Contains(probe.prompt, "centavos") {
		t.Fatalf("missing knowledge: %q, %s", probe.prompt, m.status)
	}
	m.startTurn("/memory off")
	finishWorkflowTurn(t, m, m.startTurn("facturación"))
	if m.knowledge != nil || probe.prompt != "facturación" {
		t.Fatal("disabled memory affected the next request")
	}
	command("/memory on", true)
	command("/memory search centavos", false)
	command("/memory summary Mantener redondeo bancario", true)
	if m.saved.ExternalID == linked.ExternalID {
		t.Fatal("expected a new YTK session for the summary")
	}
	restored, err := m.store.Load(t.Context(), m.scope(), m.saved.ID)
	if err != nil || len(restored.History) != 6 || restored.History[2].Text != "facturación" {
		t.Fatal("memory commands or transient recall leaked into local history")
	}
}
