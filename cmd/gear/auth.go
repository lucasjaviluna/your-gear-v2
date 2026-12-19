package main

import (
	"errors"
	"fmt"

	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/spf13/cobra"
)

func (d dependencies) profileCommands() *cobra.Command {
	root := &cobra.Command{Use: "profiles", Short: "Administrá los perfiles locales"}
	var model string
	var chatgpt bool
	var providerName string
	add := &cobra.Command{
		Use:   "add <perfil>",
		Short: "Creá un perfil de OpenAI, ChatGPT, Anthropic, Ollama, Gemini u OpenRouter",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profiles, err := d.profiles()
			if err != nil {
				return err
			}
			if chatgpt {
				if providerName != auth.OpenAIProvider {
					return errors.New("--chatgpt requiere el proveedor openai")
				}
				p, err := profiles.AddChatGPT(cmd.Context(), args[0], model)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Perfil %s creado para ChatGPT. Usá gear login --profile %s.\n", p.ID, p.ID)
				return nil
			}
			var p auth.Profile
			switch providerName {
			case auth.OpenAIProvider:
				p, err = profiles.AddOpenAI(cmd.Context(), args[0], model)
			case auth.AnthropicProvider:
				p, err = profiles.AddAnthropic(cmd.Context(), args[0], model)
			case auth.GeminiProvider:
				p, err = profiles.AddGemini(cmd.Context(), args[0], model)
			case auth.OpenRouterProvider:
				p, err = profiles.AddOpenRouter(cmd.Context(), args[0], model)
			case auth.OllamaProvider:
				p, err = profiles.AddOllama(cmd.Context(), args[0], model)
			default:
				return errors.New("proveedor no disponible")
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Perfil %s creado para %s / %s / %s.\n", p.ID, p.Provider, p.Mode, p.Model)
			if p.Mode == auth.APIKeyMode {
				fmt.Fprintf(cmd.OutOrStdout(), "Usá gear login --profile %s.\n", p.ID)
			}
			return nil
		},
	}
	add.Flags().StringVar(&model, "model", "", "Identificador exacto del modelo")
	add.Flags().StringVar(&providerName, "provider", auth.OpenAIProvider, "openai, anthropic, ollama, gemini u openrouter")
	add.Flags().BoolVar(&chatgpt, "chatgpt", false, "Vincular el perfil a un plan de ChatGPT")
	list := &cobra.Command{
		Use: "list", Short: "Mostrá los perfiles y modelos configurados", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			profiles, err := d.profiles()
			if err != nil {
				return err
			}
			items, err := profiles.List()
			if err != nil {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No hay perfiles configurados.")
			}
			for _, p := range items {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\n", p.ID, p.Provider, p.Mode, p.Model)
			}
			return nil
		},
	}
	root.AddCommand(add, list)
	return root
}

func (d dependencies) getProfile(id string) (auth.Profile, error) {
	profiles, err := d.profiles()
	if err != nil {
		return auth.Profile{}, err
	}
	return profiles.Get(id)
}

func (d dependencies) loginCommand() *cobra.Command {
	var profileID string
	var manual, consent bool
	cmd := &cobra.Command{
		Use: "login", Short: "Conectá el perfil de API key o plan de ChatGPT", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := d.getProfile(profileID)
			if err != nil {
				return err
			}
			if p.Mode == auth.ChatGPTMode {
				return d.loginChatGPT(cmd, p, manual, consent)
			}
			if p.Mode == auth.LocalMode {
				return errors.New("Ollama local no requiere login; usá gear doctor --online")
			}
			if manual || consent {
				return errors.New("--no-browser y --consent están disponibles para perfiles de ChatGPT")
			}
			key, err := d.promptKey(cmd, p, "Guardar en el keyring del sistema")
			if err != nil {
				return err
			}
			if err := d.apiSource(p, key).Validate(cmd.Context()); err != nil {
				return err
			}
			if err := cmd.Context().Err(); err != nil {
				return err
			}
			if err := d.keys.Set(p.CredentialRef, key); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "API key guardada para %s. Usá gear --profile %s para conversar con %s.\n", p.ID, p.ID, p.Model)
			return nil
		},
	}
	requireProfile(cmd, &profileID)
	cmd.Flags().BoolVar(&manual, "no-browser", false, "Mostrá el enlace local de inicio de sesión")
	cmd.Flags().BoolVar(&consent, "consent", false, "Pedí de nuevo el permiso del plan de ChatGPT")
	return cmd
}

func (d dependencies) logoutCommand() *cobra.Command {
	var profileID string
	cmd := &cobra.Command{
		Use: "logout", Short: "Cerrá la sesión del perfil seleccionado", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := d.getProfile(profileID)
			if err != nil {
				return err
			}
			if p.Mode == auth.ChatGPTMode {
				return d.logoutChatGPT(cmd, p)
			}
			if p.Mode == auth.LocalMode {
				return errors.New("Ollama local no tiene credenciales para eliminar")
			}
			if err := d.keys.Delete(p.CredentialRef); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Credencial local eliminada para %s. Para revocarla, usá el panel del proveedor.\n", p.ID)
			return nil
		},
	}
	requireProfile(cmd, &profileID)
	return cmd
}

func requireProfile(cmd *cobra.Command, id *string) {
	cmd.Flags().StringVar(id, "profile", "", "Identificador del perfil local")
	_ = cmd.MarkFlagRequired("profile")
}

func (d dependencies) openProfile(cmd *cobra.Command, p auth.Profile, ephemeral bool) (openAISession, error) {
	if p.Mode == auth.LocalMode {
		if ephemeral {
			return nil, errors.New("Ollama local no usa API key")
		}
		source := provider.NewOllama(p.Model)
		return source, source.Validate(cmd.Context())
	}
	if ephemeral {
		key, err := d.promptKey(cmd, p, "Usar la API key solo en esta ejecución")
		if err != nil {
			return nil, err
		}
		source := d.apiSource(p, key)
		if err := source.Validate(cmd.Context()); err != nil {
			return nil, err
		}
		return source, nil
	}
	key, err := d.keys.Get(p.CredentialRef)
	if err != nil {
		return nil, err
	}
	return d.apiSource(p, key), nil
}

func (d dependencies) promptKey(cmd *cobra.Command, p auth.Profile, purpose string) (string, error) {
	input, output := cmd.InOrStdin(), cmd.OutOrStdout()
	if !d.terminal(input) || !d.terminal(output) {
		return "", terminalRequired("el ingreso de API key requiere una terminal interactiva")
	}
	label := apiIdentity(p) + "\n" + purpose
	key, err := d.readSecret(cmd.Context(), label, input, output)
	if err != nil {
		return "", err
	}
	return auth.ValidateAPIKey(key)
}

func (d dependencies) apiSource(p auth.Profile, key string) openAISession {
	switch p.Provider {
	case auth.AnthropicProvider:
		return provider.NewAnthropic(key, p.Model)
	case auth.GeminiProvider:
		return provider.NewGemini(key, p.Model)
	case auth.OpenRouterProvider:
		return provider.NewOpenRouter(key, p.Model)
	}
	return d.openai(key, p.Model)
}
