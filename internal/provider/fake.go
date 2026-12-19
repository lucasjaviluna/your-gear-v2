package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/workflow"
)

// Fake streams a deterministic response locally.
type Fake struct {
	Delay time.Duration
}

func (f Fake) Stream(ctx context.Context, messages []Message) <-chan Event {
	events := make(chan Event)
	go func() {
		defer close(events)
		if len(messages) == 0 {
			return
		}
		prompt := messages[len(messages)-1].Text
		if messages[0].Role == agent.Developer && strings.HasSuffix(messages[0].Text, workflow.Instructions(workflow.Spec)) {
			select {
			case events <- Event{Text: "Objetivo: " + prompt + "\nPasos:\n1. Revisar el alcance y los riesgos.\n2. Aplicar el cambio mínimo con aprobación.\nCriterios: comprobar la solicitud y revisar el diff. Simulación local sin implementación real."}:
			case <-ctx.Done():
			}
			return
		}
		for _, text := range []string{
			"Recibí tu mensaje: ",
			prompt,
			"\n",
			"Esta respuesta ",
			"proviene del proveedor simulado.",
		} {
			timer := time.NewTimer(f.Delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			select {
			case <-ctx.Done():
				return
			case events <- Event{Text: text}:
			}
		}
	}()
	return events
}

// StreamTools simulates one complete call and its correlated follow-up.
func (f Fake) StreamTools(ctx context.Context, messages []Message, tools []agent.ToolSpec, required bool) <-chan Event {
	if len(tools) == 0 || len(messages) == 0 {
		return f.Stream(ctx, messages)
	}
	last := messages[len(messages)-1]
	name, raw, scripted := "", "", false
	if last.Role == agent.User {
		if command, ok := strings.CutPrefix(last.Text, "tool: "); ok {
			var found bool
			name, raw, found = strings.Cut(command, " ")
			for _, tool := range tools {
				if tool.Name == name && found {
					scripted = true
					break
				}
			}
		}
	}
	if !required && !scripted && last.Result == nil {
		return f.Stream(ctx, messages)
	}
	out := make(chan Event)
	go func() {
		defer close(out)
		var event Event
		if required {
			event.Calls = []agent.ToolCall{{ID: fmt.Sprintf("fake_call_%d", len(messages)), Name: "gear_test", Arguments: json.RawMessage("{}")}}
		} else if scripted {
			event.Calls = []agent.ToolCall{{ID: fmt.Sprintf("fake_call_%d", len(messages)), Name: name, Arguments: json.RawMessage(raw)}}
		} else if result := last.Result; result != nil {
			event.Text = "Resultado: " + result.Output
		} else {
			event.Text = "Diagnóstico sin resultado."
		}
		timer := time.NewTimer(f.Delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		select {
		case <-ctx.Done():
		case out <- event:
		}
	}()
	return out
}
