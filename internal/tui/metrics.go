package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
	"github.com/lucasjaviluna/your-gear-v2/internal/telemetry"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
)

func (m *chat) observeTurn(journal session.TurnJournal, stage string, run *workflow.Run) {
	j, ok := journal.(interface{ Observe(telemetry.Metadata) })
	if !ok {
		return
	}
	if m.recoveryData != "" {
		stage = "recovery"
	}
	name, model := provider.ModelIdentity(m.source)
	meta := telemetry.Metadata{Provider: name, Model: model, Stage: stage}
	if run != nil {
		meta.Task = run.State.TraceID
		meta.Revision = run.State.Revision
		meta.Benchmark = run.State.Benchmark != ""
	}
	if r := m.review; r != nil {
		meta.Classification = &telemetry.Classification{MS: r.ms, Manual: r.manual, Failed: r.result.Failure != "", Usage: r.result.Usage}
	}
	j.Observe(meta)
}

func (m *chat) metricsCommand(arg string) {
	m.input.Reset()
	const help = "Usá /metrics, /metrics trace [tarea] o /metrics export"
	op, param, _ := strings.Cut(arg, " ")
	if arg != "" && arg != "export" && arg != "export confirm" && op != "trace" {
		m.status = help
		return
	}
	s, ok := m.store.(interface {
		Metrics(context.Context, string, string) (telemetry.Report, error)
	})
	if !ok || m.saved.ID == "" {
		m.status = "Abrí una sesión con turnos registrados para consultar métricas"
		return
	}
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	report, err := s.Metrics(ctx, m.scope(), m.saved.ID)
	if err != nil {
		m.status = "No se pudieron leer las métricas de la sesión"
		return
	}
	m.status = "Métricas locales · /metrics trace · /metrics export"
	switch op {
	case "":
		_, model := provider.ModelIdentity(m.source)
		m.localNotice("Modelo activo · " + model + "\n" + report.Overview())
	case "trace":
		m.localNotice(report.Trace(strings.TrimSpace(param)))
	case "export":
		if len(report.Turns) == 0 {
			m.status = "Sin métricas para exportar"
			return
		}
		if param == "" {
			m.localNotice(fmt.Sprintf("Exportación JSON local · %d turnos medidos de esta sesión. Incluye eventos, tiempos, uso y referencias de modelo. Se excluyen textos, archivos, cuentas y rutas. Para crear el archivo usá /metrics export confirm.", len(report.Turns)))
			return
		}
		path, err := report.Export()
		if err != nil {
			m.status = "No se pudo exportar el informe local"
			return
		}
		m.status = "Métricas exportadas"
		m.localNotice("Informe JSON local · " + path)
	}
}
