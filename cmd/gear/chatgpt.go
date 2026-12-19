package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/spf13/cobra"
)

func (d dependencies) chatgpt() (*auth.ChatGPT, error) {
	profiles, err := d.profiles()
	if err != nil {
		return nil, err
	}
	return auth.NewChatGPT(profiles), nil
}

func (d dependencies) loginChatGPT(cmd *cobra.Command, p auth.Profile, manual, consent bool) error {
	session, err := d.chatgpt()
	if err != nil {
		return err
	}
	out := cmd.ErrOrStderr()
	fmt.Fprintf(out, "Continue with ChatGPT · %s. Elegí la cuenta y aprobá el uso del plan en el navegador. Ctrl+C cancela.\n", p.ID)
	status, err := session.Login(cmd.Context(), p, consent, func(localURL string) error {
		if !manual {
			_ = openBrowser(localURL)
		}
		_, err := fmt.Fprintf(out, "Si el navegador no se abre, usá este enlace en el mismo equipo. %s\n", localURL)
		return err
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s · %s · %s\n", p.ID, status.Account, status.State)
	if status.State == "conectado" {
		fmt.Fprintf(cmd.OutOrStdout(), "Consultá los modelos con gear models --profile %s. Uso del plan: https://chatgpt.com/settings/usage\n", p.ID)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), "Para conceder el permiso, usá gear login --profile %s --consent.\n", p.ID)
	}
	return nil
}

func openBrowser(localURL string) error {
	var process *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		process = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", localURL)
	case "darwin":
		process = exec.Command("open", localURL)
	default:
		process = exec.Command("xdg-open", localURL)
	}
	if err := process.Start(); err != nil {
		return err
	}
	go func() { _ = process.Wait() }()
	return nil
}

func (d dependencies) logoutChatGPT(cmd *cobra.Command, p auth.Profile) error {
	session, err := d.chatgpt()
	if err != nil {
		return err
	}
	revoked, err := session.Logout(cmd.Context(), p)
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Sesión local cerrada para %s.\n", p.ID)
	if !revoked {
		fmt.Fprintln(cmd.ErrOrStderr(), "La revocación remota quedó sin confirmar. Podés desconectar la app desde la configuración de ChatGPT.")
	}
	return nil
}

func (d dependencies) openChatGPT(ctx context.Context, p auth.Profile) (provider.Streamer, string, error) {
	if !auth.IsModelID(p.Model) {
		return nil, "", fmt.Errorf("elegí un modelo de gear models --profile %s y pasá su identificador con --model", p.ID)
	}
	session, err := d.chatgpt()
	if err != nil {
		return nil, "", err
	}
	token, account, err := session.Access(ctx, p)
	if err != nil {
		return nil, "", err
	}
	models, err := provider.ListChatGPTModels(ctx, token)
	if err != nil {
		return nil, "", err
	}
	for _, model := range models {
		if model.Slug == p.Model {
			return &provider.ChatGPT{Model: p.Model, Access: func(ctx context.Context) (string, error) {
				token, _, err := session.Access(ctx, p)
				return token, err
			}}, fmt.Sprintf("ChatGPT · Plan · %s · %s · %s", p.ID, account, p.Model), nil
		}
	}
	return nil, "", fmt.Errorf("el modelo %s no aparece en el catálogo de %s. Consultá gear models --profile %s", p.Model, p.ID, p.ID)
}

func (d dependencies) modelsCommand() *cobra.Command {
	var profileID string
	cmd := &cobra.Command{
		Use: "models", Short: "Listá los modelos disponibles del proveedor", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := d.getProfile(profileID)
			if err != nil {
				return err
			}
			if p.Provider == auth.AnthropicProvider || p.Provider == auth.OllamaProvider || p.Provider == auth.GeminiProvider || p.Provider == auth.OpenRouterProvider {
				models, err := d.nativeModels(cmd.Context(), p)
				if err != nil {
					return err
				}
				for _, model := range models {
					fmt.Fprintln(cmd.OutOrStdout(), model)
				}
				return nil
			}
			if p.Mode != auth.ChatGPTMode {
				return errors.New("gear models no está disponible para este perfil OpenAI API key")
			}
			session, err := d.chatgpt()
			if err != nil {
				return err
			}
			token, _, err := session.Access(cmd.Context(), p)
			if err != nil {
				return err
			}
			models, err := provider.ListChatGPTModels(cmd.Context(), token)
			if err != nil {
				return err
			}
			if len(models) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "El catálogo de la cuenta no contiene modelos visibles.")
			}
			for _, model := range models {
				if auth.IsModelID(model.Slug) {
					name := strings.Map(func(ch rune) rune {
						if unicode.IsControl(ch) || unicode.In(ch, unicode.Cf) {
							return -1
						}
						return ch
					}, model.DisplayName)
					fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", model.Slug, name)
				}
			}
			return nil
		},
	}
	requireProfile(cmd, &profileID)
	return cmd
}

func (d dependencies) doctorCommand() *cobra.Command {
	var profileID string
	var online bool
	cmd := &cobra.Command{
		Use: "doctor", Short: "Diagnosticá la autenticación de un perfil", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := d.getProfile(profileID)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s · %s · %s\n", p.ID, p.Provider, p.Mode)
			if p.Mode == auth.LocalMode {
				status, err := d.homeDoctor(cmd.Context(), p, online)
				if err == nil {
					fmt.Fprintln(out, status)
				}
				return err
			}
			if p.Mode == auth.APIKeyMode {
				key, err := d.keys.Get(p.CredentialRef)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "API key disponible en el keyring · Modelo: %s\n", p.Model)
				if online {
					return d.apiSource(p, key).Validate(cmd.Context())
				}
				return nil
			}
			session, err := d.chatgpt()
			if err != nil {
				return err
			}
			status, err := session.Status(cmd.Context(), p)
			if err != nil {
				return err
			}
			fmt.Fprintln(out, "Sesión de ChatGPT:", status.State)
			if status.Account != "" {
				fmt.Fprintln(out, "Cuenta:", status.Account)
			}
			if !status.Expiry.IsZero() {
				fmt.Fprintln(out, "Vencimiento:", status.Expiry.UTC().Format(time.RFC3339))
			}
			if !online {
				return nil
			}
			token, _, err := session.Access(cmd.Context(), p)
			if err != nil {
				return err
			}
			models, err := provider.ListChatGPTModels(cmd.Context(), token)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Catálogo autorizado: %d modelos visibles. Uso del plan: https://chatgpt.com/settings/usage\n", len(models))
			return nil
		},
	}
	requireProfile(cmd, &profileID)
	cmd.Flags().BoolVar(&online, "online", false, "Verificá el acceso al catálogo sin generar una respuesta")
	return cmd
}
