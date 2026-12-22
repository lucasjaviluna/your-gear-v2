// Command mcp-rules is a local demo server for exercising Gear's permissions.
// Its in-memory rules are fictional. It has no network or storage dependency.
package main

import (
	"context"
	"log"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type query struct {
	Topic string `json:"topic"`
}

func rule(_ context.Context, _ *mcp.CallToolRequest, q query) (*mcp.CallToolResult, map[string]any, error) {
	rules := map[string]string{
		"importes": "Guardar importes enteros en centavos y redondear al mostrar.",
		"carrito":  "El total de un carrito vacío es cero.",
	}
	text, found := rules[q.Topic]
	return nil, map[string]any{"found": found, "rule": text}, nil
}

func main() {
	server := mcp.NewServer(&mcp.Implementation{Name: "gear-rules", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "lookup", Description: "Consulta una regla ficticia por topic: importes o carrito."}, rule)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
