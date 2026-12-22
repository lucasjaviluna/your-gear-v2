package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/lucasjaviluna/your-gear-v2/internal/agent"
	"github.com/lucasjaviluna/your-gear-v2/internal/extensions"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
)

const mcpHelp = `/mcp list · definiciones del usuario
/mcp add ALIAS {"command":"/ruta/absoluta","args":[],"tools":["buscar"]}
/mcp doctor ALIAS · comprobar sin activar
/mcp on ALIAS · revisar y descubrir herramientas
/mcp tools · ver catálogo activo
/mcp off [ALIAS] · desactivar sin borrar
No incluyas secretos. Cada servidor es un programa local sin sandbox.`

const skillHelp = `/skills list · guías disponibles del proyecto y del usuario
/skills show project/NOMBRE · revisar SKILL.md
/skills on user/NOMBRE · revisar y activar una guía
/skills off · quitar la guía actual
La activación dura hasta cerrar o volver a conectar el workspace.`

type extensionJob struct {
	work      func(context.Context) extensionResult
	cancel    context.CancelFunc
	cancelled bool
}

type extensionResult struct {
	job     *extensionJob
	message string
	err     error
	apply   func(*chat)
}

type extensionState struct {
	servers map[string][]agent.RegisteredTool
	skill   extensions.Skill
	job     *extensionJob
}

func (m *chat) extensionPrompt(text string, work func(context.Context) extensionResult) {
	m.ext.job = &extensionJob{work: work}
	m.localNotice(text + "\nCtrl+Y confirmar · Esc cancelar · Re/Av Pág revisar")
	m.status = "Extensiones · Ctrl+Y confirmar · Esc cancelar"
}

func (m *chat) cancelExtension() {
	if job := m.ext.job; job != nil {
		job.cancelled = true
		if job.cancel != nil {
			job.cancel()
		}
		m.ext.job = nil
		m.status = "Operación de extensión cancelada"
	}
}

func (m *chat) extensionKey(key tea.KeyPressMsg) tea.Cmd {
	job := m.ext.job
	switch key.String() {
	case "esc", "ctrl+c", "ctrl+n":
		m.cancelExtension()
	case "pgup", "pgdown":
		var cmd tea.Cmd
		m.history, cmd = m.history.Update(key)
		return cmd
	case "ctrl+y":
		if job.cancel == nil {
			ctx, cancel := context.WithCancel(m.ctx)
			job.cancel = cancel
			m.status = "Extensiones · procesando · Esc cancelar"
			return func() tea.Msg {
				defer cancel()
				result := job.work(ctx)
				result.job = job
				return result
			}
		}
	}
	return nil
}

func (m *chat) extensionDone(r extensionResult) {
	if r.job == nil || r.job != m.ext.job || r.job.cancelled {
		return
	}
	m.ext.job = nil
	if r.err != nil {
		m.status = "Extensiones · " + safeTerminal(r.err.Error())
		m.localNotice(m.status)
		return
	}
	if r.apply != nil {
		r.apply(m)
	}
	m.status = "Extensiones · operación completada"
	m.localNotice(r.message)
}

func (m *chat) extensionCommand(command, arg string) {
	m.input.Reset()
	if m.workspace == nil || m.resumePending || m.readOnly || m.recoveryData != "" {
		m.status = "Habilitá el workspace y completá la recuperación antes de usar extensiones"
		return
	}
	catalog, err := extensions.Local(m.workspace.Path())
	if err != nil {
		m.status = err.Error()
		return
	}
	op, name, _ := strings.Cut(strings.TrimSpace(arg), " ")
	name = strings.TrimSpace(name)
	if command == "/skills" || command == "/skill" {
		m.skillCommand(catalog, op, name)
		return
	}
	switch op {
	case "", "list":
		names, err := catalog.Servers()
		if err != nil {
			m.status = "No se pudo leer el catálogo MCP"
			return
		}
		m.localNotice(mcpHelp + "\nDirectorio: " + catalog.ServerDir() + "\nConfigurados: " + strings.Join(names, ", ") + "\nActivos: " + strings.Join(slices.Sorted(maps.Keys(m.ext.servers)), ", "))
		m.status = "MCP · configuración local"
	case "add":
		alias, data, _ := strings.Cut(name, " ")
		if err := catalog.Add(alias, data); err != nil {
			m.status = safeTerminal(err.Error())
			return
		}
		m.status = "Configurado sin iniciar · /mcp on " + alias
	case "off":
		if name == "" {
			m.ext.servers = nil
		} else {
			delete(m.ext.servers, name)
		}
		m.status = "MCP · configuración conservada"
	case "tools":
		var names []string
		for _, tool := range m.ext.tools() {
			names = append(names, tool.Spec.Name+" · "+tool.Spec.Description)
		}
		m.localNotice(fmt.Sprintf("MCP · %d herramientas activas\n%s", len(names), strings.Join(names, "\n")))
	case "doctor", "on":
		s, err := catalog.Server(name)
		if err != nil {
			m.status = safeTerminal(err.Error())
			return
		}
		settings, _ := json.Marshal(s.Definition)
		preview := fmt.Sprintf("MCP · %s %s\n%s\nSHA-256 %s\nWorkspace %s\nIniciar el proceso ejecuta código local sin sandbox. Revisá también scripts y argumentos. El modelo podrá ver las descripciones y los esquemas al activar.", op, name, settings, s.Hash, s.Workspace)
		existing := len(m.ext.tools()) - len(m.ext.servers[name])
		m.extensionPrompt(preview, func(ctx context.Context) extensionResult {
			found, err := s.Discover(ctx)
			if err != nil {
				return extensionResult{err: err}
			}
			var names []string
			for _, tool := range found {
				names = append(names, tool.Spec.Name)
			}
			result := extensionResult{message: "MCP · " + name + " disponible · " + strings.Join(names, ", ")}
			if op == "on" {
				if existing+len(found) > 16 {
					return extensionResult{err: errors.New("máximo 16 herramientas MCP activas · ajustá tools")}
				}
				result.message += "\nActivado para este workspace · /mcp off " + name
				result.apply = func(chat *chat) {
					if chat.ext.servers == nil {
						chat.ext.servers = make(map[string][]agent.RegisteredTool)
					}
					chat.ext.servers[name] = found
				}
			}
			return result
		})
	default:
		m.localNotice(mcpHelp)
	}
}

func (m *chat) skillCommand(c extensions.Catalog, op, id string) {
	switch op {
	case "", "list":
		names, err := c.Skills()
		if err != nil {
			m.status = safeTerminal(err.Error())
			return
		}
		m.localNotice(skillHelp + "\nDisponibles: " + strings.Join(names, ", ") + "\nActiva: " + m.ext.skill.ID)
		m.status = "Skills · guías Markdown"
	case "off":
		m.ext.skill = extensions.Skill{}
		m.status = "Skill desactivada"
	case "show", "on":
		s, err := c.Skill(id)
		if err != nil {
			m.status = safeTerminal(err.Error())
			return
		}
		preview := fmt.Sprintf("Skill %s · %s\nSHA-256 %s\n%s\nFin de la guía · se enviará al modelo en turnos de este workspace.", s.ID, s.Path, s.Hash, s.Content)
		if op == "show" {
			m.localNotice(preview)
			return
		}
		m.extensionPrompt(preview, func(context.Context) extensionResult {
			if current, err := c.Skill(id); err != nil || current != s {
				return extensionResult{err: errors.New("la guía cambió · revisala otra vez")}
			}
			return extensionResult{message: "Skill activa · " + id, apply: func(chat *chat) { chat.ext.skill = s }}
		})
	default:
		m.localNotice(skillHelp)
	}
}

func (s extensionState) tools() []agent.RegisteredTool {
	var all []agent.RegisteredTool
	for _, name := range slices.Sorted(maps.Keys(s.servers)) {
		all = append(all, s.servers[name]...)
	}
	return all
}

func (m *chat) attachSkill(limits *agent.Limits) {
	s := m.ext.skill
	if s.ID == "" {
		return
	}
	catalog, err := extensions.Local(m.workspace.Path())
	if err == nil {
		if current, err := catalog.Skill(s.ID); err == nil && current == s {
			if _, echo := m.source.(provider.Fake); !echo {
				data, _ := json.Marshal([]string{s.ID, s.Content})
				limits.Skill = string(data)
			}
			return
		}
	}
	m.ext.skill = extensions.Skill{}
	m.localNotice("Skill modificada o ausente · se desactivó, usá /skills on para revisarla")
}
