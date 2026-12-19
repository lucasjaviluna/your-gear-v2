package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/classify"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

type reviewTask struct {
	draft      string
	prompt     string
	cancel     context.CancelFunc
	result     classify.Result
	choice     classify.Decision
	manual     bool
	evaluation bool
}

type classified struct {
	task   *reviewTask
	result classify.Result
	report string
}

func (m *chat) classification(prompt string) (bool, tea.Cmd) {
	draft := prompt
	eval := false
	switch prompt {
	case "/classify on", "/classify off":
		m.autoClassify = prompt == "/classify on"
		m.status = "Clasificación desactivada"
		if m.autoClassify {
			m.status = "Clasificación activa · una consulta extra por tarea"
		}
		m.input.Reset()
		return true, nil
	case "/classify eval":
		m.status = "Evaluar 16 casos (posible costo): /classify eval confirm"
		m.input.Reset()
		return true, nil
	case "/classify eval confirm":
		eval = true
	case "/classify":
		m.status = "Usá /classify TAREA, on, off o eval"
		return true, nil
	default:
		if strings.HasPrefix(prompt, "/classify ") {
			prompt = strings.TrimSpace(strings.TrimPrefix(prompt, "/classify "))
		} else if !m.autoClassify || prompt == "/test-tool" {
			return false, nil
		}
	}
	if m.readOnly || m.resumePending || m.recoveryData != "" {
		m.status = "Clasificación no disponible durante recuperación · /classify off o /new"
		return true, nil
	}
	source := m.source
	if _, ok := source.(provider.Fake); ok {
		source = classify.Simulator{}
	}
	ctx, cancel := context.WithCancel(m.ctx)
	task := &reviewTask{draft: draft, prompt: prompt, cancel: cancel, evaluation: eval}
	m.review = task
	m.input.Reset()
	return true, func() tea.Msg {
		defer cancel()
		if eval {
			return classified{task: task, report: classify.Evaluate(ctx, source)}
		}
		return classified{task: task, result: classify.Predict(ctx, source, prompt)}
	}
}

func (m *chat) receiveClassification(msg classified) {
	if m.review != msg.task {
		return
	}
	if msg.task.evaluation {
		m.review = nil
		m.transcript.WriteString("\n" + msg.report + "\n")
		m.updateHistory()
		m.history.GotoBottom()
		m.status = "Evaluación · " + safeTerminal(m.identity)
		return
	}
	m.review.cancel = nil
	m.review.result = msg.result
	m.review.choice = msg.result.Decision
}

func (m *chat) dismissReview() {
	if t := m.review; t != nil {
		if t.cancel != nil {
			t.cancel()
		}
		m.review = nil
	}
}

func (m *chat) reviewKey(key string) tea.Cmd {
	t := m.review
	if key == "esc" || key == "ctrl+c" {
		m.dismissReview()
		if !t.evaluation {
			m.input.SetValue(t.draft)
		}
		m.status = "Cancelado · podés editar la tarea"
		return nil
	}
	if t.cancel != nil {
		return nil
	}
	switch key {
	case "1", "2", "3":
		t.choice.Class = map[string]string{"1": "consulta", "2": "analisis", "3": "cambio"}[key]
		if t.choice.Level == "" {
			t.choice.Level = "compleja"
		}
		t.manual = true
	case "s", "c":
		t.choice.Level = map[string]string{"s": "simple", "c": "compleja"}[key]
		t.manual = true
	case "ctrl+y":
		route := t.choice.Route()
		if route == classify.Review || (route == classify.Work || route == classify.Read) && m.workspace == nil {
			return nil
		}
		m.review = nil
		m.input.SetValue(t.draft)
		return m.runPrompt(t.prompt, route, t.label(), t.draft)
	}
	return nil
}

func (t *reviewTask) label() string {
	prefix := "Clasificación"
	if t.manual {
		prefix = "Ajuste manual"
	}
	return fmt.Sprintf("%s · %s · %s → %s", prefix, t.choice.Class, t.choice.Level, t.choice.Route())
}

func (m *chat) reviewView() tea.View {
	t := m.review
	lines := []string{"Clasificación · " + safeTerminal(m.identity)}
	if t.evaluation {
		lines = append(lines, "Evaluando 16 casos · Esc cancelar")
	} else if t.cancel != nil {
		lines = append(lines, "Clasificando sin herramientas… · Esc cancelar")
	} else {
		r := t.result
		if r.Failure != "" {
			lines = append(lines, r.Failure+" · elegí la clase manualmente")
		} else {
			lines = append(lines, "Propuesta · "+r.Class+" · "+r.Level)
		}
		if r.Usage != nil {
			lines = append(lines, fmt.Sprintf("Clasificador · %d tokens de entrada / %d de salida", r.Usage.InputTokens, r.Usage.OutputTokens))
		}
		if t.choice.Class != "" {
			lines = append(lines, t.label())
		}
		lines = append(lines, "1 consulta · 2 análisis · 3 cambio", "S simple · C compleja")
		route := t.choice.Route()
		switch {
		case route == classify.Review:
			lines = append(lines, "Elegí una clase o reformulá la tarea")
		case (route == classify.Read || route == classify.Work) && m.workspace == nil:
			lines = append(lines, "Falta /workspace · elegí otra ruta o volvé")
		default:
			if route != classify.Chat && m.workspace != nil {
				lines = append(lines, ansi.Truncate("Workspace · "+safeTerminal(m.workspace.Path()), m.width, "…"))
			}
			if route == classify.Work && m.shellEnabled {
				lines = append(lines, "Shell habilitado · aprobación por operación")
			}
			lines = append(lines, "Ctrl+Y enviar por esta ruta")
		}
		lines = append(lines, "Esc volver a editar")
	}
	// Keep controls above long task text.
	if !t.evaluation {
		preview := strings.Join(strings.Fields(safeTerminal(t.prompt)), " ")
		lines = append(lines, "", ansi.Truncate(preview, m.width*2, "…"))
	}
	view := tea.NewView(lipgloss.NewStyle().Width(m.width).Render(strings.Join(lines, "\n")))
	view.AltScreen = true
	return view
}

func readOnlyTools(registry []agent.RegisteredTool) []agent.RegisteredTool {
	var allowed []agent.RegisteredTool
	for _, tool := range registry {
		switch tool.Spec.Name {
		case "read_file", "search_files", "list_files":
			allowed = append(allowed, tool)
		}
	}
	return allowed
}
