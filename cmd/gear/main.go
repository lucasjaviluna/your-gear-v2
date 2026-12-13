package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/tui"
	"github.com/spf13/cobra"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := newCommand().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newCommand() *cobra.Command {
	return commands(dependencies{
		profiles: auth.UserProfiles, keys: auth.Keyring{}, readSecret: tui.ReadSecret,
		openai:   func(key, model string) openAISession { return provider.NewOpenAI(key, model) },
		runTUI:   tui.Run,
		runHome:  tui.RunHome,
		terminal: isTerminal,
	})
}

type credentialStore interface {
	Get(string) (string, error)
	Set(string, string) error
	Delete(string) error
}

type openAISession interface {
	provider.Streamer
	Validate(context.Context) error
}

type dependencies struct {
	profiles   func() (auth.Profiles, error)
	keys       credentialStore
	readSecret func(context.Context, string, io.Reader, io.Writer) (string, error)
	openai     func(key, model string) openAISession
	runTUI     func(context.Context, provider.Streamer, string, bool, io.Reader, io.Writer) error
	runHome    func(context.Context, tui.HomeActions, io.Reader, io.Writer) error
	terminal   func(any) bool
}

func commands(d dependencies) *cobra.Command {
	var profileID string
	var ephemeral bool
	var model string
	root := &cobra.Command{
		Use:           "gear",
		Short:         "Abrí Your Gear con el simulador o un perfil de OpenAI",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			input := cmd.InOrStdin()
			output := cmd.OutOrStdout()
			if !d.terminal(input) || !d.terminal(output) {
				return terminalRequired("gear requiere una terminal interactiva. Ejecutá gear sin redirecciones o usá gear --help")
			}
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			if !cmd.Flags().Changed("profile") {
				if ephemeral || cmd.Flags().Changed("model") {
					return errors.New("--ephemeral y --model requieren --profile")
				}
				if d.runHome != nil {
					return d.runHome(ctx, d.homeActions(), input, output)
				}
				return d.runTUI(ctx, provider.Fake{Delay: 400 * time.Millisecond}, "Proveedor simulado", false, input, output)
			}
			profile, err := d.getProfile(profileID)
			if err != nil {
				return err
			}
			if profile.Mode == auth.ChatGPTMode {
				if ephemeral {
					return errors.New("--ephemeral está disponible para perfiles de API key")
				}
				if cmd.Flags().Changed("model") {
					profile.Model = model
				}
				source, identity, err := d.openChatGPT(ctx, profile)
				if err != nil {
					return err
				}
				return d.runTUI(ctx, source, identity, true, input, output)
			}
			if cmd.Flags().Changed("model") {
				return errors.New("seleccioná el modelo de API key al crear el perfil")
			}
			source, err := d.openProfile(cmd, profile, ephemeral)
			if err != nil {
				return err
			}
			identity := fmt.Sprintf("OpenAI · API key · %s · %s", profile.ID, profile.Model)
			if ephemeral {
				identity += " · Efímera"
			}
			return d.runTUI(ctx, source, identity, true, input, output)
		},
	}
	root.Flags().StringVar(&profileID, "profile", "", "Perfil de OpenAI para esta ejecución")
	root.Flags().BoolVar(&ephemeral, "ephemeral", false, "Ingresar una API key para esta ejecución, sin usar el keyring")
	root.Flags().StringVar(&model, "model", "", "Modelo de ChatGPT para esta ejecución")
	root.AddCommand(d.profileCommands(), d.loginCommand(), d.logoutCommand(), d.modelsCommand(), d.doctorCommand(), d.toolSpikeCommand())
	return root
}

func isTerminal(stream any) bool {
	file, ok := stream.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(file.Fd())
}

func terminalRequired(message string) error {
	if runtime.GOOS == "windows" && os.Getenv("MSYSTEM") != "" {
		message += ". Si usás Git Bash con mintty, compilá con go build -o gear.exe ./cmd/gear y ejecutá winpty ./gear.exe en una terminal sin redirecciones"
	}
	return errors.New(message)
}
