package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
)

const continuationPrompt = "Continuá la tarea pendiente después de verificar el estado actual."

func recoveryLabel(item session.Session) string {
	switch item.State {
	case "archived":
		return "[ARCHIVADA]"
	case "recovering":
		return "[LISTA PARA CONTINUAR]"
	case "review":
		switch item.LastStatus {
		case "turn.cancelled":
			return "[CANCELADA · REVISAR]"
		case "turn.failed":
			return "[ERROR · REVISAR]"
		default:
			return "[INTERRUMPIDA · REVISAR]"
		}
	case "running":
		return "[EN EJECUCIÓN]"
	default:
		return "[DISPONIBLE]"
	}
}

func (m *chat) openRecoveryCenter(onlyIfPending bool) {
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	items, err := m.store.List(ctx, m.scope())
	if err != nil {
		m.status = "No se pudo consultar Recovery Center"
		return
	}
	var pending []session.Session
	for _, item := range items {
		if item.State == "review" || item.State == "recovering" {
			pending = append(pending, item)
		}
	}
	if onlyIfPending && len(pending) == 0 {
		return
	}
	m.choices, m.selection, m.picker, m.recoveryOnly = pending, 0, true, true
	m.status = "Enter revisar · Esc seguir sin recuperar · /sessions historial completo"
}

func (m *chat) selectSaved(ctx context.Context, id string) error {
	item, err := m.store.Load(ctx, m.scope(), id)
	if err != nil {
		return err
	}
	if item.State == "review" || item.State == "recovering" || item.State == "archived" {
		return m.openRecoveryDetail(ctx, id)
	}
	return m.restore(ctx, id)
}

func (m *chat) openRecoveryDetail(ctx context.Context, id string) error {
	item, err := m.store.Load(ctx, m.scope(), id)
	if err != nil {
		return err
	}
	recovery, err := m.store.Recovery(ctx, item)
	if err != nil {
		return err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Objetivo original: %s\nWorkspace: %s\nTurnos incompletos: %d\n", safeTerminal(recovery.Goal), safeTerminal(item.Workspace), recovery.TotalTurns)
	if recovery.OmittedTurns > 0 {
		fmt.Fprintf(&out, "Advertencia: %d turnos anteriores fuera del contexto acotado; revisar el proyecto.\n", recovery.OmittedTurns)
	}
	for _, turn := range recovery.Turns {
		fmt.Fprintf(&out, "\nTurno: %s\nEstado: %s · checkpoint: %s\n", safeTerminal(turn.Prompt), turn.Status, turn.Checkpoint)
		for _, operation := range turn.Operations {
			fmt.Fprintf(&out, "  %s [%s]\n    %s\n", safeTerminal(operation.Name), operation.State, safeTerminal(operation.Arguments))
			if operation.Result != "" {
				fmt.Fprintf(&out, "    Resultado: %s\n", safeTerminal(operation.Result))
			}
		}
		if turn.Partial != "" {
			fmt.Fprintf(&out, "Respuesta parcial: %s\n", safeTerminal(turn.Partial))
		}
	}
	out.WriteString("\nRevisá el estado real antes de continuar. Un resultado confirmado no garantiza que el archivo siga igual. No hay rollback ni aprobaciones reutilizables.")
	m.recoveryView = viewport.New(viewport.WithWidth(max(1, m.width)), viewport.WithHeight(max(1, m.history.Height()-2)))
	m.recoveryView.SoftWrap = true
	m.recoveryView.SetContent(out.String())
	m.recoveryItem, m.recoveryError = &item, ""
	return nil
}

func (m *chat) recoveryKey(msg tea.KeyPressMsg) tea.Cmd {
	item := *m.recoveryItem
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	var err error
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.recoveryItem = nil
		return nil
	case "l":
		err = m.restore(ctx, item.ID)
		if err == nil {
			m.readOnly = true
			m.recoveryItem = nil
			m.picker = false
		}
	case "a":
		err = m.store.Archive(ctx, item, item.State != "archived")
		if err == nil {
			if m.saved.ID == item.ID {
				m.readOnly = true
				m.saved.State = "archived"
				if item.State == "archived" {
					m.saved.State = "review"
				}
			}
			m.recoveryItem = nil
			m.openRecoveryCenter(false)
		}
	case "c":
		if item.State == "archived" {
			m.recoveryError = "Primero desarchivá la sesión con A"
			return nil
		}
		if item.State == "review" {
			err = m.store.Review(ctx, item)
		}
		if err == nil {
			err = m.restore(ctx, item.ID)
		}
		if err == nil {
			m.readOnly = false
			m.recoveryItem = nil
			m.picker = false
			m.status = "Recuperación preparada; confirmá el workspace y enviá una instrucción"
			m.input.SetValue(continuationPrompt)
			if m.resumePending {
				m.input.SetValue("/workspace " + m.saved.Workspace)
				m.status = "Confirmá la ruta del workspace con Enter; shell sigue desactivado"
			}
		}
	default:
		var cmd tea.Cmd
		m.recoveryView, cmd = m.recoveryView.Update(msg)
		return cmd
	}
	if err != nil {
		m.recoveryError = safeLine(err.Error())
	}
	return nil
}

func (m *chat) recoveryScreen() tea.View {
	item := m.recoveryItem
	footer := "C revisé y quiero continuar · L solo lectura · A archivar · Esc volver (sin ejecutar)"
	if item.State == "archived" {
		footer = "A desarchivar · L solo lectura · Esc volver"
	}
	lines := []string{"Recovery Center · " + recoveryLabel(*item), "↑/↓ y Re/Av Pág: inspeccionar", m.recoveryView.View(), ansi.Wrap(footer, max(1, m.width), "")}
	if m.recoveryError != "" {
		lines = append(lines, ansi.Wrap(m.recoveryError, max(1, m.width), ""))
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}
