package classify

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

type classifierStream func(context.Context, []agent.Message) <-chan agent.TextEvent

func (f classifierStream) Stream(ctx context.Context, messages []agent.Message) <-chan agent.TextEvent {
	return f(ctx, messages)
}

func reply(events ...agent.TextEvent) classifierStream {
	return func(context.Context, []agent.Message) <-chan agent.TextEvent {
		out := make(chan agent.TextEvent, len(events))
		for _, event := range events {
			out <- event
		}
		close(out)
		return out
	}
}

func TestPredictRoutesFragmentedResponse(t *testing.T) {
	for _, tc := range []struct{ class, level, route string }{
		{"consulta", "compleja", Chat},
		{"analisis", "simple", Read},
		{"cambio", "simple", Work},
		{"cambio", "compleja", Plan},
		{"incierta", "simple", Review},
	} {
		source := reply(
			agent.TextEvent{Text: "[\"" + tc.class + "\","},
			agent.TextEvent{Text: "\"" + tc.level + "\"]"},
			agent.TextEvent{Usage: &agent.Usage{InputTokens: 12}},
		)
		got := Predict(t.Context(), source, "tarea")
		if got.Failure != "" || got.Class != tc.class || got.Level != tc.level || got.Route() != tc.route || got.Usage == nil || got.Usage.InputTokens != 12 {
			t.Errorf("%+v: got %+v", tc, got)
		}
	}
}

func TestPredictRejectsUnsafeResponses(t *testing.T) {
	valid := agent.TextEvent{Text: "[\"cambio\",\"simple\"]"}
	for name, source := range map[string]classifierStream{
		"empty":       reply(),
		"trailing":    reply(valid, agent.TextEvent{Text: " extra"}),
		"extra field": reply(agent.TextEvent{Text: "[\"cambio\",\"simple\",\"shell\"]"}),
		"class":       reply(agent.TextEvent{Text: "[\"shell\",\"simple\"]"}),
		"level":       reply(agent.TextEvent{Text: "[\"cambio\",\"alta\"]"}),
		"limit":       reply(valid, agent.TextEvent{Text: strings.Repeat(" ", 500)}),
		"tool":        reply(valid, agent.TextEvent{Calls: []agent.ToolCall{{Name: "write_file"}}}),
		"provider":    reply(valid, agent.TextEvent{Err: errors.New("offline")}),
	} {
		got := Predict(t.Context(), source, "tarea")
		if got.Failure == "" || got.Route() != Review {
			t.Errorf("%s: unexpected executable decision %+v", name, got)
		}
	}
}

func TestPredictGuardsAndCancellation(t *testing.T) {
	unused := classifierStream(func(context.Context, []agent.Message) <-chan agent.TextEvent {
		t.Fatal("invalid input reached the provider")
		return nil
	})
	for _, prompt := range []string{" ", strings.Repeat("á", 8193)} {
		if got := Predict(t.Context(), unused, prompt); got.Failure == "" || got.Route() != Review {
			t.Fatalf("invalid input: %+v", got)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	source := classifierStream(func(ctx context.Context, messages []agent.Message) <-chan agent.TextEvent {
		if len(messages) != 2 || messages[0].Role != agent.Developer || messages[1].Role != agent.User || messages[1].Text != "hola" {
			t.Fatalf("unexpected classifier context: %+v", messages)
		}
		cancel()
		return reply(agent.TextEvent{Text: "[\"cambio\",\"simple\"]"})(ctx, messages)
	})
	if got := Predict(ctx, source, "hola"); got.Failure == "" || got.Route() != Review {
		t.Fatalf("cancelled request accepted a late response: %+v", got)
	}
}

func TestEvaluateV1(t *testing.T) {
	report := Evaluate(t.Context(), Simulator{})
	for _, want := range []string{
		"16 casos · clase 93.8% · complejidad 93.8% · ruta 93.8% · fallos 0",
		"analisis (n=4) · precisión 100.0% · recall 75.0%",
		"incierta (n=4) · precisión 80.0% · recall 100.0%",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %q in %s", want, report)
		}
	}
}
