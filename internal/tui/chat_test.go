package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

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
