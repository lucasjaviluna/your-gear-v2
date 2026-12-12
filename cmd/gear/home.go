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
			return profiles.AddOpenAI(ctx, id, model)
		},
		Connect: d.homeConnect,
		Open: func(ctx context.Context, p auth.Profile) (provider.Streamer, string, error) {
			if p.Mode == auth.ChatGPTMode {
				return d.openChatGPT(ctx, p)
			}
			key, err := d.keys.Get(p.CredentialRef)
			if err != nil {
				return nil, "", err
			}
			return d.openai(key, p.Model), apiIdentity(p), nil
		},
		Models: d.homeModels,
		Doctor: d.homeDoctor,
		Logout: func(ctx context.Context, p auth.Profile) (string, error) {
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
	return fmt.Sprintf("OpenAI · API key · %s · %s", p.ID, p.Model)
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
	key, err := auth.ValidateAPIKey(key)
	if err != nil {
		return nil, "", err
	}
	source := d.openai(key, p.Model)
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
	if p.Mode == auth.APIKeyMode {
		key, err := d.keys.Get(p.CredentialRef)
		if err != nil {
			return "", err
		}
		if online {
			return "OpenAI confirmó el acceso al modelo.", d.openai(key, p.Model).Validate(ctx)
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
