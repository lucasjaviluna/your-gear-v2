package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
)

func (m *chat) benchmark(arg string) tea.Cmd {
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	mode, id, _ := strings.Cut(arg, " ")
	task := workflow.Tasks[id]
	switch {
	case arg == "pass" || arg == "fail":
		s := m.flow
		if s.Benchmark == "" || (s.Last() != workflow.Direct && s.Last() != workflow.Verify) {
			m.status = "Completá una tarea de benchmark antes de evaluarla"
			return nil
		}
		s.Verdict = arg
		if m.saveFlow(s) {
			m.input.Reset()
			m.status = "Resultado guardado · /bench report " + strings.TrimPrefix(s.Benchmark, "v1/")
		}
		return nil
	case mode == "report" && task != "":
		store, ok := m.store.(interface {
			Samples(context.Context, string, string) ([]workflow.State, error)
		})
		if !ok {
			m.status = "Se requiere SQLite para comparar"
			return nil
		}
		samples, err := store.Samples(ctx, m.scope(), "v1/"+id)
		if err != nil {
			m.status = "No se pudieron consultar las muestras"
			return nil
		}
		m.transcript.WriteString("\nBenchmark v1 · " + id + " · " + safeTerminal(m.identity) + "\n" + workflow.Compare(samples))
	case (mode == "direct" || mode == "sdd") && task != "":
		if m.workspace == nil || m.saved.ID != "" || len(m.messages) > 0 || m.shellEnabled || m.store == nil {
			m.status = "Usá /new y /workspace con una copia limpia de v1, sin shell"
			return nil
		}
		list, err := m.workspace.List(ctx, ".")
		if err != nil || strings.TrimSpace(list) != `file "cart.py"` {
			m.status = "El workspace debe contener únicamente cart.py de v1"
			return nil
		}
		data, err := m.workspace.Read(ctx, "cart.py")
		if err != nil || !workflow.FixtureMatches(data) {
			m.status = "Restaurá cart.py de v1"
			return nil
		}
		stage := workflow.Direct
		if mode == "sdd" {
			stage = workflow.Spec
		}
		return m.startStage(workflow.State{Task: task, Benchmark: "v1/" + id}, stage, "Benchmark v1 · "+id, "/bench "+arg)
	default:
		m.transcript.WriteString("\n/bench direct|sdd|report CASO · analysis, bugfix, refactor, feature, tests\nUsá una copia de internal/workflow/testdata/v1 en una sesión nueva. Cada ejecución usa el modelo activo. Calificá con /bench pass o /bench fail.\n")
	}
	m.input.Reset()
	m.updateHistory()
	m.history.GotoBottom()
	m.status = "Benchmark v1"
	return nil
}
