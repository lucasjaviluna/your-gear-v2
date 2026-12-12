package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/tui"
	"github.com/spf13/cobra"
)

func main() {
	if err := newCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newCommand() *cobra.Command {
	return &cobra.Command{
		Use:           "gear",
		Short:         "Abrí Your Gear con el proveedor simulado",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			input := cmd.InOrStdin()
			output := cmd.OutOrStdout()
			if !isTerminal(input) || !isTerminal(output) {
				return errors.New("gear requiere una terminal interactiva. Ejecutá gear sin redirecciones o usá gear --help")
			}
			source := provider.Fake{Delay: 400 * time.Millisecond}
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			return tui.Run(ctx, source, input, output)
		},
	}
}

func isTerminal(stream any) bool {
	file, ok := stream.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(file.Fd())
}
