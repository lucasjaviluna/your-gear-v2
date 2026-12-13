package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
)

type failedStreamer struct{}

func (failedStreamer) Stream(context.Context, []provider.Message) <-chan provider.Event {
	out := make(chan provider.Event, 1)
	out <- provider.Event{Err: errors.New("error de prueba")}
	close(out)
	return out
}

func TestChatStreamsAndCompletes(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{})
	m.Init()
	for _, char := range "hola" {
		m.Update(tea.KeyPressMsg{Code: char, Text: string(char)})
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || m.status != "Generando…" {
		t.Fatalf("Enter did not start a turn: %q", m.status)
	}

	_, cmd = m.Update(cmd()) // turn.started
	_, cmd = m.Update(cmd())
	if cmd == nil || !strings.Contains(m.View().Content, "Recibí tu mensaje:") || m.cancel == nil {
		t.Fatalf("first delta not shown during streaming: %q", m.View().Content)
	}
	for range 5 {
		if cmd == nil {
			t.Fatal("stream ended early")
		}
		_, cmd = m.Update(cmd())
	}
	if cmd != nil || m.status != "Completado" || m.cancel != nil {
		t.Fatalf("turn did not complete: %q", m.status)
	}
	if !strings.Contains(m.transcript.String(), "Recibí tu mensaje: hola") {
		t.Fatalf("response missing from transcript: %q", m.transcript.String())
	}
}

func TestChatDiscardsStaleEventAfterCancel(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{})
	m.input.SetValue("primer turno")
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	stale := cmd()
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.status != "Cancelado" || m.cancel != nil {
		t.Fatalf("Escape did not cancel the turn: %q", m.status)
	}
	m.input.SetValue("segundo turno")
	_, next := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if next == nil {
		t.Fatal("could not start a new turn after cancelling")
	}
	want := m.transcript.String()
	if _, cmd := m.Update(stale); cmd != nil || m.transcript.String() != want {
		t.Fatal("an event from the cancelled turn changed the new turn")
	}
	m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if m.cancel != nil {
		t.Fatal("quit did not cancel the active turn")
	}
}

func TestNewChatDiscardsPreviousChatsEvents(t *testing.T) {
	previous := newChat(t.Context(), provider.Fake{})
	next := previous.startTurn("primer chat")
	started := next()
	_, next = previous.Update(started)
	stale := next()
	previous.endTurn("Cancelado")

	current := newChat(t.Context(), provider.Fake{})
	current.startTurn("segundo chat")
	defer current.endTurn("Cancelado")
	before := current.transcript.String()
	if _, cmd := current.Update(stale); cmd != nil || before != current.transcript.String() {
		t.Fatal("the previous chat injected text into the new chat")
	}
}

func TestChatMultilineAndInputHistory(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{})
	m.Init()
	for _, r := range "primera" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.Update(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	for _, r := range "segunda" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if m.input.Value() != "primera\nsegunda" {
		t.Fatalf("multiline input: %q", m.input.Value())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.input.SetValue("borrador")
	m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	if m.input.Value() != "primera\nsegunda" {
		t.Fatalf("history: %q", m.input.Value())
	}
	m.Update(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	if m.input.Value() != "borrador" {
		t.Fatalf("draft: %q", m.input.Value())
	}
}

func TestChatRetryRequiresExplicitAction(t *testing.T) {
	m := newChat(t.Context(), failedStreamer{})
	m.input.SetValue("hola")
	_, next := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, next = m.Update(next()) // turn.started
	m.Update(next())
	if m.cancel != nil || m.retryPrompt != "hola" || len(m.messages) != 0 {
		t.Fatal("failed turn was committed or cannot be retried")
	}
	_, next = m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	if next == nil || m.cancel == nil || m.pending != "hola" {
		t.Fatal("explicit retry did not start the failed prompt")
	}
	m.endTurn("Cancelado")
}

func TestChatHelpAndSmallTerminal(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{})
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 24, Height: 10})
	cursor := m.View().Cursor
	if m.input.VirtualCursor() || cursor == nil || cursor.Position.Y != m.history.Height()+3 {
		t.Fatalf("expected a single terminal cursor at the editor, got %+v", cursor)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	if m.View().Cursor != nil {
		t.Fatal("help should hide the editor's cursor")
	}
	if !strings.Contains(m.View().Content, "Ayuda") {
		t.Fatal("help not shown")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.help || !strings.Contains(m.View().Content, "Your Gear") {
		t.Fatal("escape did not return to chat")
	}
}

func TestChatDiagnosticAndNextMessage(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{})
	next := m.startTurn("/test-tool")
	for i := 0; next != nil && i < 20; i++ {
		_, next = m.Update(next())
	}
	if m.status != "Completado" || len(m.messages) != 4 || !strings.Contains(m.transcript.String(), "[gear_test: GEAR_TEST_OK]") {
		t.Fatalf("diagnostic did not finish: %q", m.transcript.String())
	}
	next = m.startTurn("hola")
	for i := 0; next != nil && i < 20; i++ {
		_, next = m.Update(next())
	}
	if m.status != "Completado" || len(m.messages) != 6 {
		t.Fatalf("conversation did not continue: %q", m.status)
	}
}

func TestWorkspaceApprovalFromTUI(t *testing.T) {
	for _, allow := range []bool{false, true} {
		dir := t.TempDir()
		m := newChat(t.Context(), provider.Fake{})
		m.startTurn("/workspace " + dir)
		if m.workspace == nil || m.shellEnabled {
			t.Fatal("workspace was not enabled explicitly")
		}
		next := m.startTurn(`tool: write_file {"path":"example.txt","content":"hello"}`)
		for i := 0; next != nil && i < 20 && m.approval == nil; i++ {
			_, next = m.Update(next())
		}
		if m.approval == nil || !strings.Contains(m.transcript.String(), "+ \"hello\"") || next == nil {
			t.Fatalf("approval missing: %q", m.transcript.String())
		}
		name := filepath.Join(dir, "example.txt")
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatal("file exists before approval")
		}
		decision := 'n'
		if allow {
			decision = 'y'
		}
		m.Update(tea.KeyPressMsg{Code: decision, Mod: tea.ModCtrl})
		for i := 0; next != nil && i < 20; i++ {
			_, next = m.Update(next())
		}
		if m.status != "Completado" {
			t.Fatalf("turn not completed: %q", m.status)
		}
		data, err := os.ReadFile(name)
		if allow && (err != nil || string(data) != "hello") {
			t.Fatalf("approved write failed: %v, %q", err, data)
		}
		if !allow && !os.IsNotExist(err) {
			t.Fatal("denied write modified the filesystem")
		}
		m.startTurn("/workspace off")
		if m.workspace != nil || len(m.messages) != 0 {
			t.Fatal("workspace history not cleared")
		}
	}
}

func TestWorkspaceContextDoesNotPersist(t *testing.T) {
	m := newChat(t.Context(), provider.Fake{})
	m.startTurn("/workspace " + t.TempDir())
	next := m.startTurn("hola")
	for i := 0; next != nil && i < 20; i++ {
		_, next = m.Update(next())
	}
	if m.status != "Completado" || len(m.messages) != 2 || m.messages[0].Text != "hola" {
		t.Fatalf("runtime context changed history: %+v", m.messages)
	}
}

func TestSavedWorkspaceSessionRestoresWithoutEffects(t *testing.T) {
	dbDir, project := t.TempDir(), t.TempDir()
	store, err := session.Open(t.Context(), dbDir)
	if err != nil {
		t.Fatal(err)
	}
	m := newChat(t.Context(), provider.Fake{})
	m.store = store
	m.startTurn("/workspace " + project)
	m.startTurn("/shell on")
	next := m.startTurn(`tool: write_file {"path":"once.txt","content":"hello"}`)
	for i := 0; next != nil && i < 30; i++ {
		_, next = m.Update(next())
		if m.approval != nil {
			m.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
		}
	}
	if m.status != "Completado" || m.saved.ID == "" {
		t.Fatalf("turn: %s", m.status)
	}
	id := m.saved.ID
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(project, "once.txt")); err != nil {
		t.Fatal(err)
	}
	store, err = session.Open(t.Context(), dbDir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	restored := newChat(t.Context(), provider.Fake{})
	restored.store = store
	restored.startTurn("/sessions")
	if !restored.picker || len(restored.choices) != 1 {
		t.Fatal("saved session not listed")
	}
	restored.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if restored.saved.ID != id || restored.workspace != nil || restored.shellEnabled || !restored.resumePending || len(restored.messages) != 4 {
		t.Fatalf("invalid restore: %+v", restored.saved)
	}
	if next := restored.startTurn("continue"); next != nil {
		t.Fatal("resumed without workspace confirmation")
	}
	restored.startTurn("/workspace " + project)
	if restored.workspace == nil || restored.shellEnabled || len(restored.messages) != 4 {
		t.Fatal("workspace confirmation lost history or restored shell")
	}
	if _, err := os.Stat(filepath.Join(project, "once.txt")); !os.IsNotExist(err) {
		t.Fatal("restore replayed an effect")
	}
}
