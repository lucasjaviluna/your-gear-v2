package telemetry

import (
	"fmt"
	"strings"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

// Summary counts completed measurements. Unknown usage is never replaced by
// zero in a total. A child breakdown is already included in its parent.
type Summary struct {
	Turns       int   `json:"turns"`
	Completed   int   `json:"completed"`
	Failed      int   `json:"failed"`
	Cancelled   int   `json:"cancelled"`
	Interrupted int   `json:"interrupted"`
	Measured    int   `json:"timed_turns"`
	MS          int64 `json:"measured_ms"`
	ApprovalsMS int64 `json:"approval_wait_ms"`
	Requests    int   `json:"observed_requests"`
	Calls       int   `json:"tools"`
	ToolErrors  int   `json:"tool_errors"`
	Denied      int   `json:"denied"`
	Known       int   `json:"turns_with_usage"`
	Input       int64 `json:"known_input_tokens"`
	Output      int64 `json:"known_output_tokens"`
	Cached      int64 `json:"known_cached_tokens"`
	CacheKnown  int   `json:"turns_with_cache"`
}

type Turn struct {
	ID     string `json:"turn_ref"`
	Status string `json:"status"`
	Header
	Duration *int64       `json:"duration_ms"`
	First    *int64       `json:"first_text_ms"`
	Wait     int64        `json:"approval_wait_ms"`
	Requests int          `json:"observed_requests"`
	Calls    int          `json:"tools"`
	Errors   int          `json:"tool_errors"`
	Denied   int          `json:"denied"`
	Usage    *agent.Usage `json:"usage"`
	Events   []Event      `json:"events"`
}

type Report struct {
	Version    int                `json:"version"`
	Truncated  bool               `json:"truncated"`
	Unmeasured int                `json:"without_telemetry"`
	Tasks      map[string]Summary `json:"tasks"`
	Summary    Summary            `json:"summary"`
	Turns      []Turn             `json:"turns"`
}

func NewTurn(id, status string) Turn {
	switch status {
	case "completed", "interrupted", "running":
	case string(agent.TurnCancelled):
		status = "cancelled"
	case string(agent.TurnFailed):
		status = "failed"
	default:
		status = "unknown"
	}
	return Turn{ID: Ref(id), Status: status}
}

func (r *Report) Add(t Turn) {
	if len(t.Events) == 0 || t.Events[0].Start == nil {
		r.Unmeasured++
		return
	}
	t.Header = *t.Events[0].Start
	var waiting *int64
	var request, tool *Event
	children := map[agent.TurnID]int64{}
	for i := range t.Events {
		e := &t.Events[i]
		switch e.Kind {
		case agent.ModelRequested:
			t.Requests++
			request = e
		case agent.ModelCompleted:
			if request != nil {
				ms := e.MS - request.MS
				e.Duration = &ms
				request = nil
			}
		case agent.ModelDelta:
			t.First = &e.MS
		case agent.ToolRequested:
			t.Calls++
			tool = e
		case agent.ToolApproval:
			waiting = &e.MS
		case agent.ToolDecision:
			if e.Outcome == "denied" {
				t.Denied++
			}
			if waiting != nil {
				t.Wait += e.MS - *waiting
				waiting = nil
			}
		case agent.ToolCompleted:
			if tool != nil {
				ms := e.MS - tool.MS
				e.Duration = &ms
				e.Tool = tool.Tool
				tool = nil
			}
			if e.Outcome == "error" {
				t.Errors++
			}
		case agent.UsageUpdated:
			t.Usage = usage(e.Usage)
		case agent.SubagentStarted:
			if e.Child != nil {
				children[e.Child.ID] = e.MS
			}
		case agent.SubagentCompleted, agent.SubagentFailed:
			if e.Child != nil {
				if started, ok := children[e.Child.ID]; ok {
					ms := e.MS - started
					e.Duration = &ms
				}
				t.Requests += e.Child.Requests
				t.Calls += e.Child.Calls
				t.Errors += e.Child.Failures
			}
		case agent.TurnCompleted, agent.TurnFailed, agent.TurnCancelled:
			t.Duration = &e.MS
			if waiting != nil {
				t.Wait += e.MS - *waiting
			}
		}
	}
	if t.Status != "completed" {
		t.Usage = nil
	}
	if r.Tasks == nil {
		r.Tasks = make(map[string]Summary)
	}
	group := r.Tasks[t.Task]
	group.add(t)
	r.Tasks[t.Task] = group
	r.Summary.add(t)
	r.Turns = append(r.Turns, t)
}

func (s *Summary) add(t Turn) {
	s.Turns++
	switch t.Status {
	case "completed":
		s.Completed++
	case "failed":
		s.Failed++
	case "cancelled":
		s.Cancelled++
	case "interrupted":
		s.Interrupted++
	}
	if t.Duration != nil {
		s.Measured++
		s.MS += *t.Duration
	}
	s.ApprovalsMS += t.Wait
	s.Requests += t.Requests
	s.Calls += t.Calls
	s.ToolErrors += t.Errors
	s.Denied += t.Denied
	if c := t.Classification; c != nil {
		s.Requests++
		s.MS += c.MS
		if c.Usage == nil {
			return
		}
	}
	if t.Usage == nil {
		return
	}
	s.Known++
	s.Input += t.Usage.InputTokens
	s.Output += t.Usage.OutputTokens
	cached, known := t.Usage.CachedTokens, t.Usage.CachedKnown
	if c := t.Classification; c != nil {
		s.Input += c.Usage.InputTokens
		s.Output += c.Usage.OutputTokens
		known = known && c.Usage.CachedKnown
		cached += c.Usage.CachedTokens
	}
	if known {
		s.CacheKnown++
		s.Cached += cached
	}
}

func timing(ms *int64) string {
	if ms == nil {
		return "—"
	}
	return fmt.Sprintf("%d ms", *ms)
}
func tokens(u *agent.Usage) string {
	if u == nil {
		return "tokens desconocidos"
	}
	text := fmt.Sprintf("tokens %d entrada / %d salida", u.InputTokens, u.OutputTokens)
	if u.CachedKnown {
		text += fmt.Sprintf(" / %d caché", u.CachedTokens)
	}
	return text
}

func (s Summary) render(b *strings.Builder) {
	fmt.Fprintf(b, "%d turnos · %d completos · %d fallidos · %d cancelados · %d interrumpidos\n", s.Turns, s.Completed, s.Failed, s.Cancelled, s.Interrupted)
	fmt.Fprintf(b, "%d ms medidos · %d ms esperando aprobación · %d consultas observadas · %d herramientas · %d errores · %d rechazos\n", s.MS, s.ApprovalsMS, s.Requests, s.Calls, s.ToolErrors, s.Denied)
	if s.Known == 0 {
		b.WriteString("Tokens desconocidos\n")
		return
	}
	fmt.Fprintf(b, "Tokens informados (%d/%d turnos) · %d entrada / %d salida", s.Known, s.Turns, s.Input, s.Output)
	if s.CacheKnown > 0 {
		fmt.Fprintf(b, " · %d caché (%d turnos)", s.Cached, s.CacheKnown)
	}
	b.WriteByte('\n')
}

func (r Report) Overview() string {
	var b strings.Builder
	b.WriteString("Métricas locales · sesión actual\n")
	fmt.Fprintf(&b, "%d tareas · ", len(r.Tasks))
	r.Summary.render(&b)
	if r.Truncated {
		b.WriteString("Solo se muestran los últimos 100 turnos. Las tareas pueden estar incompletas.\n")
	}
	if r.Unmeasured > 0 {
		fmt.Fprintf(&b, "%d turnos sin telemetría excluidos.\n", r.Unmeasured)
	}
	for i, t := range r.Turns {
		if i == 10 {
			b.WriteString("Se listan los 10 turnos más recientes.\n")
			break
		}
		fmt.Fprintf(&b, "Tarea %s · %s · %s · %s · %s · %s\n", t.Task, t.Stage, t.Status, timing(t.Duration), tokens(t.Usage), t.Provider+"/"+t.Model)
	}
	b.WriteString("/metrics trace [tarea] · /metrics export")
	return b.String()
}

func (r Report) Trace(task string) string {
	if task == "" && len(r.Turns) > 0 {
		task = r.Turns[0].Task
	}
	var b strings.Builder
	totals := r.Tasks[task]
	for i := len(r.Turns) - 1; i >= 0; i-- {
		t := r.Turns[i]
		if t.Task != task {
			continue
		}
		fmt.Fprintf(&b, "\n%s · %s · turno %s · %s/%s\n%s · primer texto %s · %s\n", t.Stage, t.Status, t.ID, t.Provider, t.Model, timing(t.Duration), timing(t.First), tokens(t.Usage))
		if c := t.Classification; c != nil {
			fmt.Fprintf(&b, "Clasificación · %d ms · %s · ajuste manual %t · fallo %t\n", c.MS, tokens(c.Usage), c.Manual, c.Failed)
		}
		if t.Revision > 0 {
			fmt.Fprintf(&b, "Revisión %d\n", t.Revision)
		}
		if t.Benchmark {
			b.WriteString("Benchmark\n")
		}
		for _, e := range t.Events {
			fmt.Fprintf(&b, "+%d ms  %s", e.MS, e.Kind)
			if e.Tool != "" {
				fmt.Fprintf(&b, " %s", e.Tool)
			}
			if e.Outcome != "" {
				fmt.Fprintf(&b, " %s", e.Outcome)
			}
			if e.Duration != nil {
				fmt.Fprintf(&b, " · %s", timing(e.Duration))
			}
			if e.Kind == agent.ModelCompleted {
				fmt.Fprintf(&b, " · %s", tokens(e.Usage))
			}
			if child := e.Child; child != nil {
				fmt.Fprintf(&b, " %s #%d", child.Role, child.ID)
				if e.Kind != agent.SubagentStarted {
					fmt.Fprintf(&b, " · primer texto %s · %d consultas · %d herramientas · %s", timing(child.FirstTextMS), child.Requests, child.Calls, tokens(e.Usage))
				}
			}
			b.WriteByte('\n')
		}
	}
	if totals.Turns == 0 {
		return "Sin trazas para esa tarea en la sesión actual."
	}
	var head strings.Builder
	fmt.Fprintf(&head, "Tarea %s · etapas registradas\n", task)
	if r.Truncated {
		head.WriteString("Ventana parcial de 100 turnos.\n")
	}
	totals.render(&head)
	return head.String() + b.String()
}
