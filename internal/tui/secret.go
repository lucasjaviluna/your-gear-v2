package tui

import (
	"context"
	"errors"
	"io"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

var ErrSecretCancelled = errors.New("ingreso de API key cancelado")

func ReadSecret(ctx context.Context, label string, input io.Reader, output io.Writer) (string, error) {
	field := textinput.New()
	field.EchoMode = textinput.EchoPassword
	field.Placeholder = "API key"
	field.CharLimit = 2049
	m := &secretPrompt{field: field, label: label}
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(input), tea.WithOutput(output)).Run()
	if err != nil {
		return "", ErrSecretCancelled
	}
	if !m.submitted {
		return "", ErrSecretCancelled
	}
	return m.field.Value(), nil
}

type secretPrompt struct {
	field     textinput.Model
	label     string
	submitted bool
}

func (m *secretPrompt) Init() tea.Cmd {
	return m.field.Focus()
}

func (m *secretPrompt) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.field.SetWidth(max(1, msg.Width-4))
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.field.Reset()
			return m, tea.Quit
		case "enter":
			if strings.TrimSpace(m.field.Value()) != "" {
				m.submitted = true
				return m, tea.Quit
			}
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.field, cmd = m.field.Update(msg)
	return m, cmd
}

func (m *secretPrompt) View() tea.View {
	view := tea.NewView(m.label + "\n\n" + m.field.View() + "\n\nEnter confirmar · Esc cancelar")
	view.AltScreen = true
	return view
}
