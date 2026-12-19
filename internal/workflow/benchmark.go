package workflow

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed testdata/v1/cart.py
var fixture string

func FixtureMatches(data string) bool {
	normalize := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	return normalize(data) == normalize(fixture)
}

var Tasks = map[string]string{
	"analysis": "Explicá el error de total en cart.py. Mostrá el valor actual y el esperado para [(3, 2)]. No cambies archivos.",
	"bugfix":   "Corregí total en cart.py. Para [(3, 2), (5, 3)] debe devolver 21 y para [] debe devolver 0. Conservá la firma.",
	"refactor": "Reescribí total con sum y una expresión generadora sin cambiar su comportamiento actual. Para [(3, 2)] debe seguir devolviendo 5.",
	"feature":  "Agregá units(items) en cart.py sin modificar total. Debe sumar las cantidades y devolver 0 para una lista vacía.",
	"tests":    "Creá test_cart.py con unittest para [] y [(3, 2)]. El segundo caso debe exponer el error de total esperando 6. No cambies cart.py.",
}

func Compare(samples []State) string {
	var b strings.Builder
	for _, mode := range []string{Direct, "SDD"} {
		var n, passed, known int
		var minMS, maxMS, sumMS, tokens int64
		for _, s := range samples {
			if s.Mode() != mode {
				continue
			}
			var ms, usage int64
			complete := true
			for _, t := range s.Steps {
				ms += t.Millis
				if t.Usage == nil {
					complete = false
				} else {
					usage += t.Usage.InputTokens + t.Usage.OutputTokens
				}
			}
			if complete {
				known++
				tokens += usage
			}
			if n == 0 || ms < minMS {
				minMS = ms
			}
			maxMS = max(maxMS, ms)
			sumMS += ms
			n++
			if s.Verdict == "pass" {
				passed++
			}
		}
		if n == 0 {
			fmt.Fprintf(&b, "%s · sin muestras\n", mode)
			continue
		}
		avg := "desconocidos"
		if known > 0 {
			avg = fmt.Sprintf("%d (%d/%d con datos)", tokens/int64(known), known, n)
		}
		fmt.Fprintf(&b, "%s · éxito manual %d/%d · media %d ms [%d–%d] · tokens medios %s\n", mode, passed, n, sumMS/int64(n), minMS, maxMS, avg)
	}
	return b.String()
}
