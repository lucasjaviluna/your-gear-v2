package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
)

func (m *chat) scope() string { return session.Scope(m.identity) }

func (m *chat) detachSaved() {
	m.ext = extensionState{}
	m.knowledge = nil
	m.flow = workflow.State{}
	m.saved = session.Session{}
	m.contextSummary = session.Entry{}
	m.resumePending = false
	m.readOnly = false
	m.recoveryData = ""
}

func (m *chat) beginSaved(prompt string) (session.TurnJournal, error) {
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	if m.readOnly {
		return nil, errors.New("sesión en solo lectura; F2 para recuperar o /new")
	}
	if m.resumePending {
		return nil, errors.New("habilitá explícitamente el workspace original antes de continuar: " + m.saved.Workspace)
	}
	if m.saved.ID == "" {
		workspace := ""
		if m.workspace != nil {
			workspace = m.workspace.Path()
		}
		item, err := m.store.Create(ctx, m.scope(), workspace)
		if err != nil {
			return nil, err
		}
		m.saved = item
	}
	item, err := m.store.Load(ctx, m.scope(), m.saved.ID)
	if err != nil {
		return nil, err
	}
	if item.State != "ready" && item.State != "recovering" {
		return nil, errors.New("sesión no lista: usá /session y /review; si sigue running, reiniciá Gear")
	}
	if store, ok := m.store.(interface {
		AutoCompact(context.Context, string) (bool, error)
		ContextSummary(context.Context, session.Session) (session.Entry, error)
	}); ok {
		enabled, err := store.AutoCompact(ctx, item.Scope)
		if err != nil {
			return nil, err
		}
		summary, err := store.ContextSummary(ctx, item)
		if err != nil {
			return nil, err
		}
		m.autoCompactOff, m.contextSummary = !enabled, summary
	}
	// Use the last committed history, even if the UI missed a terminal event.
	m.messages = append([]agent.Message(nil), item.History...)
	m.recoveryData = ""
	if item.State == "recovering" {
		if strings.HasPrefix(prompt, "/delegate ") {
			return nil, errors.New("completá la recuperación antes de delegar")
		}
		if prompt == "/test-tool" {
			return nil, errors.New("continuá la tarea con una instrucción normal; /new para diagnóstico")
		}
		recovery, err := m.store.Recovery(ctx, item)
		if err != nil {
			return nil, err
		}
		m.recoveryData, err = recovery.Evidence()
		if err != nil {
			return nil, err
		}
	}
	return m.store.Begin(ctx, item, prompt)
}

func (m *chat) sessionCommand(prompt string) bool {
	if m.store == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	var err error
	switch {
	case prompt == "/recovery":
		m.openRecoveryCenter(false)
	case prompt == "/sessions":
		m.choices, err = m.store.List(ctx, m.scope())
		if err == nil {
			m.recoveryOnly = false
			m.selection, m.picker = 0, true
		}
	case prompt == "/new":
		m.detachSaved()
		m.messages, m.inputHistory = nil, nil
		m.historyIndex, m.historyDraft = 0, ""
		m.transcript.Reset()
		m.workspace, m.shellEnabled = nil, false
		m.updateHistory()
		m.status = "Nueva sesión; permisos desactivados"
	case prompt == "/session doctor":
		err = m.store.Diagnostic(ctx)
		if err == nil {
			m.status = "SQLite: integridad OK"
		}
	case prompt == "/session":
		if m.saved.ID == "" {
			m.status = "Sin sesión activa"
			return true
		}
		var report string
		report, err = m.store.Inspect(ctx, m.saved)
		if err == nil {
			m.transcript.WriteString("\n" + safeTerminal(report) + "\n")
			m.updateHistory()
			m.history.GotoBottom()
			m.status = "Diagnóstico de sesión " + m.saved.ID
		}
	case prompt == "/review":
		if m.saved.ID == "" {
			m.status = "Sin sesión activa"
			return true
		}
		err = m.openRecoveryDetail(ctx, m.saved.ID)
	case prompt == "/archive" || prompt == "/unarchive":
		if m.saved.ID == "" {
			m.status = "Sin sesión activa"
			return true
		}
		err = m.openRecoveryDetail(ctx, m.saved.ID)
	case strings.HasPrefix(prompt, "/resume "):
		err = m.selectSaved(ctx, strings.TrimSpace(strings.TrimPrefix(prompt, "/resume ")))
	case strings.HasPrefix(prompt, "/delete "):
		args := strings.Fields(prompt)
		if len(args) != 3 || args[2] != "confirm" {
			m.status = "Usá /delete ID confirm para borrar una sesión local"
			return true
		}
		err = m.store.Delete(ctx, session.Session{ID: args[1], Scope: m.scope()})
		if err == nil {
			if args[1] == m.saved.ID {
				m.detachSaved()
				m.messages, m.inputHistory = nil, nil
				m.historyIndex, m.historyDraft = 0, ""
				m.transcript.Reset()
				m.workspace, m.shellEnabled = nil, false
				m.updateHistory()
			}
			m.status = "Sesión eliminada"
		}
	default:
		return false
	}
	if err != nil {
		m.status = safeTerminal(err.Error())
	}
	return true
}

func (m *chat) restore(ctx context.Context, id string) error {
	item, err := m.store.Load(ctx, m.scope(), id)
	if err != nil {
		return errors.New("sesión no disponible para el perfil y modelo seleccionados")
	}
	if item.State == "running" {
		return errors.New("sesión todavía running; reiniciá Gear para recuperar")
	}
	m.ext = extensionState{}
	m.knowledge = nil
	m.saved = item
	m.readOnly = item.State == "review" || item.State == "archived"
	m.flow = workflow.State{}
	if item.State == "ready" {
		m.flow = item.Workflow
	}
	m.recoveryData = ""
	m.messages = append([]agent.Message(nil), item.History...)
	m.workspace, m.shellEnabled = nil, false
	m.resumePending = item.Workspace != ""
	m.retryPrompt = ""
	m.inputHistory = nil
	m.historyDraft = ""
	m.transcript.Reset()
	for _, message := range item.History {
		switch message.Role {
		case agent.User:
			m.inputHistory = append(m.inputHistory, message.Text)
			m.transcript.WriteString("\nVos: " + safeTerminal(message.Text) + "\n")
		case agent.Assistant:
			m.transcript.WriteString("Gear: " + safeTerminal(message.Text) + "\n")
			for _, call := range message.Calls {
				m.transcript.WriteString("[" + safeTerminal(call.Name) + " solicitada]\n")
			}
		case agent.Tool:
			m.transcript.WriteString("[" + safeTerminal(message.Result.CallID) + "] " + safeTerminal(message.Result.Output) + "\n")
		}
	}
	m.historyIndex = len(m.inputHistory)
	m.transcript.WriteString("\n[Sesión restaurada; no se reejecutó ninguna operación.]\n")
	m.status = "Sesión restaurada"
	if m.flow.Last() != "" {
		m.transcript.WriteString(safeTerminal(m.flow.Report()) + "\n")
		if m.flow.Last() != workflow.Direct {
			m.transcript.WriteString("Usá /plan para revisar el flujo restaurado.\n")
		}
	}
	if m.resumePending {
		m.transcript.WriteString("Habilitá explícitamente el workspace original: " + safeTerminal(item.Workspace) + "\n")
	}
	if item.State == "review" || item.State == "recovering" || item.State == "archived" {
		report, err := m.store.Inspect(ctx, item)
		if err != nil {
			report = "No se pudo inspeccionar el último turno. Revisá el proyecto antes de continuar."
		}
		m.transcript.WriteString(safeTerminal(report) + "\nF2 o /review: revisá los efectos y confirmá si querés continuar. No se reejecuta el turno parcial.\n")
		m.status = recoveryLabel(item)
	}
	m.updateHistory()
	m.history.GotoBottom()
	return nil
}

func (m *chat) pick(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.picker = false
	case "ctrl+c":
		return tea.Quit
	case "up":
		m.selection = max(0, m.selection-1)
	case "down":
		m.selection = min(max(0, len(m.choices)-1), m.selection+1)
	case "enter":
		if len(m.choices) != 0 {
			ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
			defer cancel()
			if err := m.selectSaved(ctx, m.choices[m.selection].ID); err != nil {
				m.status = safeTerminal(err.Error())
			}
			m.picker = false
		}
	}
	return nil
}

func (m *chat) pickerView() tea.View {
	lines := []string{"Your Gear · Sesiones del perfil/modelo actual", "↑/↓ elegir · Enter abrir · Esc volver al chat"}
	if m.recoveryOnly {
		lines[0] = fmt.Sprintf("Recovery Center · %d pendientes", len(m.choices))
	}
	if len(m.choices) == 0 {
		lines = append(lines, "No hay sesiones guardadas.")
	}
	rows := max(1, (m.history.Height()-2)/2)
	start := max(0, m.selection-rows+1)
	for i := start; i < min(len(m.choices), start+rows); i++ {
		item := m.choices[i]
		prefix := "  "
		if i == m.selection {
			prefix = "> "
		}
		workspace := item.Workspace
		if workspace == "" {
			workspace = "(sin workspace)"
		}
		lines = append(lines, fmt.Sprintf("%s%s · %s · %s", prefix, recoveryLabel(item), item.ID[:min(8, len(item.ID))], safeLine(workspace)))
		lines = append(lines, "  "+safeLine(item.LastPrompt))
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, m.width, "…")
	}
	if m.status != "" && m.status != "Listo" {
		lines = append(lines, ansi.Truncate(safeLine(m.status), m.width, "…"))
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}
