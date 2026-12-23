package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

// ChatAPI adapts the public OpenAI-compatible Chat Completions endpoints.
// The selected profile is the sole source of the model and credential.
type ChatAPI struct {
	base, key, model string
	router           bool
	client           *http.Client
}

func NewGemini(key, model string) *ChatAPI {
	return &ChatAPI{base: "https://generativelanguage.googleapis.com/v1beta/openai", key: key, model: model, client: providerHTTP()}
}

func NewOpenRouter(key, model string) *ChatAPI {
	return &ChatAPI{base: "https://openrouter.ai/api/v1", key: key, model: model, router: true, client: providerHTTP()}
}

func (p *ChatAPI) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, errors.New("solicitud Chat Completions inválida")
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, reader)
	if err != nil {
		return nil, errors.New("solicitud de proveedor inválida")
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("no se pudo conectar al proveedor")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, agent.HTTPFailure(resp.StatusCode, fmt.Sprintf("el proveedor rechazó la solicitud (HTTP %d); revisá credenciales, modelo y cuota", resp.StatusCode))
	}
	return resp, nil
}

func (p *ChatAPI) Models(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := p.request(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&catalog) != nil {
		return nil, errors.New("catálogo de modelos inválido")
	}
	var models []string
	for _, item := range catalog.Data {
		id := item.ID
		if !p.router {
			id = strings.TrimPrefix(id, "models/")
		}
		if id != "" {
			models = append(models, id)
		}
	}
	return models, nil
}

func (p *ChatAPI) Validate(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if p.router {
		// The model catalog alone is public and does not validate a key.
		resp, err := p.request(ctx, http.MethodGet, "/key", nil)
		if err != nil {
			return err
		}
		resp.Body.Close()
	}
	models, err := p.Models(ctx)
	if err != nil {
		return err
	}
	for _, model := range models {
		if model == p.model {
			return nil
		}
	}
	return errors.New("el modelo no aparece en el catálogo del proveedor")
}

func (p *ChatAPI) Stream(ctx context.Context, messages []Message) <-chan Event {
	return p.StreamTools(ctx, messages, nil, false)
}

func (p *ChatAPI) StreamTools(ctx context.Context, messages []Message, tools []agent.ToolSpec, required bool) <-chan Event {
	out := make(chan Event)
	go func() {
		defer close(out)
		requestCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		emit := func(e Event) bool {
			select {
			case out <- e:
				return true
			case <-ctx.Done():
				return false
			}
		}
		body, err := p.payload(messages, tools, required)
		if err == nil {
			var resp *http.Response
			resp, err = p.request(requestCtx, http.MethodPost, "/chat/completions", body)
			if err == nil {
				defer resp.Body.Close()
				err = readChatSSE(resp.Body, len(tools) != 0, required, emit)
			}
		}
		if err != nil {
			if requestCtx.Err() != nil {
				err = requestCtx.Err()
			}
			emit(Event{Err: err})
		}
	}()
	return out
}

func (p *ChatAPI) payload(messages []Message, tools []agent.ToolSpec, required bool) (map[string]any, error) {
	wire := make([]map[string]any, 0, len(messages))
	names := make(map[string]string)
	for _, m := range messages {
		role := string(m.Role)
		if m.Role == agent.Developer {
			role = "system"
		}
		if m.Role == agent.Tool {
			if m.Result == nil || names[m.Result.CallID] == "" {
				return nil, errors.New("resultado de herramienta sin llamada")
			}
			output := m.Result.Output
			if m.Result.Failed {
				output = "ERROR: " + output
			}
			wire = append(wire, map[string]any{"role": "tool", "tool_call_id": m.Result.CallID, "content": output})
			continue
		}
		if m.Role != agent.User && m.Role != agent.Assistant && m.Role != agent.Developer {
			return nil, errors.New("rol de mensaje no compatible")
		}
		item := map[string]any{"role": role, "content": m.Text}
		var calls []map[string]any
		for _, call := range m.Calls {
			if call.ID == "" || call.Name == "" || !objectJSON(call.Arguments) {
				return nil, errors.New("llamada de herramienta inválida")
			}
			names[call.ID] = call.Name
			calls = append(calls, map[string]any{"id": call.ID, "type": "function", "function": map[string]any{"name": call.Name, "arguments": string(call.Arguments)}})
		}
		if len(calls) > 0 {
			item["tool_calls"] = calls
		}
		wire = append(wire, item)
	}
	body := map[string]any{"model": p.model, "stream": true, "messages": wire, "max_tokens": 4096}
	if p.router {
		body["provider"] = map[string]any{"allow_fallbacks": false, "require_parameters": true}
		body["stream_options"] = map[string]any{"include_usage": true}
	}
	if len(tools) > 0 {
		var specs []map[string]any
		for _, tool := range tools {
			specs = append(specs, map[string]any{"type": "function", "function": map[string]any{"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters}})
		}
		body["tools"] = specs
		if required {
			body["tool_choice"] = "required"
		} else {
			body["tool_choice"] = "auto"
		}
	} else if required {
		return nil, errors.New("no hay herramientas para la prueba requerida")
	}
	return body, nil
}

type chatDeltaCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
	Extra json.RawMessage `json:"extra_content"`
}

type chatChunk struct {
	Error   json.RawMessage `json:"error"`
	Choices []struct {
		Index  int    `json:"index"`
		Finish string `json:"finish_reason"`
		Delta  struct {
			Content   string          `json:"content"`
			Calls     []chatDeltaCall `json:"tool_calls"`
			Reasoning json.RawMessage `json:"reasoning_details"`
			Extra     json.RawMessage `json:"extra_content"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		Input   *int64 `json:"prompt_tokens"`
		Output  *int64 `json:"completion_tokens"`
		Details struct {
			Cached *int64 `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
}

func opaqueChatData(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != "[]" && s != "{}" && s != "\"\""
}

func readChatSSE(reader io.Reader, allowed, required bool, emit func(Event) bool) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64<<10), 2<<20)
	var calls []agent.ToolCall
	var usage *Usage
	var text bool
	var finish string
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			if (finish != "stop" && finish != "tool_calls") || (finish == "tool_calls") != (len(calls) > 0) {
				return errors.New("respuesta Chat Completions incompleta")
			}
			ids := make(map[string]bool)
			for _, call := range calls {
				if call.ID == "" || call.Name == "" || ids[call.ID] || !objectJSON(call.Arguments) {
					return errors.New("llamada Chat Completions inválida")
				}
				ids[call.ID] = true
			}
			return finishNative(text, calls, usage, allowed, required, emit)
		}
		var chunk chatChunk
		if json.Unmarshal([]byte(data), &chunk) != nil || opaqueChatData(chunk.Error) {
			return errors.New("evento Chat Completions inválido o error del proveedor")
		}
		if chunk.Usage != nil && chunk.Usage.Input != nil && chunk.Usage.Output != nil && *chunk.Usage.Input >= 0 && *chunk.Usage.Output >= 0 {
			usage = &Usage{InputTokens: *chunk.Usage.Input, OutputTokens: *chunk.Usage.Output}
			if cached := chunk.Usage.Details.Cached; cached != nil && *cached >= 0 && *cached <= usage.InputTokens {
				usage.CachedKnown, usage.CachedTokens = true, *cached
			}
		}
		for _, choice := range chunk.Choices {
			if choice.Index != 0 || finish != "" {
				return errors.New("secuencia Chat Completions no compatible")
			}
			delta := choice.Delta
			if opaqueChatData(delta.Reasoning) || opaqueChatData(delta.Extra) {
				return errors.New("el modelo requiere historial opaco no compatible")
			}
			if delta.Content != "" {
				text = true
				if !emit(Event{Text: delta.Content}) {
					return context.Canceled
				}
			}
			for _, part := range delta.Calls {
				if !allowed || part.Index < 0 || part.Index >= 4 || part.Index > len(calls) || (part.Type != "" && part.Type != "function") || opaqueChatData(part.Extra) {
					return errors.New("llamada Chat Completions no compatible")
				}
				if part.Index == len(calls) {
					calls = append(calls, agent.ToolCall{})
				}
				call := &calls[part.Index]
				call.ID += part.ID
				call.Name += part.Function.Name
				if len(call.Arguments)+len(part.Function.Arguments) > 256<<10 {
					return errors.New("argumentos de herramienta demasiado extensos")
				}
				call.Arguments = append(call.Arguments, part.Function.Arguments...)
			}
			if choice.Finish != "" {
				finish = choice.Finish
			}
		}
	}
	return errors.New("stream Chat Completions terminó sin [DONE]")
}

func (p *ChatAPI) ToolSpike(ctx context.Context, emit func(string)) error {
	return nativeToolSpike(ctx, p, emit)
}
