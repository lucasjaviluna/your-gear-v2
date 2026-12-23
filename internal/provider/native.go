package provider

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
)

// MessagesAPI implements the native Anthropic Messages and local Ollama Chat
// protocols. Neither transport executes tools or reads environment credentials.
type MessagesAPI struct {
	base, key, model string
	ollama           bool
	client           *http.Client
}

func NewAnthropic(key, model string) *MessagesAPI {
	return &MessagesAPI{base: "https://api.anthropic.com", key: key, model: model, client: providerHTTP()}
}

func NewOllama(model string) *MessagesAPI {
	return &MessagesAPI{base: "http://127.0.0.1:11434", model: model, ollama: true, client: providerHTTP()}
}

func providerHTTP() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func (p *MessagesAPI) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, errors.New("no se pudo codificar la solicitud del proveedor")
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, reader)
	if err != nil {
		return nil, errors.New("solicitud de proveedor inválida")
	}
	req.Header.Set("Content-Type", "application/json")
	if !p.ollama {
		req.Header.Set("x-api-key", p.key)
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("no se pudo conectar al proveedor; verificá el servicio y la red")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, agent.HTTPFailure(resp.StatusCode, fmt.Sprintf("el proveedor rechazó la solicitud (HTTP %d); revisá acceso, modelo o límites", resp.StatusCode))
	}
	return resp, nil
}

func (p *MessagesAPI) Validate(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if !p.ollama {
		resp, err := p.request(ctx, http.MethodGet, "/v1/models/"+url.PathEscape(p.model), nil)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var model struct {
			ID string `json:"id"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&model) != nil || model.ID == "" {
			return errors.New("respuesta de modelo inválida")
		}
		return nil
	}
	resp, err := p.request(ctx, http.MethodPost, "/api/show", map[string]any{"model": p.model})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var model map[string]any
	if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&model) != nil || len(model) == 0 {
		return errors.New("respuesta de modelo local inválida")
	}
	return nil
}

func (p *MessagesAPI) Models(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	path := "/v1/models?limit=100"
	if p.ollama {
		path = "/api/tags"
	}
	var models []string
	for range 20 {
		resp, err := p.request(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&page)
		resp.Body.Close()
		if err != nil {
			return nil, errors.New("catálogo de modelos inválido")
		}
		for _, model := range page.Data {
			models = append(models, model.ID)
		}
		for _, model := range page.Models {
			models = append(models, model.Name)
		}
		if p.ollama || !page.HasMore {
			return models, nil
		}
		if page.LastID == "" {
			break
		}
		path = "/v1/models?limit=100&after_id=" + url.QueryEscape(page.LastID)
	}
	return nil, errors.New("catálogo incompleto; límite de páginas alcanzado")
}

func (p *MessagesAPI) Stream(ctx context.Context, messages []Message) <-chan Event {
	return p.StreamTools(ctx, messages, nil, false)
}

func (p *MessagesAPI) StreamTools(ctx context.Context, messages []Message, tools []agent.ToolSpec, required bool) <-chan Event {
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
			path := "/v1/messages"
			if p.ollama {
				path = "/api/chat"
			}
			var resp *http.Response
			resp, err = p.request(requestCtx, http.MethodPost, path, body)
			if err == nil {
				defer resp.Body.Close()
				if p.ollama {
					err = readOllama(resp.Body, len(tools) != 0, required, emit)
				} else {
					err = readAnthropic(resp.Body, len(tools) != 0, required, emit)
				}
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

func (p *MessagesAPI) payload(messages []Message, tools []agent.ToolSpec, required bool) (map[string]any, error) {
	body := map[string]any{"model": p.model, "stream": true}
	wire := make([]map[string]any, 0, len(messages))
	names := make(map[string]string)
	var system []string
	for _, m := range messages {
		if m.Role == agent.Developer {
			system = append(system, m.Text)
			continue
		}
		if m.Role == agent.Tool {
			if m.Result == nil || names[m.Result.CallID] == "" {
				return nil, errors.New("resultado de herramienta sin llamada")
			}
			if p.ollama {
				output := m.Result.Output
				if m.Result.Failed {
					output = "ERROR: " + output
				}
				wire = append(wire, map[string]any{"role": "tool", "tool_name": names[m.Result.CallID], "content": output})
			} else {
				block := map[string]any{"type": "tool_result", "tool_use_id": m.Result.CallID, "content": m.Result.Output, "is_error": m.Result.Failed}
				if len(wire) > 0 && wire[len(wire)-1]["role"] == "user" {
					last := wire[len(wire)-1]
					last["content"] = append(last["content"].([]map[string]any), block)
				} else {
					wire = append(wire, map[string]any{"role": "user", "content": []map[string]any{block}})
				}
			}
			continue
		}
		if m.Role != agent.User && m.Role != agent.Assistant {
			return nil, errors.New("rol de mensaje no compatible")
		}
		blocks := make([]map[string]any, 0, len(m.Calls)+1)
		if !p.ollama && m.Text != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": m.Text})
		}
		for _, call := range m.Calls {
			if !objectJSON(call.Arguments) {
				return nil, errors.New("argumentos de herramienta inválidos")
			}
			names[call.ID] = call.Name
			if p.ollama {
				blocks = append(blocks, map[string]any{"function": map[string]any{"name": call.Name, "arguments": call.Arguments}})
			} else {
				blocks = append(blocks, map[string]any{"type": "tool_use", "id": call.ID, "name": call.Name, "input": call.Arguments})
			}
		}
		item := map[string]any{"role": string(m.Role), "content": blocks}
		if p.ollama {
			item["content"] = m.Text
			if len(blocks) > 0 {
				item["tool_calls"] = blocks
			}
		}
		wire = append(wire, item)
	}
	if p.ollama {
		if len(system) > 0 {
			wire = append([]map[string]any{{"role": "system", "content": strings.Join(system, "\n\n")}}, wire...)
		}
		body["options"] = map[string]any{"num_predict": 4096}
		body["think"] = false
	} else {
		body["max_tokens"] = 4096
		if len(system) > 0 {
			body["system"] = strings.Join(system, "\n\n")
		}
	}
	body["messages"] = wire
	if len(tools) > 0 {
		var specs []map[string]any
		for _, tool := range tools {
			spec := map[string]any{"name": tool.Name, "description": tool.Description}
			if p.ollama {
				spec["parameters"] = tool.Parameters
				spec = map[string]any{"type": "function", "function": spec}
			} else {
				spec["input_schema"] = tool.Parameters
			}
			specs = append(specs, spec)
		}
		body["tools"] = specs
		if !p.ollama {
			choice := "auto"
			if required {
				choice = "any"
			}
			body["tool_choice"] = map[string]any{"type": choice, "disable_parallel_tool_use": true}
		}
	}
	return body, nil
}

func objectJSON(raw json.RawMessage) bool {
	var object map[string]json.RawMessage
	return json.Unmarshal(raw, &object) == nil && object != nil
}

func finishNative(text bool, calls []agent.ToolCall, usage *Usage, allowed, required bool, emit func(Event) bool) error {
	if len(calls) > 0 && !allowed {
		return errors.New("el modelo solicitó herramientas no habilitadas")
	}
	if len(calls) == 0 && (required || !text) {
		return errors.New("el modelo no devolvió la respuesta o herramienta requerida")
	}
	if usage != nil && !emit(Event{Usage: usage}) {
		return context.Canceled
	}
	if len(calls) > 0 && !emit(Event{Calls: calls}) {
		return context.Canceled
	}
	return nil
}

type nativeUsage struct {
	Input    *int64 `json:"input_tokens"`
	Output   *int64 `json:"output_tokens"`
	Read     *int64 `json:"cache_read_input_tokens"`
	Creation *int64 `json:"cache_creation_input_tokens"`
}

func (u nativeUsage) report() *Usage {
	if u.Input == nil || u.Output == nil || *u.Input < 0 || *u.Output < 0 {
		return nil
	}
	report := &Usage{InputTokens: *u.Input, OutputTokens: *u.Output}
	if u.Read != nil && *u.Read >= 0 {
		report.CachedKnown, report.CachedTokens = true, *u.Read
		report.InputTokens += *u.Read
	}
	if u.Creation != nil && *u.Creation >= 0 {
		report.InputTokens += *u.Creation
	}
	return report
}

func readAnthropic(reader io.Reader, allowed, required bool, emit func(Event) bool) error {
	type block struct {
		call    agent.ToolCall
		partial string
		kind    string
	}
	var active *block
	var activeIndex, nextIndex int
	var calls []agent.ToolCall
	var usage nativeUsage
	var text, started bool
	var reason string
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var e struct {
			Type    string `json:"type"`
			Index   int    `json:"index"`
			Message struct {
				Usage nativeUsage `json:"usage"`
			} `json:"message"`
			Content struct {
				Type  string          `json:"type"`
				ID    string          `json:"id"`
				Name  string          `json:"name"`
				Text  string          `json:"text"`
				Input json.RawMessage `json:"input"`
			} `json:"content_block"`
			Delta struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Partial string `json:"partial_json"`
				Reason  string `json:"stop_reason"`
			} `json:"delta"`
			Usage nativeUsage `json:"usage"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &e) != nil {
			return errors.New("evento Anthropic inválido")
		}
		switch e.Type {
		case "message_start":
			if started {
				return errors.New("inicio de mensaje Anthropic repetido")
			}
			started, usage = true, e.Message.Usage
		case "content_block_start":
			if !started || active != nil || e.Index != nextIndex {
				return errors.New("bloque Anthropic fuera de secuencia")
			}
			active = &block{kind: e.Content.Type}
			activeIndex = e.Index
			nextIndex++
			switch active.kind {
			case "text":
				if e.Content.Text != "" {
					text = true
					if !emit(Event{Text: e.Content.Text}) {
						return context.Canceled
					}
				}
			case "tool_use":
				active.call = agent.ToolCall{ID: e.Content.ID, Name: e.Content.Name, Arguments: e.Content.Input}
			default:
				return errors.New("bloque Anthropic no compatible; elegí un modelo sin razonamiento obligatorio")
			}
		case "content_block_delta":
			if active == nil || activeIndex != e.Index {
				return errors.New("delta Anthropic sin bloque")
			}
			switch {
			case active.kind == "text" && e.Delta.Type == "text_delta":
				if e.Delta.Text != "" {
					text = true
					if !emit(Event{Text: e.Delta.Text}) {
						return context.Canceled
					}
				}
			case active.kind == "tool_use" && e.Delta.Type == "input_json_delta":
				active.partial += e.Delta.Partial
				if len(active.partial) > 64<<10 {
					return errors.New("argumentos de herramienta demasiado grandes")
				}
			default:
				return errors.New("delta Anthropic no compatible")
			}
		case "content_block_stop":
			if active == nil || activeIndex != e.Index {
				return errors.New("fin de bloque Anthropic inesperado")
			}
			if active.kind == "tool_use" {
				if active.partial != "" {
					active.call.Arguments = json.RawMessage(active.partial)
				}
				if active.call.ID == "" || active.call.Name == "" || !objectJSON(active.call.Arguments) || len(calls) >= 64 {
					return errors.New("llamada Anthropic inválida")
				}
				calls = append(calls, active.call)
			}
			active = nil
		case "message_delta":
			reason = e.Delta.Reason
			if e.Usage.Output != nil {
				usage.Output = e.Usage.Output
			}
			if e.Usage.Input != nil {
				usage.Input = e.Usage.Input
			}
			if e.Usage.Read != nil {
				usage.Read = e.Usage.Read
			}
			if e.Usage.Creation != nil {
				usage.Creation = e.Usage.Creation
			}
		case "message_stop":
			if !started || active != nil || (reason != "end_turn" && reason != "tool_use" && reason != "stop_sequence") || (reason == "tool_use") != (len(calls) > 0) {
				return errors.New("respuesta Anthropic incompleta o no compatible")
			}
			return finishNative(text, calls, usage.report(), allowed, required, emit)
		case "error":
			return errors.New("Anthropic devolvió un error durante el streaming")
		}
	}
	return errors.New("stream Anthropic terminó sin message_stop")
}

func readOllama(reader io.Reader, allowed, required bool, emit func(Event) bool) error {
	var text bool
	var calls []agent.ToolCall
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		var e struct {
			Error   string `json:"error"`
			Done    bool   `json:"done"`
			Reason  string `json:"done_reason"`
			Input   *int64 `json:"prompt_eval_count"`
			Output  *int64 `json:"eval_count"`
			Message struct {
				Content  string `json:"content"`
				Thinking string `json:"thinking"`
				Calls    []struct {
					Function struct {
						Name      string          `json:"name"`
						Arguments json.RawMessage `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		}
		if json.Unmarshal(scanner.Bytes(), &e) != nil || e.Error != "" {
			return errors.New("respuesta Ollama inválida o error del servicio")
		}
		if e.Message.Thinking != "" {
			return errors.New("modelo Ollama con razonamiento no compatible; elegí uno sin razonamiento obligatorio")
		}
		if e.Message.Content != "" {
			text = true
			if !emit(Event{Text: e.Message.Content}) {
				return context.Canceled
			}
		}
		for _, call := range e.Message.Calls {
			if call.Function.Name == "" || !objectJSON(call.Function.Arguments) || len(calls) >= 64 {
				return errors.New("llamada Ollama inválida")
			}
			calls = append(calls, agent.ToolCall{ID: "ollama-" + rand.Text(), Name: call.Function.Name, Arguments: call.Function.Arguments})
		}
		if e.Done {
			if e.Reason != "stop" && e.Reason != "" {
				return errors.New("respuesta Ollama incompleta")
			}
			return finishNative(text, calls, (nativeUsage{Input: e.Input, Output: e.Output}).report(), allowed, required, emit)
		}
	}
	return errors.New("stream Ollama terminó sin done")
}

func (p *MessagesAPI) ToolSpike(ctx context.Context, emit func(string)) error {
	return nativeToolSpike(ctx, p, emit)
}

func nativeToolSpike(ctx context.Context, p interface {
	StreamTools(context.Context, []Message, []agent.ToolSpec, bool) <-chan Event
}, emit func(string)) error {
	spec := agent.ToolSpec{Name: "gear_test", Description: "Devuelve un resultado fijo de prueba.", Parameters: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}}
	history := []Message{{Role: agent.User, Text: "Llamá a gear_test sin argumentos y comunicá su resultado."}}
	var calls []agent.ToolCall
	var text strings.Builder
	for e := range p.StreamTools(ctx, history, []agent.ToolSpec{spec}, true) {
		if e.Err != nil {
			return e.Err
		}
		text.WriteString(e.Text)
		calls = append(calls, e.Calls...)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var args map[string]any
	if len(calls) != 1 || calls[0].Name != spec.Name || json.Unmarshal(calls[0].Arguments, &args) != nil || args == nil || len(args) != 0 {
		return errors.New("llamada de prueba inválida")
	}
	history = append(history, Message{Role: agent.Assistant, Text: text.String(), Calls: calls}, Message{Role: agent.Tool, Result: &agent.ToolResult{CallID: calls[0].ID, Output: "GEAR_TEST_OK"}})
	for e := range p.StreamTools(ctx, history, []agent.ToolSpec{spec}, false) {
		if e.Err != nil {
			return e.Err
		}
		if len(e.Calls) != 0 {
			return errors.New("el modelo solicitó otra herramienta durante la respuesta final")
		}
		if e.Text != "" {
			emit(e.Text)
		}
	}
	return ctx.Err()
}
