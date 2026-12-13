// Package agent defines the dialogue and turn events shared by the runtime and UI.
package agent

import (
	"encoding/json"
	"errors"
)

type Role string

const (
	User      Role = "user"
	Assistant Role = "assistant"
	Tool      Role = "tool"
	// Developer is reserved for transient, harness-generated request context.
	// ValidateMessages deliberately rejects it in durable conversation history.
	Developer Role = "developer"
)

type Message struct {
	Role   Role
	Text   string
	Calls  []ToolCall
	Result *ToolResult
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

type ToolResult struct {
	CallID string
	Output string
	Failed bool
}

// ValidateMessages checks a complete history before submission to a model.
// A group of assistant calls must receive exactly one result per call before
// the conversation continues.
func ValidateMessages(messages []Message) error {
	calls := make(map[string]bool)
	pending := 0
	for _, message := range messages {
		if pending != 0 && message.Role != Tool {
			return errors.New("faltan resultados de herramientas en el historial")
		}
		switch message.Role {
		case User, Assistant:
			if message.Result != nil || (message.Role == User && len(message.Calls) != 0) ||
				(message.Text == "" && len(message.Calls) == 0) {
				return errors.New("mensaje de conversación inválido")
			}
			for _, call := range message.Calls {
				_, repeated := calls[call.ID]
				if call.ID == "" || call.Name == "" || !json.Valid(call.Arguments) || repeated {
					return errors.New("llamada de herramienta inválida o repetida")
				}
				calls[call.ID] = true
				pending++
			}
		case Tool:
			if message.Result == nil || message.Text != "" || len(message.Calls) != 0 || !calls[message.Result.CallID] {
				return errors.New("resultado de herramienta sin llamada pendiente")
			}
			calls[message.Result.CallID] = false
			pending--
		default:
			return errors.New("rol de conversación no reconocido")
		}
	}
	if pending != 0 {
		return errors.New("faltan resultados de herramientas en el historial")
	}
	return nil
}
