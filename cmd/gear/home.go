package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/tui"
)

func (d dependencies) homeActions() tui.HomeActions {
	return tui.HomeActions{
		List: func() ([]auth.Profile, error) {
			profiles, err := d.profiles()
			if err != nil {
				return nil, err
			}
			return profiles.List()
		},
		Create: func(ctx context.Context, id, model, mode string) (auth.Profile, error) {
			profiles, err := d.profiles()
			if err != nil {
				return auth.Profile{}, err
			}
			if mode == auth.ChatGPTMode {
				return profiles.AddChatGPT(ctx, id, model)
			}
			switch mode {
			case auth.AnthropicProvider:
				return profiles.AddAnthropic(ctx, id, model)
			case auth.GeminiProvider:
				return profiles.AddGemini(ctx, id, model)
			case auth.OpenRouterProvider:
				return profiles.AddOpenRouter(ctx, id, model)
			case auth.OllamaProvider:
				return profiles.AddOllama(ctx, id, model)
			default:
				return profiles.AddOpenAI(ctx, id, model)
			}
		},
		Connect: d.homeConnect,
		Open: func(ctx context.Context, p auth.Profile) (provider.Streamer, string, error) {
			if p.Mode == auth.ChatGPTMode {
				return d.openChatGPT(ctx, p)
			}
			if p.Mode == auth.LocalMode {
				source := provider.NewOllama(p.Model)
				if err := source.Validate(ctx); err != nil {
					return nil, "", err
				}
				return source, apiIdentity(p), nil
			}
			key, err := d.keys.Get(p.CredentialRef)
			if err != nil {
				return nil, "", err
			}
			return d.apiSource(p, key), apiIdentity(p), nil
		},
		Models: d.homeModels,
		Doctor: d.homeDoctor,
		Logout: func(ctx context.Context, p auth.Profile) (string, error) {
			if p.Mode == auth.LocalMode {
				return "Ollama local no requiere logout.", nil
			}
			if p.Mode == auth.APIKeyMode {
				return "API key eliminada del almacén local.", d.keys.Delete(p.CredentialRef)
			}
			session, err := d.chatgpt()
			if err != nil {
				return "", err
			}
			revoked, err := session.Logout(ctx, p)
			if !revoked && err == nil {
				return "Sesión cerrada localmente. Revisá la conexión de la app en ChatGPT para confirmar la revocación.", nil
			}
			return "Sesión cerrada.", err
		},
	}
}

func apiIdentity(p auth.Profile) string {
	switch p.Provider {
	case auth.AnthropicProvider:
		return fmt.Sprintf("Anthropic · API key · %s · %s", p.ID, p.Model)
	case auth.GeminiProvider:
		return fmt.Sprintf("Gemini · API key · %s · %s", p.ID, p.Model)
	case auth.OpenRouterProvider:
		return fmt.Sprintf("OpenRouter · API key · %s · %s", p.ID, p.Model)
	case auth.OllamaProvider:
		return fmt.Sprintf("Ollama · Local · %s · %s", p.ID, p.Model)
	default:
		return fmt.Sprintf("OpenAI · API key · %s · %s", p.ID, p.Model)
	}
}

func (d dependencies) homeConnect(ctx context.Context, p auth.Profile, key string, ephemeral, consent bool, launch func(string) error) (provider.Streamer, string, error) {
	if p.Mode == auth.ChatGPTMode {
		session, err := d.chatgpt()
		if err != nil {
			return nil, "", err
		}
		status, err := session.Login(ctx, p, consent, func(url string) error {
			if err := launch(url); err != nil {
				return err
			}
			// The TUI shows the local link if opening a browser is unavailable.
			_ = openBrowser(url)
			return nil
		})
		return nil, status.State, err
	}
	if p.Mode == auth.LocalMode {
		return nil, "", errors.New("Ollama local no requiere credenciales")
	}
	key, err := auth.ValidateAPIKey(key)
	if err != nil {
		return nil, "", err
	}
	source := d.apiSource(p, key)
	if err := source.Validate(ctx); err != nil {
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if ephemeral {
		return source, apiIdentity(p) + " · Efímera", nil
	}
	return nil, "API key guardada para este perfil.", d.keys.Set(p.CredentialRef, key)
}

func (d dependencies) homeModels(ctx context.Context, p auth.Profile) ([]string, error) {
	if p.Provider == auth.OllamaProvider || p.Provider == auth.AnthropicProvider || p.Provider == auth.GeminiProvider || p.Provider == auth.OpenRouterProvider {
		return d.nativeModels(ctx, p)
	}
	session, err := d.chatgpt()
	if err != nil {
		return nil, err
	}
	token, _, err := session.Access(ctx, p)
	if err != nil {
		return nil, err
	}
	items, err := provider.ListChatGPTModels(ctx, token)
	if err != nil {
		return nil, err
	}
	var models []string
	for _, item := range items {
		if auth.IsModelID(item.Slug) {
			models = append(models, item.Slug)
		}
	}
	if len(models) == 0 {
		return nil, errors.New("el catálogo no contiene modelos disponibles")
	}
	return models, nil
}

func (d dependencies) homeDoctor(ctx context.Context, p auth.Profile, online bool) (string, error) {
	if p.Mode == auth.LocalMode {
		if online {
			return "Ollama confirmó el modelo local.", provider.NewOllama(p.Model).Validate(ctx)
		}
		return "Ollama local · 127.0.0.1:11434 · sin credenciales.", nil
	}
	if p.Mode == auth.APIKeyMode {
		key, err := d.keys.Get(p.CredentialRef)
		if err != nil {
			return "", err
		}
		if online {
			return "El proveedor confirmó el acceso al modelo.", d.apiSource(p, key).Validate(ctx)
		}
		return "API key disponible en el almacén del sistema.", nil
	}
	if online {
		models, err := d.homeModels(ctx, p)
		return fmt.Sprintf("Catálogo autorizado · %d modelos", len(models)), err
	}
	session, err := d.chatgpt()
	if err != nil {
		return "", err
	}
	status, err := session.Status(ctx, p)
	return status.State, err
}

func (d dependencies) nativeModels(ctx context.Context, p auth.Profile) ([]string, error) {
	var source interface {
		Models(context.Context) ([]string, error)
	}
	if p.Provider == auth.OllamaProvider {
		source = provider.NewOllama(p.Model)
	} else {
		key, err := d.keys.Get(p.CredentialRef)
		if err != nil {
			return nil, err
		}
		switch p.Provider {
		case auth.GeminiProvider:
			source = provider.NewGemini(key, p.Model)
		case auth.OpenRouterProvider:
			source = provider.NewOpenRouter(key, p.Model)
		default:
			source = provider.NewAnthropic(key, p.Model)
		}
	}
	items, err := source.Models(ctx)
	if err != nil {
		return nil, err
	}
	var models []string
	for _, item := range items {
		if (p.Provider == auth.OllamaProvider && auth.IsOllamaModelID(item)) || ((p.Provider == auth.AnthropicProvider || p.Provider == auth.GeminiProvider) && auth.IsModelID(item)) || (p.Provider == auth.OpenRouterProvider && auth.IsOpenRouterModelID(item)) {
			models = append(models, item)
		}
	}
	if len(models) == 0 {
		return nil, errors.New("no hay modelos disponibles; instalá o habilitá un modelo")
	}
	return models, nil
}
