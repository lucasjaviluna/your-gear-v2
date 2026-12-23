package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/openai/openai-go/v4/option"
)

type ChatGPT struct {
	Model  string
	Access func(context.Context) (string, error)
	limit  atomic.Pointer[chatGPTDiagnostic]
}

func (p *ChatGPT) Stream(ctx context.Context, messages []Message) <-chan Event {
	return p.StreamTools(ctx, messages, nil, false)
}

func (p *ChatGPT) StreamTools(ctx context.Context, messages []Message, tools []agent.ToolSpec, required bool) <-chan Event {
	out := make(chan Event)
	go func() {
		defer close(out)
		emit := func(event Event) bool {
			var diagnostic *chatGPTDiagnostic
			if errors.As(event.Err, &diagnostic) && diagnostic.limit {
				p.limit.Store(diagnostic)
			}
			select {
			case out <- event:
				return true
			case <-ctx.Done():
				return false
			}
		}
		if limit := p.limit.Load(); limit != nil {
			emit(Event{Err: limit})
			return
		}
		token, err := p.Access(ctx)
		if err != nil {
			emit(Event{Err: err})
			return
		}
		requestCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		model := NewOpenAI(token, p.Model)
		model.plan = true
		model.streamTools(requestCtx, messages, tools, required, emit)
	}()
	return out
}

type ChatGPTModel struct {
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	Visibility  string `json:"visibility"`
}

func ListChatGPTModels(ctx context.Context, token string) ([]ChatGPTModel, error) {
	return listChatGPTModels(ctx, openAIBaseURL, token, openAIHTTP())
}

func listChatGPTModels(ctx context.Context, baseURL, token string, client *http.Client) ([]ChatGPTModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"models", nil)
	if err != nil {
		return nil, errors.New("la ruta del catálogo de ChatGPT es inválida")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, openAIError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, chatGPTHTTPError(resp)
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 8<<20))
	var catalog struct {
		Models []ChatGPTModel `json:"models"`
	}
	if err := decoder.Decode(&catalog); err != nil || catalog.Models == nil {
		return nil, errors.New("OpenAI devolvió un catálogo inválido para el plan de ChatGPT")
	}
	models := make([]ChatGPTModel, 0, len(catalog.Models))
	for _, model := range catalog.Models {
		if model.Visibility == "list" && model.Slug != "" {
			models = append(models, model)
		}
	}
	return models, nil
}

// Direct-route admission can return a detail object instead of the SDK's
// standard error envelope. Capture the safe diagnostic before SDK decoding.
func planAdmission(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
	resp, err := next(req)
	if err != nil || resp.StatusCode == http.StatusOK {
		return resp, err
	}
	defer resp.Body.Close()
	return nil, chatGPTHTTPError(resp)
}

func chatGPTHTTPError(resp *http.Response) error {
	var body struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
		Detail json.RawMessage `json:"detail"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body)
	shape, code := "sin envoltura reconocida", ""
	if body.Error != nil {
		shape, code = "error de Responses", body.Error.Code
	} else if len(body.Detail) > 0 {
		shape = "respuesta de admisión"
	}
	return chatGPTError(resp.StatusCode, code, resp.Header.Get("X-Request-Id"), shape)
}

var requestIDPattern = regexp.MustCompile(`^req_[A-Za-z0-9_-]{1,100}$`)

type chatGPTDiagnostic struct {
	message string
	limit   bool
}

func (e *chatGPTDiagnostic) Error() string { return e.message }

func chatGPTError(status int, code, requestID, shape string) error {
	var message string
	limit := status == http.StatusTooManyRequests || code == "subscription_sharing_usage_limit_exceeded"
	switch code {
	case "subscription_sharing_user_not_eligible":
		message = "el plan, workspace o política de la cuenta no habilita el uso desde Your Gear"
	case "subscription_sharing_usage_limit_exceeded":
		message = "se alcanzó un límite del plan o de esta app"
	case "subscription_sharing_unsupported_capability":
		message = "el plan de ChatGPT no admite el modelo o la capacidad solicitada"
	case "subscription_sharing_invalid_user":
		message = "OpenAI no pudo verificar la cuenta de ChatGPT. Revisá la conexión con gear doctor"
	case "subscription_sharing_usage_unavailable", "subscription_sharing_user_unavailable":
		message = "el uso o la cuenta de ChatGPT están temporalmente indisponibles. Reintentá más tarde"
	case "chatpass_v2_scope_not_authorized", "chatpass_v2_invalid_authorization_context":
		message = "el permiso de la cuenta no autoriza esta operación. Revisá la conexión con gear doctor"
	case "subscription_sharing_route_not_supported":
		message = "OpenAI no habilitó esta ruta para el plan de ChatGPT"
	default:
		code = ""
		switch status {
		case 401, 403:
			message = "OpenAI rechazó el acceso para este plan. Revisá la cuenta y los permisos con gear doctor"
		case 429:
			message = "el plan alcanzó un límite"
		case 503:
			message = "la ruta del plan de ChatGPT está temporalmente indisponible"
		default:
			message = "OpenAI no pudo completar la solicitud con el plan de ChatGPT"
		}
	}
	if status != 0 {
		message += fmt.Sprintf(" (HTTP %d)", status)
	}
	if shape != "" {
		message += " · " + shape
	}
	if code != "" {
		message += " [" + code + "]"
	}
	if requestIDPattern.MatchString(requestID) {
		message += " · solicitud " + requestID
	}
	if limit {
		message += ". Revisá https://chatgpt.com/settings/usage antes de abrir una nueva sesión"
	}
	if !limit && code == "" && (status == 502 || status == 503 || status == 504) {
		return agent.HTTPFailure(status, message)
	}
	return &chatGPTDiagnostic{message: message, limit: limit}
}
