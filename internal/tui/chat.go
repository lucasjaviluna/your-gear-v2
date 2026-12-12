package tui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

func Run(ctx context.Context, source provider.Streamer, identity string, reportUsage bool, input io.Reader, output io.Writer) error {
	m := newChat(ctx, source)
	m.identity = identity
	m.reportUsage = reportUsage
	_, err := tea.NewProgram(m,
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
	ctx         context.Context
	source      provider.Streamer
	identity    string
	reportUsage bool
	usage       *provider.Usage
	messages    []provider.Message
	pending     string
	reply       strings.Builder
	input       textinput.Model
	history     viewport.Model
	transcript  strings.Builder
	status      string
	turn        uint64
	cancel      context.CancelFunc
	events      <-chan provider.Event
}

func newChat(ctx context.Context, source provider.Streamer) *chat {
	input := textinput.New()
	input.Placeholder = "Escribí un mensaje"
	input.CharLimit = 4096

	history := viewport.New(viewport.WithWidth(80), viewport.WithHeight(16))
	history.SoftWrap = true
	return &chat{
		ctx: ctx, source: source, input: input, history: history,
		status: "Listo", identity: "Proveedor simulado",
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
			m.messages = append(m.messages,
				provider.Message{Role: "user", Text: m.pending},
				provider.Message{Role: "assistant", Text: m.reply.String()},
			)
			m.endTurn("Completado")
			return m, nil
		}
		if msg.event.Usage != nil {
			m.usage = msg.event.Usage
		}
		if msg.event.Text != "" {
			text := strings.Map(func(r rune) rune {
				if unicode.IsControl(r) && r != '\t' && r != '\n' {
					return -1
				}
				return r
			}, msg.event.Text)
			m.reply.WriteString(text)
			m.transcript.WriteString(text)
			m.updateHistory()
		}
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
	m.usage = nil
	m.pending = prompt
	m.turn++
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	messages := append([]provider.Message(nil), m.messages...)
	messages = append(messages, provider.Message{Role: "user", Text: prompt})
	m.events = m.source.Stream(ctx, messages)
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
	m.pending = ""
	m.reply.Reset()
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
	title := lipgloss.NewStyle().Bold(true).Render("Your Gear · " + m.identity)
	status := m.status
	if m.reportUsage {
		if m.usage == nil {
			status += " · Tokens: desconocidos"
		} else {
			status += fmt.Sprintf(" · Tokens: %d entrada / %d salida", m.usage.InputTokens, m.usage.OutputTokens)
		}
	}
	view := tea.NewView(title + "\n\n" + m.history.View() + "\n" + status + "\n" +
		m.input.View() + "\nEnter enviar · Esc cancelar · Ctrl+C salir")
	view.AltScreen = true
	return view
}
