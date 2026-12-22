package tui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/memory"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

const memoryHelp = `Memoria opcional del proyecto · YTK
/memory install   Descargar la versión firmada para este equipo
/memory on        Revisar y activar para este proyecto y perfil
/memory doctor    Comprobar versión y base activa
/memory search TEXTO
/memory save TIPO TÍTULO | TEXTO
/memory summary RESUMEN
/memory off       Desactivar y conservar la base
Tipos: decision, discovery, pattern, preference, summary.
Guardá solo conocimiento reutilizable, sin secretos ni conversaciones.`

type memoryOp struct {
	work   func(context.Context) memoryResult
	cancel context.CancelFunc
}

type memoryResult struct {
	op            *memoryOp
	message, link string
	proposal      *memory.Proposal
	err           error
}

func (m *chat) memoryMessage(text string) {
	m.transcript.WriteString("\n" + safeTerminal(text) + "\n")
	m.updateHistory()
	m.history.GotoBottom()
}

func (m *chat) refreshMemory() {
	m.knowledge = nil
	if m.workspace == nil {
		return
	}
	project, err := memory.Local(m.workspace.Path(), m.scope())
	if err != nil {
		return
	}
	cfg, err := project.Load()
	if err != nil {
		m.memoryMessage("Configuración de memoria inválida · se continúa sin YTK")
		return
	}
	if cfg.Enabled {
		m.knowledge = memory.YTK{Config: cfg}
	}
}

func (m *chat) recall(limits *agent.Limits, task string) {
	// Fake echoes its input. Never copy private notes into that transcript.
	if _, fake := m.source.(provider.Fake); fake {
		return
	}
	connector := m.knowledge
	if connector != nil && m.workspace != nil {
		limits.Recall = func(ctx context.Context) (string, error) {
			return memory.Context(ctx, connector, task)
		}
	}
}

func (m *chat) beginMemory() tea.Cmd {
	op := m.memoryJob
	ctx, cancel := context.WithTimeout(m.ctx, 95*time.Second)
	op.cancel = cancel
	m.status = "YTK · procesando · Esc cancelar"
	return func() tea.Msg {
		defer cancel()
		result := op.work(ctx)
		result.op = op
		return result
	}
}

func (m *chat) confirmMemory(preview string, work func(context.Context) memoryResult) {
	m.memoryJob = &memoryOp{work: work}
	m.memoryMessage(preview + "\nCtrl+Y confirmar · Esc cancelar")
	m.status = "YTK · revisá la operación · Ctrl+Y confirmar · Esc cancelar"
}

func (m *chat) cancelMemory() {
	if job := m.memoryJob; job != nil {
		if job.cancel != nil {
			job.cancel()
			m.status = "Cancelando YTK…"
			return
		}
		m.memoryJob = nil
		m.status = "Operación YTK descartada"
	}
}

func (m *chat) memoryKey(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "esc", "ctrl+c", "ctrl+n":
		m.cancelMemory()
	case "ctrl+y":
		if m.memoryJob.cancel == nil {
			return m.beginMemory()
		}
	case "pgup", "pgdown":
		var cmd tea.Cmd
		m.history, cmd = m.history.Update(key)
		return cmd
	}
	return nil
}

func (m *chat) receiveMemory(r memoryResult) {
	if r.op == nil || m.memoryJob != r.op {
		return
	}
	m.memoryJob = nil
	if r.err != nil {
		m.status = "YTK · " + safeTerminal(r.err.Error())
		m.memoryMessage(m.status)
		m.refreshMemory()
		return
	}
	if r.proposal != nil {
		p := *r.proposal
		project, err := memory.Local(m.workspace.Path(), m.scope())
		if err != nil {
			m.status = err.Error()
			return
		}
		action := "Reutilizar"
		if p.Action == "create" {
			action = "Crear"
		}
		preview := fmt.Sprintf("Activar YTK para %s\nProyecto %s · área %s\n%s base %s\nEjecutable local %s\nSHA-256 %s\nConfirmá solo si confiás en este ejecutable. Las notas pertinentes podrán enviarse al modelo activo.", m.identity, p.Project, p.Area, action, p.Database, p.Binary, p.Hash)
		m.confirmMemory(preview, func(ctx context.Context) memoryResult {
			ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
			defer cancel()
			return memoryResult{message: "Memoria activada · /memory para ver las opciones", err: project.Enable(ctx, p)}
		})
		return
	}
	if r.link != "" {
		store, ok := m.store.(interface {
			LinkMemory(context.Context, string, string, string, string) error
		})
		ctx, cancel := context.WithTimeout(m.ctx, 2*time.Second)
		defer cancel()
		if !ok || store.LinkMemory(ctx, m.scope(), m.saved.ID, m.workspace.Path(), r.link) != nil {
			r.message += " · vínculo local pendiente, no repitas el guardado"
		} else {
			m.saved.ExternalID = r.link
		}
	}
	m.refreshMemory()
	m.memoryMessage(r.message)
	m.status = "YTK · operación completada"
}

func (m *chat) memoryCommand(arg string) tea.Cmd {
	m.input.Reset()
	if m.workspace == nil {
		m.status = "Primero habilitá /workspace RUTA"
		return nil
	}
	p, err := memory.Local(m.workspace.Path(), m.scope())
	if err != nil {
		m.status = err.Error()
		return nil
	}
	op, value, _ := strings.Cut(strings.TrimSpace(arg), " ")
	value = strings.TrimSpace(value)
	if op == "off" && value == "" {
		m.knowledge = nil
		if err := p.Disable(); err != nil {
			m.status = "Memoria desactivada solo en este chat · no se pudo guardar la preferencia"
			return nil
		}
		m.status = "Memoria desactivada · datos conservados"
		return nil
	}
	m.refreshMemory()
	connector := m.knowledge
	switch {
	case op == "install" && value == "":
		preview := fmt.Sprintf("Descargar YTK %s desde GitHub Releases · %s/%s\nVerificar firma y SHA-256 e instalar en %s\nLa instalación no activa la memoria.", memory.Version, runtime.GOOS, runtime.GOARCH, p.Managed())
		m.confirmMemory(preview, func(ctx context.Context) memoryResult {
			return memoryResult{message: "YTK instalado y verificado · usá /memory on", err: p.Install(ctx)}
		})
		return nil
	case op == "on" && value == "":
		m.memoryJob = &memoryOp{work: func(context.Context) memoryResult {
			proposal, err := p.Preview()
			return memoryResult{proposal: &proposal, err: err}
		}}
		return m.beginMemory()
	case op == "doctor" && value == "" && connector != nil:
		m.memoryJob = &memoryOp{work: func(ctx context.Context) memoryResult {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			return memoryResult{message: "YTK " + memory.Version + " · almacenamiento compatible", err: connector.Health(ctx)}
		}}
		return m.beginMemory()
	case op == "search" && value != "" && connector != nil:
		m.memoryJob = &memoryOp{work: func(ctx context.Context) memoryResult {
			rows, err := connector.Retrieve(ctx, value)
			var b strings.Builder
			fmt.Fprintf(&b, "YTK · %d resultados", len(rows))
			for _, row := range rows {
				fmt.Fprintf(&b, "\n[%s] %s\n%s", row.Type, row.Title, row.Content)
			}
			return memoryResult{message: b.String(), err: err}
		}}
		return m.beginMemory()
	case (op == "save" || op == "summary") && connector != nil:
		if m.saved.ID == "" || m.store == nil || m.readOnly || m.resumePending || m.recoveryData != "" {
			m.status = "Completá un turno en una sesión activa antes de guardar"
			return nil
		}
		ctx, cancel := context.WithTimeout(m.ctx, 2*time.Second)
		defer cancel()
		item, err := m.store.Load(ctx, m.scope(), m.saved.ID)
		if err != nil || item.State != "ready" || item.Workspace != m.workspace.Path() {
			m.status = "Se requiere una sesión lista en este proyecto"
			return nil
		}
		note := memory.Note{Session: item.ID, Type: "summary", Title: "Resumen de sesión", Content: value}
		if op == "save" {
			kind, rest, _ := strings.Cut(value, " ")
			title, content, _ := strings.Cut(rest, "|")
			note.Type, note.Title, note.Content = kind, strings.TrimSpace(title), strings.TrimSpace(content)
		}
		if err := note.Validate(); err != nil {
			m.status = err.Error()
			return nil
		}
		m.confirmMemory("Guardar en YTK · "+note.Type+"\n"+note.Title+"\n"+note.Content, func(ctx context.Context) memoryResult {
			id, err := connector.Save(ctx, note)
			return memoryResult{message: "Nota guardada en YTK", link: id, err: err}
		})
		return nil
	default:
		status := "Desactivada · /memory on detecta una instalación local"
		if connector != nil {
			status = "Activa · las notas pueden enviarse al modelo del perfil"
			if m.saved.ExternalID != "" {
				status += "\nÚltima sesión YTK vinculada: " + m.saved.ExternalID
			}
		}
		m.memoryMessage(memoryHelp + "\n" + status)
		m.status = "Memoria del proyecto"
		return nil
	}
}
