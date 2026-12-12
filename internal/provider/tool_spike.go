package provider

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/param"
	"github.com/openai/openai-go/v4/responses"
	"github.com/openai/openai-go/v4/shared"
)

// ToolSpike exercises a single fixed, side-effect-free function, outside the TUI.
func (p *OpenAI) ToolSpike(ctx context.Context, emit func(string)) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	input := responses.ResponseInputParam{responses.ResponseInputItemParamOfMessage("Llamá a la función gear_test y comunicá su resultado.", responses.EasyInputMessageRoleUser)}
	params := responses.ResponseNewParams{
		Model: shared.ResponsesModel(p.model), Input: responses.ResponseNewParamsInputUnion{OfInputItemList: input},
		Store: openai.Bool(false), ParallelToolCalls: openai.Bool(false),
		Tools: []responses.ToolUnionParam{{OfFunction: &responses.FunctionToolParam{
			Name: "gear_test", Description: openai.String("Devuelve un resultado fijo de prueba."), Strict: openai.Bool(true),
			Parameters: map[string]any{"type": "object", "properties": map[string]any{}, "required": []string{}, "additionalProperties": false},
		}}},
		ToolChoice: responses.ResponseNewParamsToolChoiceUnion{OfToolChoiceMode: param.NewOpt(responses.ToolChoiceOptionsRequired)},
	}
	if !p.plan {
		params.MaxOutputTokens = openai.Int(4096)
	}
	first, err := p.spikeStream(ctx, params, nil)
	if err != nil {
		return err
	}
	var callID string
	for _, item := range first.Output {
		input = append(input, param.Override[responses.ResponseInputItemUnionParam](json.RawMessage(item.RawJSON())))
		if item.Type != "function_call" {
			continue
		}
		var call struct {
			Name      string `json:"name"`
			CallID    string `json:"call_id"`
			Arguments string `json:"arguments"`
		}
		if json.Unmarshal([]byte(item.RawJSON()), &call) != nil || call.Name != "gear_test" || call.CallID == "" || callID != "" {
			return errors.New("llamada de prueba inválida")
		}
		var args map[string]json.RawMessage
		if json.Unmarshal([]byte(call.Arguments), &args) != nil || args == nil || len(args) != 0 {
			return errors.New("argumentos de prueba inválidos")
		}
		callID = call.CallID
	}
	if callID == "" {
		return errors.New("el modelo no devolvió la llamada de prueba")
	}
	result := responses.ResponseInputItemParamOfFunctionCallOutput("GEAR_TEST_OK")
	result.OfFunctionCallOutput.CallID = openai.String(callID)
	input = append(input, result)
	params.Input.OfInputItemList = input
	params.ToolChoice = responses.ResponseNewParamsToolChoiceUnion{OfToolChoiceMode: param.NewOpt(responses.ToolChoiceOptionsNone)}
	_, err = p.spikeStream(ctx, params, emit)
	return err
}

func (p *OpenAI) spikeStream(ctx context.Context, params responses.ResponseNewParams, emit func(string)) (responses.Response, error) {
	var opts []option.RequestOption
	if p.plan {
		opts = append(opts, option.WithMiddleware(planAdmission))
	}
	stream := p.responses.NewStreaming(ctx, params, opts...)
	if p.plan {
		stream.WithEventsMode()
	}
	defer stream.Close()
	var text bool
	for stream.Next() {
		event := stream.Current()
		switch event.Type {
		case "response.output_text.delta":
			if emit != nil && event.Delta != "" {
				text = true
				emit(event.Delta)
			}
		case "response.completed":
			if emit != nil && !text {
				return responses.Response{}, errors.New("respuesta final sin texto")
			}
			if emit != nil {
				for _, item := range event.Response.Output {
					if item.Type == "function_call" {
						return responses.Response{}, errors.New("el modelo solicitó otra herramienta durante la respuesta final")
					}
				}
			}
			return event.Response, nil
		case "response.failed", "response.incomplete", "error":
			return responses.Response{}, errors.New("la prueba de herramientas no completó la respuesta")
		}
	}
	if err := stream.Err(); err != nil {
		var diagnostic *chatGPTDiagnostic
		if p.plan && errors.As(err, &diagnostic) {
			return responses.Response{}, diagnostic
		}
		return responses.Response{}, openAIError(err)
	}
	return responses.Response{}, errors.New("la conexión terminó antes de completar la prueba")
}

func (p *ChatGPT) ToolSpike(ctx context.Context, emit func(string)) error {
	token, err := p.Access(ctx)
	if err != nil {
		return err
	}
	model := NewOpenAI(token, p.Model)
	model.plan = true
	return model.ToolSpike(ctx, emit)
}
