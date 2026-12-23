package tui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

func (m *chat) delegate(arg string) tea.Cmd {
	var d agent.Delegation
	if split := strings.IndexFunc(arg, unicode.IsSpace); split >= 0 {
		d.Mode = strings.ToLower(arg[:split])
		d.Task = strings.TrimSpace(arg[split:])
	}
	if !d.Valid() {
		m.status = "Usá /delegate planner|reviewer|both TAREA · solo lectura"
		return nil
	}
	if m.readOnly || m.resumePending || m.recoveryData != "" {
		m.status = "Completá la recuperación antes de delegar"
		return nil
	}
	if m.workspace == nil {
		m.status = "Habilitá /workspace antes de delegar"
		return nil
	}
	project, err := m.workspace.ProjectInstructions(m.ctx)
	if err != nil {
		m.status = "AGENTS.md: " + safeTerminal(err.Error())
		return nil
	}
	ctx, record := m.prepareTurn(d.Command(), "Subagentes · solo lectura", d.Command(), nil, "delegate")
	if ctx == nil {
		return nil
	}
	if project != "" {
		m.localNotice("[Contexto del proyecto: AGENTS.md]")
	}
	m.workspaceTurn = true
	m.status = "Delegando · " + d.Mode + " · Esc para cancelar"
	limits := agent.DefaultLimits()
	limits.Rounds, limits.Calls = 12, 10
	m.turn, m.events, m.completion = agent.StartDelegation(ctx, m.source, m.messages, m.workspace.Registry(false), limits, project, record, d)
	return nextEvent(m.events, m.turn, m.completion)
}
