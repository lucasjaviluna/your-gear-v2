package provider

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/responses"
	"github.com/openai/openai-go/v4/shared"
)

const openAIBaseURL = "https://api.openai.com/v1/"

type OpenAI struct {
	model     string
	plan      bool
	models    openai.ModelService
	responses responses.ResponseService
}

func NewOpenAI(key, model string) *OpenAI {
	return newOpenAI(openAIBaseURL, key, model, openAIHTTP())
}

func openAIHTTP() *http.Client {
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func newOpenAI(baseURL, key, model string, client *http.Client) *OpenAI {
	// Service constructors don't read SDK environment defaults. Only the
	// selected profile supplies a key and model.
	opts := []option.RequestOption{
		option.WithBaseURL(baseURL), option.WithAPIKey(key),
		option.WithMaxRetries(0), option.WithHTTPClient(client),
	}
	return &OpenAI{
		model: model, models: openai.NewModelService(opts...),
		responses: responses.NewResponseService(opts...),
	}
}

func (p *OpenAI) Validate(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	model, err := p.models.Get(ctx, p.model)
	if err != nil {
		return openAIError(err)
	}
	if model == nil || model.ID == "" {
		return errors.New("OpenAI devolvió una respuesta de modelo inválida")
	}
	return nil
}

func (p *OpenAI) Stream(ctx context.Context, messages []Message) <-chan Event {
	out := make(chan Event)
	go func() {
		defer close(out)
		requestCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		p.stream(requestCtx, messages, func(event Event) bool {
			select {
			case out <- event:
				return true
			case <-ctx.Done():
				return false
			}
		})
	}()
	return out
}

func (p *OpenAI) stream(ctx context.Context, messages []Message, emit func(Event) bool) {
	fail := func(err error) { emit(Event{Err: err}) }
	input := make(responses.ResponseInputParam, 0, len(messages))
	for _, msg := range messages {
		input = append(input, responses.ResponseInputItemParamOfMessage(msg.Text, responses.EasyInputMessageRole(msg.Role)))
	}
	params := responses.ResponseNewParams{
		Model: shared.ResponsesModel(p.model),
		Input: responses.ResponseNewParamsInputUnion{OfInputItemList: input},
		Store: openai.Bool(false),
	}
	if !p.plan {
		params.MaxOutputTokens = openai.Int(4096)
	}
	var options []option.RequestOption
	if p.plan {
		options = append(options, option.WithMiddleware(planAdmission))
	}
	stream := p.responses.NewStreaming(ctx, params, options...)
	if p.plan {
		stream.WithEventsMode()
	}
	defer stream.Close()
	var textReceived bool
	for stream.Next() {
		event := stream.Current()
		switch event.Type {
		case "response.output_text.delta", "response.refusal.delta":
			if event.Delta != "" {
				textReceived = true
				if !emit(Event{Text: event.Delta}) {
					return
				}
			}
		case "response.completed", "response.incomplete":
			usage := event.Response.Usage
			if usage.JSON.InputTokens.Valid() && usage.JSON.OutputTokens.Valid() {
				if !emit(Event{Usage: &Usage{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens}}) {
					return
				}
			}
			if event.Type == "response.incomplete" {
				fail(errors.New("OpenAI devolvió una respuesta incompleta. Revisá el límite de salida o probá un mensaje más corto"))
			} else if !textReceived {
				fail(errors.New("OpenAI completó el turno sin devolver texto"))
			}
			return
		case "response.failed":
			if p.plan {
				fail(chatGPTError(0, string(event.Response.Error.Code), "", ""))
				return
			}
			fail(errors.New("OpenAI no pudo generar la respuesta. Revisá el acceso y el estado de la API antes de reintentar"))
			return
		case "error":
			fail(chatGPTError(0, event.Code, "", ""))
			return
		}
	}
	if err := stream.Err(); err != nil {
		var diagnostic *chatGPTDiagnostic
		if p.plan && errors.As(err, &diagnostic) {
			fail(diagnostic)
			return
		}
		fail(openAIError(err))
	} else {
		fail(errors.New("la conexión con OpenAI terminó antes de completar la respuesta"))
	}
}

func openAIError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("OpenAI tardó demasiado en responder. Reintentá")
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized:
			return errors.New("OpenAI rechazó la API key. Volvé a iniciar sesión con gear login para este perfil")
		case http.StatusForbidden, http.StatusNotFound:
			return errors.New("la API key no tiene acceso al modelo o endpoint. Revisá el nombre, el proyecto y los permisos")
		case http.StatusTooManyRequests:
			return errors.New("OpenAI alcanzó un límite de uso o cuota. Revisá los límites y la facturación del proyecto antes de reintentar")
		case http.StatusBadRequest:
			return errors.New("OpenAI rechazó la solicitud. Revisá que el modelo admita Responses y probá un mensaje más corto")
		}
		if apiErr.StatusCode >= 500 {
			return errors.New("el servicio de OpenAI devolvió un error. Reintentá más tarde")
		}
	}
	return errors.New("no se pudo completar la conexión con OpenAI. Revisá la red y reintentá")
}
