package tui

import (
	"context"
	"io"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

type streamer interface {
	Stream(context.Context, string) <-chan provider.Event
}

func Run(ctx context.Context, source streamer, input io.Reader, output io.Writer) error {
	_, err := tea.NewProgram(newChat(ctx, source),
		tea.WithContext(ctx), tea.WithInput(input), tea.WithOutput(output),
	).Run()
	return err
}

type streamMsg struct {
	turn  uint64
	event provider.Event
	open  bool
}

type chat struct {
	ctx        context.Context
	source     streamer
	input      textinput.Model
	history    viewport.Model
	transcript strings.Builder
	status     string
	turn       uint64
	cancel     context.CancelFunc
	events     <-chan provider.Event
}

func newChat(ctx context.Context, source streamer) *chat {
	input := textinput.New()
	input.Placeholder = "Escribí un mensaje"
	input.CharLimit = 4096

	history := viewport.New(viewport.WithWidth(80), viewport.WithHeight(16))
	history.SoftWrap = true
	return &chat{
		ctx: ctx, source: source, input: input, history: history, status: "Listo",
	}
}

func (m *chat) Init() tea.Cmd {
	return m.input.Focus()
}

func (m *chat) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.history.SetWidth(max(1, msg.Width))
		m.history.SetHeight(max(1, msg.Height-6))
		m.input.SetWidth(max(1, msg.Width-lipgloss.Width(m.input.Prompt)-1))
		m.history.GotoBottom()
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			m.endTurn("Cancelado")
			return m, tea.Quit
		case "esc":
			if m.cancel != nil {
				m.endTurn("Cancelado")
			}
			return m, nil
		case "enter":
			if prompt := strings.TrimSpace(m.input.Value()); m.cancel == nil && prompt != "" {
				return m, m.startTurn(prompt)
			}
			return m, nil
		case "pgup", "pgdown":
			var cmd tea.Cmd
			m.history, cmd = m.history.Update(msg)
			return m, cmd
		}
	case streamMsg:
		if m.cancel == nil || msg.turn != m.turn {
			return m, nil
		}
		if msg.event.Err != nil {
			m.endTurn("Error del proveedor: " + msg.event.Err.Error())
			return m, nil
		}
		if !msg.open {
			m.endTurn("Completado")
			return m, nil
		}
		m.transcript.WriteString(msg.event.Text)
		m.updateHistory()
		return m, nextEvent(m.events, m.turn)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *chat) startTurn(prompt string) tea.Cmd {
	if m.transcript.Len() > 0 {
		m.transcript.WriteString("\n\n")
	}
	m.transcript.WriteString("Vos: " + prompt + "\nGear: ")
	m.updateHistory()
	m.history.GotoBottom()
	m.input.Reset()
	m.status = "Generando…"
	m.turn++
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	m.events = m.source.Stream(ctx, prompt)
	return nextEvent(m.events, m.turn)
}

func (m *chat) endTurn(status string) {
	if m.cancel == nil {
		return
	}
	m.cancel()
	m.cancel = nil
	m.events = nil
	m.status = status
	if status == "Cancelado" {
		m.transcript.WriteString(" [cancelado]")
		m.updateHistory()
	}
}

func nextEvent(events <-chan provider.Event, turn uint64) tea.Cmd {
	return func() tea.Msg {
		event, open := <-events
		return streamMsg{turn: turn, event: event, open: open}
	}
}

func (m *chat) updateHistory() {
	atBottom := m.history.AtBottom()
	m.history.SetContent(m.transcript.String())
	if atBottom {
		m.history.GotoBottom()
	}
}

func (m *chat) View() tea.View {
	title := lipgloss.NewStyle().Bold(true).Render("Your Gear · Proveedor simulado")
	view := tea.NewView(title + "\n\n" + m.history.View() + "\n" + m.status + "\n" +
		m.input.View() + "\nEnter enviar · Esc cancelar · Ctrl+C salir")
	view.AltScreen = true
	return view
}
