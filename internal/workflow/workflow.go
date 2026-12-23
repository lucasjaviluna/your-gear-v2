// Package workflow tracks one direct task or an explicitly advanced SDD workflow.
package workflow

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

const (
	Direct    = "directo"
	Spec      = "especificación"
	Implement = "implementación"
	Verify    = "verificación"
	MaxPlan   = 10 << 10
)

type Trace struct {
	Stage                      string
	Millis                     int64
	FirstTextMS                *int64
	Calls, Decisions, Failures int
	Usage                      *agent.Usage
}

type State struct {
	TraceID               string `json:",omitempty"`
	Task, Directory, Plan string
	Revision              int
	Steps                 []Trace
	Benchmark, Verdict    string
}

func (s State) Last() string {
	if len(s.Steps) == 0 {
		return ""
	}
	return s.Steps[len(s.Steps)-1].Stage
}

func (s State) Mode() string {
	if s.Last() == Direct {
		return Direct
	}
	return "SDD"
}

func (s State) ValidPlan() bool {
	if len(s.Plan) > MaxPlan || strings.IndexFunc(s.Plan, func(r rune) bool {
		return unicode.Is(unicode.Cf, r) || (unicode.IsControl(r) && r != '\n' && r != '\t')
	}) >= 0 {
		return false
	}
	body, ok := strings.CutPrefix(strings.TrimSpace(s.Plan), "Objetivo:")
	goal, rest, hasSteps := strings.Cut(body, "Pasos:")
	steps, criteria, hasCriteria := strings.Cut(rest, "Criterios:")
	return ok && hasSteps && hasCriteria && strings.TrimSpace(goal) != "" && strings.TrimSpace(steps) != "" && strings.TrimSpace(criteria) != ""
}

func (s State) Prompt(stage string) string {
	switch stage {
	case Implement:
		return fmt.Sprintf("Implementá la revisión %d aprobada.\n%s", s.Revision, s.Plan)
	case Verify:
		return "Verificá cada criterio de la revisión implementada.\n" + s.Plan
	}
	return s.Task
}

func Instructions(stage string) string {
	switch stage {
	case Spec:
		return "Prepará una especificación editable sin realizar cambios. Usá exactamente estos tres encabezados en orden, sin Markdown ni preámbulo: Objetivo:, Pasos:, Criterios:. Incluí alcance, riesgos, pasos numerados y criterios observables de aceptación. Máximo 2000 caracteres."
	case Implement:
		return "Implementá únicamente el plan aprobado en el último mensaje. Reemplaza todos los borradores. Respetá las aprobaciones individuales. Informá cambios, evidencia y pendientes."
	case Verify:
		return "Solo lectura. Contrastá cada criterio con archivos y resultados observados. Indicá cumplido, fallido o sin evidencia para cada uno. No afirmes haber ejecutado comandos sin evidencia."
	}
	return ""
}

// Run belongs to the recorder until the turn reaches its terminal event.
type Run struct {
	State State
	trace Trace
	start time.Time
}

func Start(s State, stage string) *Run {
	if s.TraceID == "" || stage == Spec || stage == Direct {
		s.TraceID = rand.Text()
	}
	return &Run{State: s, trace: Trace{Stage: stage}, start: time.Now()}
}

func (r *Run) Observe(e agent.Event) {
	switch e.Kind {
	case agent.ModelDelta:
		if r.trace.FirstTextMS == nil {
			ms := time.Since(r.start).Milliseconds()
			r.trace.FirstTextMS = &ms
		}
	case agent.ToolRequested:
		r.trace.Calls++
	case agent.ToolDecision:
		r.trace.Decisions++
	case agent.ToolCompleted:
		if e.Result != nil && e.Result.Failed {
			r.trace.Failures++
		}
	case agent.UsageUpdated:
		r.trace.Usage = e.Usage
	case agent.TurnCompleted:
		r.trace.Millis = time.Since(r.start).Milliseconds()
		r.State.Steps = append(r.State.Steps, r.trace)
		if r.trace.Stage == Spec && len(e.History) > 0 {
			r.State.Plan = e.History[len(e.History)-1].Text
			r.State.Revision = 1
		}
	}
}

func (s State) Report() string {
	var b strings.Builder
	b.WriteString(s.Mode())
	if s.Benchmark != "" {
		b.WriteString(" · " + s.Benchmark)
	}
	if s.Verdict != "" {
		b.WriteString(" · " + s.Verdict)
	}
	b.WriteByte('\n')
	var total int64
	for _, t := range s.Steps {
		total += t.Millis
		usage, first := "desconocidos", "—"
		if t.FirstTextMS != nil {
			first = fmt.Sprintf("%d ms", *t.FirstTextMS)
		}
		if u := t.Usage; u != nil {
			usage = fmt.Sprintf("%d entrada / %d salida", u.InputTokens, u.OutputTokens)
			if u.CachedKnown {
				usage += fmt.Sprintf(" / %d caché", u.CachedTokens)
			}
		}
		fmt.Fprintf(&b, "%s · %d ms · primer texto %s · %d herramientas · %d decisiones · %d errores de herramienta · tokens %s\n", t.Stage, t.Millis, first, t.Calls, t.Decisions, t.Failures, usage)
	}
	fmt.Fprintf(&b, "Total de turnos %d ms", total)
	return b.String()
}
