package tui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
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

type chat struct {
	ctx          context.Context
	source       provider.Streamer
	identity     string
	reportUsage  bool
	width        int
	help         bool
	backToHome   bool
	usage        *agent.Usage
	messages     []agent.Message
	pending      string
	reply        strings.Builder
	input        textarea.Model
	inputHistory []string
	historyIndex int
	historyDraft string
	retryPrompt  string
	history      viewport.Model
	transcript   strings.Builder
	status       string
	turn         agent.TurnID
	cancel       context.CancelFunc
	events       <-chan agent.Event
}

func newChat(ctx context.Context, source provider.Streamer) *chat {
	input := textarea.New()
	input.Placeholder = "Escribí un mensaje"
	input.CharLimit = 4096
	input.ShowLineNumbers = false
	input.SetVirtualCursor(false)
	input.SetHeight(3)
	input.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("alt+enter", "ctrl+j"))

	history := viewport.New(viewport.WithWidth(80), viewport.WithHeight(16))
	history.SoftWrap = true
	return &chat{
		ctx: ctx, source: source, input: input, history: history,
		status: "Listo", identity: "Proveedor simulado", width: 80,
	}
}

func (m *chat) Init() tea.Cmd {
	return m.input.Focus()
}

func (m *chat) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(1, msg.Width)
		m.history.SetWidth(max(1, msg.Width))
		m.history.SetHeight(max(1, msg.Height-8))
		m.input.SetHeight(max(1, min(3, msg.Height-5)))
		m.input.SetWidth(max(1, msg.Width-lipgloss.Width(m.input.Prompt)-1))
		m.history.GotoBottom()
		return m, nil
	case tea.KeyPressMsg:
		if m.help {
			if msg.String() == "esc" || msg.String() == "f1" {
				m.help = false
				return m, nil
			}
			if msg.String() != "ctrl+c" {
				return m, nil
			}
		}
		switch msg.String() {
		case "f1":
			m.help = true
			return m, nil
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
		case "ctrl+p":
			if m.historyIndex > 0 {
				if m.historyIndex == len(m.inputHistory) {
					m.historyDraft = m.input.Value()
				}
				m.historyIndex--
				m.input.SetValue(m.inputHistory[m.historyIndex])
			}
			return m, nil
		case "ctrl+n":
			if m.historyIndex < len(m.inputHistory) {
				m.historyIndex++
				if m.historyIndex == len(m.inputHistory) {
					m.input.SetValue(m.historyDraft)
				} else {
					m.input.SetValue(m.inputHistory[m.historyIndex])
				}
			}
			return m, nil
		case "ctrl+r":
			if m.cancel == nil && m.retryPrompt != "" {
				return m, m.startTurn(m.retryPrompt)
			}
			return m, nil
		}
	case agent.Event:
		if m.cancel == nil || msg.Turn != m.turn {
			return m, nil
		}
		switch msg.Kind {
		case agent.TurnFailed:
			m.retryPrompt = m.pending
			m.endTurn("Error del proveedor: " + msg.Err.Error())
			return m, nil
		case agent.TurnCancelled:
			m.endTurn("Cancelado")
			return m, nil
		case agent.TurnCompleted:
			m.retryPrompt = ""
			m.messages = msg.History
			m.endTurn("Completado")
			return m, nil
		case agent.UsageUpdated:
			m.usage = msg.Usage
		case agent.ToolRequested:
			m.status = "Ejecutando herramienta de diagnóstico…"
			m.transcript.WriteString("\n[gear_test: solicitada]\n")
			m.updateHistory()
		case agent.ToolCompleted:
			m.status = "Generando…"
			if msg.Result.Failed {
				m.transcript.WriteString("[gear_test: error]\n")
			} else {
				m.transcript.WriteString("[gear_test: GEAR_TEST_OK]\n")
			}
			m.updateHistory()
		case agent.ModelDelta:
			text := strings.Map(func(r rune) rune {
				if unicode.IsControl(r) && r != '\t' && r != '\n' {
					return -1
				}
				return r
			}, msg.Text)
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
	m.retryPrompt = ""
	if m.transcript.Len() > 0 {
		m.transcript.WriteString("\n\n")
	}
	m.transcript.WriteString("Vos: " + prompt + "\nGear: ")
	m.updateHistory()
	m.history.GotoBottom()
	m.input.Reset()
	m.inputHistory = append(m.inputHistory, prompt)
	m.historyIndex = len(m.inputHistory)
	m.historyDraft = ""
	m.status = "Generando…"
	m.usage = nil
	m.pending = prompt
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	messages := append([]agent.Message(nil), m.messages...)
	messages = append(messages, agent.Message{Role: agent.User, Text: prompt})
	var tools []agent.RegisteredTool
	if prompt == "/test-tool" {
		tools = agent.DiagnosticTools()
		messages[len(messages)-1].Text = "Llamá a gear_test y comunicá su resultado."
	}
	m.turn, m.events = agent.StartLoop(ctx, m.source, messages, tools, agent.DefaultLimits())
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
	} else if strings.HasPrefix(status, "Error del proveedor:") {
		m.transcript.WriteString(" [error]")
		m.updateHistory()
	}
}

func nextEvent(events <-chan agent.Event, turn agent.TurnID) tea.Cmd {
	return func() tea.Msg {
		event, open := <-events
		if !open {
			return agent.Event{Turn: turn, Kind: agent.TurnCancelled}
		}
		return event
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
	if m.help {
		help := "Ayuda · Esc para volver\n\nEnter: enviar mensaje\n/test-tool: diagnóstico del ciclo agéntico\nCtrl+J o Alt+Enter: nueva línea\nCtrl+P/N: historial de entrada\nRe Pág / Av Pág: recorrer conversación\nCtrl+R: reintentar respuesta fallida\nEsc: cancelar respuesta\nCtrl+C: salir"
		if m.backToHome {
			help += "\nCtrl+B: volver a perfiles y cerrar esta conversación"
		}
		view := tea.NewView(lipgloss.NewStyle().Width(m.width).Render(help))
		view.AltScreen = true
		return view
	}
	title := lipgloss.NewStyle().Bold(true).Render(ansi.Truncate("Your Gear · "+m.identity, m.width, "…"))
	status := m.status
	if m.reportUsage {
		if m.usage == nil {
			status += " · Tokens: desconocidos"
		} else {
			status += fmt.Sprintf(" · Tokens: %d entrada / %d salida", m.usage.InputTokens, m.usage.OutputTokens)
		}
	}
	help := "F1 ayuda · Enter enviar · Ctrl+J nueva línea · Ctrl+P/N historial · Ctrl+R reintentar · Esc cancelar · Ctrl+C salir"
	if m.width < 80 {
		help = "F1 ayuda · Enter enviar · Esc cancelar"
	}
	if m.backToHome {
		help = "Ctrl+B perfiles · " + help
	}
	beforeInput := title + "\n\n" + m.history.View() + "\n" + ansi.Truncate(status, m.width, "…") + "\n"
	view := tea.NewView(beforeInput + m.input.View() + "\n" + ansi.Truncate(help, m.width, "…"))
	if cursor := m.input.Cursor(); cursor != nil {
		cursor.Position.Y += strings.Count(beforeInput, "\n")
		view.Cursor = cursor
	}
	view.AltScreen = true
	return view
}
