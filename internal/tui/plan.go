package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasjaviluna/your-gear-v2/internal/classify"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
)

type planScreen struct {
	page   viewport.Model
	editor *textarea.Model
	notice string
}

func (m *chat) startStage(s workflow.State, stage, label, draft string) tea.Cmd {
	if m.readOnly || m.resumePending || m.recoveryData != "" {
		m.status = "Completá la recuperación antes de iniciar un flujo"
		return nil
	}
	route := classify.Work
	switch stage {
	case workflow.Spec:
		route = classify.Plan
	case workflow.Implement:
		if s.Last() != workflow.Spec || !s.ValidPlan() {
			m.status = "Revisá la especificación"
			return nil
		}
	case workflow.Verify:
		if s.Last() != workflow.Implement {
			m.status = "Primero implementá el plan aprobado"
			return nil
		}
		route = classify.Read
	case workflow.Direct:
	default:
		return nil
	}
	if s.Benchmark == "v1/analysis" && route == classify.Work {
		route = classify.Read
	}
	if s.Benchmark != "" && m.shellEnabled {
		m.status = "Desactivá el shell para continuar el benchmark"
		return nil
	}
	if m.workspace == nil && stage != workflow.Spec {
		m.status = "Habilitá /workspace antes de ejecutar"
		return nil
	}
	if label != "" {
		label += " · "
	}
	label += stage
	if s.Revision > 0 {
		label += fmt.Sprintf(" · revisión %d", s.Revision)
	}
	return m.submitPrompt(s.Prompt(stage), route, label, draft, workflow.Start(s, stage), stage)
}

func (m *chat) workflowCommand(prompt string) (bool, tea.Cmd) {
	command, arg, _ := strings.Cut(prompt, " ")
	arg = strings.TrimSpace(arg)
	if m.flow.Last() == workflow.Spec || m.flow.Last() == workflow.Implement {
		switch prompt {
		case "/plan", "/plan edit", "/plan approve", "/plan verify", "/plan discard", "/classify off", "/classify on":
		default:
			m.status = "Flujo pendiente · /plan para revisar o /plan discard"
			return true, nil
		}
	}
	if fields := strings.Fields(prompt); len(fields) > 0 && strings.EqualFold(fields[0], "/delegate") {
		return true, m.delegate(strings.TrimSpace(prompt[len(fields[0]):]))
	}
	switch command {
	case "/bench":
		return true, m.benchmark(arg)
	case "/direct":
		if arg == "" {
			m.status = "Usá /direct TAREA"
			return true, nil
		}
		return true, m.startStage(workflow.State{Task: arg}, workflow.Direct, "", prompt)
	case "/plan":
		switch arg {
		case "", "edit", "approve":
			if m.flow.Last() == "" || m.flow.Last() == workflow.Direct {
				m.status = "Usá /plan TAREA para preparar una especificación"
				return true, nil
			}
			m.input.Reset()
			m.openPlan()
			if arg == "edit" {
				return true, m.editPlan()
			}
			return true, nil
		case "verify":
			return true, m.startStage(m.flow, workflow.Verify, "", prompt)
		case "discard":
			if m.flow.Last() == "" {
				m.status = "Sin flujo activo"
				return true, nil
			}
			if m.saveFlow(workflow.State{}) {
				m.input.Reset()
				m.status = "Flujo descartado · historial conservado"
			}
			return true, nil
		default:
			return true, m.startStage(workflow.State{Task: arg}, workflow.Spec, "", prompt)
		}
	}
	return false, nil
}

func (m *chat) saveFlow(s workflow.State) bool {
	if m.store != nil {
		store, ok := m.store.(interface {
			SaveWorkflow(context.Context, string, string, workflow.State) error
		})
		ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
		defer cancel()
		if !ok || store.SaveWorkflow(ctx, m.scope(), m.saved.ID, s) != nil {
			m.status = "No se pudo guardar el flujo"
			return false
		}
	}
	m.flow = s
	return true
}

func (m *chat) showProgress() {
	if m.flow.Last() == "" {
		return
	}
	m.transcript.WriteString("\n[" + safeTerminal(m.flow.Report()) + "]\n")
	m.updateHistory()
	m.history.GotoBottom()
	switch m.flow.Last() {
	case workflow.Spec:
		m.status = "Especificación lista · /plan para revisar"
		m.openPlan()
	case workflow.Implement:
		m.status = "Implementación finalizada · /plan verify para contrastar criterios"
	case workflow.Verify:
		m.status = "Informe listo · revisá la evidencia"
	}
	if m.flow.Benchmark != "" && (m.flow.Last() == workflow.Direct || m.flow.Last() == workflow.Verify) {
		m.status = "Revisá el resultado · /bench pass o /bench fail"
	}
}

func (m *chat) sizePlan() {
	p := m.planScreen
	p.page.SetWidth(m.width)
	p.page.SetHeight(max(1, m.history.Height()))
	if p.editor != nil {
		p.editor.SetWidth(max(1, m.width-3))
		p.editor.SetHeight(max(1, m.history.Height()))
	}
}

func (m *chat) openPlan() {
	s := m.flow
	p := &planScreen{page: viewport.New()}
	m.planScreen = p
	p.page.SoftWrap = true
	m.sizePlan()
	workspace := "Sin workspace · para implementar, iniciá el plan con /workspace activo"
	if m.workspace != nil {
		workspace = "Workspace · " + m.workspace.Path()
		if m.shellEnabled {
			workspace += " · shell con aprobación individual"
		}
	}
	p.page.SetContent(safeTerminal(workspace + "\nTarea · " + s.Task + "\n\n" + s.Plan + "\n\n" + s.Report()))
	if !s.ValidPlan() {
		p.notice = "E para corregir formato · Objetivo:, Pasos:, Criterios: · 10 KiB"
	}
}

func (m *chat) editPlan() tea.Cmd {
	if m.flow.Last() != workflow.Spec {
		return nil
	}
	p := m.planScreen
	edit := textarea.New()
	edit.ShowLineNumbers = false
	edit.MaxHeight = 0
	edit.CharLimit = max(workflow.MaxPlan, len(m.flow.Plan))
	edit.SetVirtualCursor(false)
	p.editor = &edit
	m.sizePlan()
	edit.SetValue(safeTerminal(m.flow.Plan))
	p.notice = "Incluí Objetivo:, Pasos: y Criterios: en orden"
	return edit.Focus()
}

func (m *chat) updatePlan(msg tea.Msg) tea.Cmd {
	p := m.planScreen
	key := ""
	if k, ok := msg.(tea.KeyPressMsg); ok {
		key = k.String()
	}
	if key == "esc" || key == "ctrl+c" {
		if p.editor != nil {
			m.openPlan()
		} else {
			m.planScreen = nil
		}
		return nil
	}
	var cmd tea.Cmd
	if p.editor != nil {
		if key == "ctrl+s" {
			s := m.flow
			s.Plan = strings.TrimSpace(safeTerminal(p.editor.Value()))
			if !s.ValidPlan() {
				p.notice = "Revisá las tres secciones y el límite de 10 KiB"
				return nil
			}
			s.Revision++
			if !m.saveFlow(s) {
				p.notice = m.status
				return nil
			}
			m.openPlan()
			return nil
		}
		*p.editor, cmd = p.editor.Update(msg)
		return cmd
	}
	switch key {
	case "e":
		return m.editPlan()
	case "ctrl+y":
		if m.flow.Last() != workflow.Spec || !m.flow.ValidPlan() || m.workspace == nil {
			return nil
		}
		m.planScreen = nil
		return m.startStage(m.flow, workflow.Implement, "Plan aprobado", "/plan")
	case "v":
		if m.flow.Last() == workflow.Implement {
			m.planScreen = nil
			return m.startStage(m.flow, workflow.Verify, "", "/plan verify")
		}
	}
	p.page, cmd = p.page.Update(msg)
	return cmd
}

func (m *chat) planView() tea.View {
	p := m.planScreen
	title := fmt.Sprintf("SDD · revisión %d · %s", m.flow.Revision, m.flow.Last())
	body, help := p.page.View(), "Esc volver"
	if p.editor != nil {
		body, help = p.editor.View(), "Ctrl+S guardar · Esc cancelar edición"
	} else if m.flow.Last() == workflow.Spec {
		help = "E editar · Esc volver"
		if m.flow.ValidPlan() && m.workspace != nil {
			help = "Ctrl+Y aprobar e implementar · " + help
		}
	} else if m.flow.Last() == workflow.Implement {
		help = "V verificar · " + help
	}
	v := tea.NewView(ansi.Truncate(title, m.width, "…") + "\n" + body + "\n" + ansi.Truncate(p.notice, m.width, "…") + "\n" + ansi.Truncate(help, m.width, "…"))
	if p.editor != nil {
		if cursor := p.editor.Cursor(); cursor != nil {
			cursor.Position.Y++
			v.Cursor = cursor
		}
	}
	v.AltScreen = true
	return v
}
