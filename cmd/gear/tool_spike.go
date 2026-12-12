package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/spf13/cobra"
)

func (d dependencies) toolSpikeCommand() *cobra.Command {
	var profileID, model string
	var ephemeral bool
	cmd := &cobra.Command{Use: "test-tool", Short: "Probá una llamada inocua a herramienta con el perfil elegido", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := d.getProfile(profileID)
			if err != nil {
				return err
			}
			var source any
			if p.Mode == auth.ChatGPTMode {
				if ephemeral {
					return errors.New("--ephemeral solo está disponible para API key")
				}
				if cmd.Flags().Changed("model") {
					p.Model = model
				}
				var identity string
				source, identity, err = d.openChatGPT(cmd.Context(), p)
				if err != nil {
					return err
				}
				fmt.Fprintln(cmd.ErrOrStderr(), identity)
			} else {
				if cmd.Flags().Changed("model") {
					return errors.New("seleccioná el modelo de API key al crear el perfil")
				}
				source, err = d.openProfile(cmd, p, ephemeral)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "OpenAI · API key · %s · %s\n", p.ID, p.Model)
			}
			spike, ok := source.(interface {
				ToolSpike(context.Context, func(string)) error
			})
			if !ok {
				return errors.New("el perfil no admite la prueba de herramienta")
			}
			err = spike.ToolSpike(cmd.Context(), func(s string) { fmt.Fprint(cmd.OutOrStdout(), s) })
			fmt.Fprintln(cmd.OutOrStdout())
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "Prueba de herramienta completada.")
			return nil
		},
	}
	requireProfile(cmd, &profileID)
	cmd.Flags().StringVar(&model, "model", "", "Modelo de ChatGPT para esta prueba")
	cmd.Flags().BoolVar(&ephemeral, "ephemeral", false, "Ingresá una API key para esta ejecución")
	return cmd
}
