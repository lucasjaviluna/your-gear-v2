// Command classify-eval reports the offline baseline for the versioned dataset.
package main

import (
	"context"
	"fmt"

	"github.com/lucasjaviluna/your-gear-v2/internal/classify"
)

func main() {
	fmt.Println("Simulador local")
	fmt.Print(classify.Evaluate(context.Background(), classify.Simulator{}))
}
