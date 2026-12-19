package classify

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

//go:embed dataset-v1.json
var dataset []byte

type counts struct{ support, predicted, hits int }

func percent(n, total int) string {
	if total == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(total))
}

// Evaluate runs sequentially. Abstentions count against the expected class.
func Evaluate(ctx context.Context, source agent.TextStreamer) string {
	var cases [][3]string
	if json.Unmarshal(dataset, &cases) != nil || len(cases) == 0 {
		return "Dataset inválido"
	}
	classes := map[string]*counts{}
	for _, c := range cases {
		classes[c[1]] = &counts{}
	}
	var hits, levels, routes, failures int
	for i, c := range cases {
		if ctx.Err() != nil {
			return "Evaluación cancelada"
		}
		r := Predict(ctx, source, c[0])
		if ctx.Err() != nil {
			return "Evaluación cancelada"
		}
		want := Decision{c[1], c[2]}
		classes[want.Class].support++
		if r.Failure != "" {
			failures++
			if i == 0 && r.Failure == "falló la clasificación" {
				return "Evaluación interrumpida en la primera solicitud. Revisá el proveedor."
			}
			continue
		}
		classes[r.Class].predicted++
		if r.Class == want.Class {
			hits++
			classes[r.Class].hits++
		}
		if r.Level == want.Level {
			levels++
		}
		if r.Route() == want.Route() {
			routes++
		}
	}
	var b strings.Builder
	n := len(cases)
	fmt.Fprintf(&b, "H6 v1 · %d casos · clase %s · complejidad %s · ruta %s · fallos %d\n", n, percent(hits, n), percent(levels, n), percent(routes, n), failures)
	for _, name := range []string{"consulta", "analisis", "cambio", "incierta"} {
		s := classes[name]
		fmt.Fprintf(&b, "%s (n=%d) · precisión %s · recall %s\n", name, s.support, percent(s.hits, s.predicted), percent(s.hits, s.support))
	}
	return b.String()
}
