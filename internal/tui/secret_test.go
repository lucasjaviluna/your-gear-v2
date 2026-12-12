package tui

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

func TestSecretPromptMasksAndDiscardsCancelledInput(t *testing.T) {
	field := textinput.New()
	field.EchoMode = textinput.EchoPassword
	m := &secretPrompt{field: field}
	m.Init()
	m.field.SetValue("synthetic-test-key")
	if strings.Contains(m.View().Content, "synthetic-test-key") {
		t.Fatal("credential is visible")
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd == nil || m.submitted || m.field.Value() != "" {
		t.Fatal("Escape did not discard the credential")
	}
}
