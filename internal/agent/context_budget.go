package agent

import (
	"encoding/json"
	"fmt"
)

// checkContextBytes bounds the local request representation. It is independent
// of the provider's tokenizer and reported token usage.
func checkContextBytes(messages []Message, tools []ToolSpec, limit int) error {
	if limit == 0 {
		return nil
	}
	payload, err := json.Marshal(struct {
		Messages []Message
		Tools    []ToolSpec
	}{messages, tools})
	if err != nil {
		return fmt.Errorf("no se pudo medir el contexto: %w", err)
	}
	if len(payload) > limit {
		return fmt.Errorf("el contexto ocupa %d bytes y supera el límite local de %d bytes. Acortá la solicitud o iniciá otra sesión", len(payload), limit)
	}
	return nil
}
