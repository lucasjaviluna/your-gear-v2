package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
	"github.com/lucasjaviluna/your-gear-v2/internal/tools"
)

type recoverySource struct {
	requests chan []agent.Message
}

func (s recoverySource) Stream(_ context.Context, messages []agent.Message) <-chan agent.TextEvent {
	s.requests <- messages
	out := make(chan agent.TextEvent, 1)
	out <- agent.TextEvent{Text: "verified"}
	close(out)
	return out
}

func TestRecoveryCenterStartupAndContext(t *testing.T) {
	ctx, dir, workspace := t.Context(), t.TempDir(), t.TempDir()
	store, err := session.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	// Match the production path: sessions store Workspace.Path(), not the
	// raw input, which may contain symlinks or Windows short path aliases.
	canonical, err := tools.Open(workspace)
	if err != nil {
		t.Fatal(err)
	}
	item, err := store.Create(ctx, session.Scope("test model"), canonical.Path())
	if err != nil {
		t.Fatal(err)
	}
	j, err := store.Begin(ctx, item, "original task")
	if err != nil {
		t.Fatal(err)
	}
	call := &agent.ToolCall{ID: "one", Name: "write_file", Arguments: []byte(`{"path":"x"}`)}
	for i, event := range []agent.Event{
		{Kind: agent.ToolRequested, Call: call},
		{Kind: agent.ToolExecuting, Call: call},
		{Kind: agent.TurnCancelled},
	} {
		event.Sequence = uint64(i + 1)
		if err := j.Record(event); err != nil {
			t.Fatal(err)
		}
	}
	home := &home{ctx: ctx, store: store, width: 80, height: 24, actions: HomeActions{
		List: func() ([]auth.Profile, error) { return nil, nil },
	}}
	home.Update(home.Init()())
	if !strings.Contains(home.View().Content, "1 sesiones pendientes") || strings.Contains(home.View().Content, "original task") {
		t.Fatal("startup did not notify, or leaked scoped details")
	}
	other := newChat(ctx, provider.Fake{})
	other.identity, other.store = "other model", store
	other.Init()
	if other.picker {
		t.Fatal("another identity saw pending sessions")
	}
	requests := make(chan []agent.Message, 1)
	m := newChat(ctx, recoverySource{requests: requests})
	m.identity, m.store = "test model", store
	m.Init()
	if !m.picker || !strings.Contains(m.View().Content, "CANCELADA") {
		t.Fatal("recovery center not opened")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.recoveryItem == nil {
		t.Fatal("no recovery detail")
	}
	m.Update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if !m.readOnly || m.startTurn("should not send") != nil {
		t.Fatal("read-only session accepted a request")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyF2})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if m.recoveryItem != nil || m.readOnly || !m.resumePending || m.workspace != nil || m.shellEnabled {
		t.Fatal("unsafe recovery state")
	}
	if m.startTurn("continue") != nil {
		t.Fatal("sent before workspace confirmation")
	}
	// The test provider is text-only. Verify the generated context directly
	// with beginSaved before the runtime selects workspace tool transport.
	m.startTurn("/workspace " + workspace)
	if m.workspace == nil || m.shellEnabled || m.input.Value() != continuationPrompt {
		t.Fatalf("workspace confirmation did not prepare continuation: status=%q stored=%q input=%q", m.status, m.saved.Workspace, m.input.Value())
	}
	journal, err := m.beginSaved("continue")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.recoveryData, "original task") || !strings.Contains(m.recoveryData, "uncertain_effect") {
		t.Fatalf("recovery context missing evidence: %q", m.recoveryData)
	}
	if err := journal.Record(agent.Event{Sequence: 1, Kind: agent.TurnCancelled}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-requests:
		t.Fatal("recovery navigation sent a model request")
	default:
	}
}

func TestRecoveryContextTransportIsUserEvidence(t *testing.T) {
	store, err := session.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	requests := make(chan []agent.Message, 1)
	m := newChat(t.Context(), recoverySource{requests: requests})
	m.store = store
	item, err := store.Create(t.Context(), m.scope(), "")
	if err != nil {
		t.Fatal(err)
	}
	j, err := store.Begin(t.Context(), item, "original task")
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Record(agent.Event{Sequence: 1, Kind: agent.TurnCancelled}); err != nil {
		t.Fatal(err)
	}
	if err := store.Review(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	if err := m.restore(t.Context(), item.ID); err != nil {
		t.Fatal(err)
	}
	next := m.startTurn("continue now")
	for i := 0; next != nil && i < 20; i++ {
		_, next = m.Update(next())
	}
	select {
	case messages := <-requests:
		if len(messages) != 2 || messages[0].Role != agent.Developer || strings.Contains(messages[0].Text, "original task") || messages[1].Role != agent.User || !strings.Contains(messages[1].Text, "original task") {
			t.Fatalf("bad recovery request: %+v", messages)
		}
	default:
		t.Fatal("no model request")
	}
	if m.status != "Completado" {
		t.Fatalf("recovery turn did not complete: %s", m.status)
	}
	count, err := store.PendingCount(t.Context())
	if err != nil || count != 0 {
		t.Fatalf("completed recovery still pending: %d %v", count, err)
	}
}
