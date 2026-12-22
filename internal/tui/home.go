package tui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasjaviluna/your-gear-v2/internal/auth"
	"github.com/lucasjaviluna/your-gear-v2/internal/provider"
	"github.com/lucasjaviluna/your-gear-v2/internal/session"
)

type HomeActions struct {
	List    func() ([]auth.Profile, error)
	Create  func(context.Context, string, string, string) (auth.Profile, error)
	Connect func(context.Context, auth.Profile, string, bool, bool, func(string) error) (provider.Streamer, string, error)
	Open    func(context.Context, auth.Profile) (provider.Streamer, string, error)
	Models  func(context.Context, auth.Profile) ([]string, error)
	Doctor  func(context.Context, auth.Profile, bool) (string, error)
	Logout  func(context.Context, auth.Profile) (string, error)
}

func RunHome(ctx context.Context, actions HomeActions, input io.Reader, output io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	store, err := session.OpenUser(ctx)
	if err != nil {
		return fmt.Errorf("no se pudo abrir la persistencia local: %w", err)
	}
	m := &home{ctx: ctx, actions: actions, width: 80, height: 24, store: store}
	program := tea.NewProgram(m, tea.WithContext(ctx), tea.WithoutSignalHandler(), tea.WithInput(input), tea.WithOutput(output))
	m.send = program.Send
	_, err = program.Run()
	cancel()
	if m.cancel != nil {
		m.cancel()
	}
	return closeAfterRun(m.chat, store, err)
}

type homePage uint8

const (
	profileList homePage = iota
	profileMenu
	modelList
	newAPI
	newPlan
	newAnthropic
	newOllama
	newGemini
	newOpenRouter
	apiSecret
	temporarySecret
)

type homeResult struct {
	id       uint64
	profiles []auth.Profile
	profile  *auth.Profile
	models   []string
	source   provider.Streamer
	status   string
	err      error
}

type browserNotice struct {
	id  uint64
	url string
}

type home struct {
	ctx           context.Context
	actions       HomeActions
	send          func(tea.Msg)
	page          homePage
	items         []auth.Profile
	profile       auth.Profile
	models        []string
	selected      int
	width, height int
	status, link  string
	field         textinput.Model
	id            string
	modelField    bool
	op            uint64
	cancel        context.CancelFunc
	chat          *chat
	store         *session.Store
	pendingCount  int
	recoveryIssue bool
}

func (m *home) Init() tea.Cmd {
	m.refreshPending()
	return m.refresh()
}

func (m *home) work(status string, task func(context.Context, uint64) homeResult) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	m.op++
	op := m.op
	m.status = status
	m.link = ""
	return func() tea.Msg {
		result := task(ctx, op)
		result.id = op
		return result
	}
}

func (m *home) refresh() tea.Cmd {
	return m.work("Leyendo perfiles…", func(context.Context, uint64) homeResult {
		profiles, err := m.actions.List()
		return homeResult{profiles: profiles, err: err}
	})
}

func (m *home) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = max(1, size.Width), max(1, size.Height)
		m.field.SetWidth(max(1, m.width-3))
	}
	if m.chat != nil {
		if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+b" {
			if m.chat.ext.job != nil {
				m.chat.cancelExtension()
				return m, nil
			}
			if m.chat.memoryJob != nil {
				m.chat.cancelMemory()
				return m, nil
			}
			m.chat.dismissReview()
			if (m.chat.workspaceTurn || m.chat.store != nil) && m.chat.cancel != nil {
				m.chat.requestCancel()
				return m, nil
			}
			m.chat.endTurn("Cancelado")
			m.chat = nil
			m.refreshPending()
			m.status = ""
			return m, nil
		}
		_, cmd := m.chat.Update(msg)
		return m, cmd
	}

	switch msg := msg.(type) {
	case browserNotice:
		if m.cancel != nil && msg.id == m.op {
			m.link = msg.url
		}
	case homeResult:
		if m.cancel == nil || msg.id != m.op {
			break
		}
		m.cancel()
		m.cancel = nil
		m.link = ""
		m.status = safeLine(msg.status)
		if msg.err != nil {
			m.status = safeLine(msg.err.Error())
			break
		}
		switch {
		case msg.source != nil:
			return m, m.openChat(msg.source, m.status, true)
		case msg.profile != nil:
			m.profile = *msg.profile
			m.page, m.selected = profileMenu, 0
		case msg.models != nil:
			m.models = msg.models
			m.page, m.selected = modelList, 0
		case m.page == profileList:
			m.items = msg.profiles
			m.selected = min(m.selected, len(m.items)+6)
		}
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			if m.cancel != nil {
				m.cancel()
			}
			m.field.Reset()
			return m, tea.Quit
		case "esc":
			if m.cancel != nil {
				m.cancel()
				m.cancel = nil
				m.link = ""
				m.status = "Operación cancelada."
				break
			}
			m.field.Reset()
			switch m.page {
			case profileMenu, newAPI, newPlan, newAnthropic, newOllama, newGemini, newOpenRouter:
				m.page, m.selected = profileList, 0
				return m, m.refresh()
			case modelList, apiSecret, temporarySecret:
				m.page, m.selected = profileMenu, 0
				m.status = ""
			}
		default:
			if m.cancel != nil {
				break
			}
			if m.page >= newAPI {
				if msg.String() == "enter" {
					return m, m.submit()
				}
				var cmd tea.Cmd
				m.field, cmd = m.field.Update(msg)
				return m, cmd
			}
			switch msg.String() {
			case "up":
				m.selected = max(0, m.selected-1)
			case "down":
				m.selected = min(len(m.options())-1, m.selected+1)
			case "enter":
				return m, m.choose()
			case "r":
				if m.page == profileList {
					m.refreshPending()
					return m, m.refresh()
				}
			}
		}
	case tea.PasteMsg:
		if m.cancel == nil && m.page >= newAPI {
			var cmd tea.Cmd
			m.field, cmd = m.field.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m *home) openChat(source provider.Streamer, identity string, usage bool) tea.Cmd {
	m.chat = newChat(m.ctx, source)
	if m.store != nil {
		m.chat.store = m.store
	}
	m.chat.identity, m.chat.reportUsage = identity, usage
	m.chat.backToHome = true
	m.chat.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	return m.chat.Init()
}

func (m *home) options() []string {
	switch m.page {
	case profileList:
		items := []string{"Conversar con el simulador", "Crear perfil de API key", "Crear perfil de ChatGPT"}
		for _, p := range m.items {
			items = append(items, p.ID+" · "+p.Provider+" · "+p.Mode+" "+p.Model)
		}
		return append(items, "Crear perfil Anthropic", "Crear perfil Ollama local", "Crear perfil Gemini", "Crear perfil OpenRouter")
	case profileMenu:
		if m.profile.Mode == auth.LocalMode {
			return []string{"Conversar con modelo configurado", "Elegir modelo local", "Diagnóstico local", "Verificar servicio y modelo"}
		}
		if m.profile.Mode == auth.ChatGPTMode {
			return []string{"Elegir modelo y conversar", "Conectar en el navegador", "Solicitar permiso del plan", "Diagnóstico local", "Diagnóstico en línea", "Cerrar sesión"}
		}
		items := []string{"Conversar con la API key guardada", "Guardar o cambiar API key", "Conversar con API key efímera", "Diagnóstico local", "Diagnóstico en línea", "Cerrar sesión"}
		if m.profile.Provider == auth.AnthropicProvider || m.profile.Provider == auth.GeminiProvider || m.profile.Provider == auth.OpenRouterProvider {
			items = append(items, "Elegir modelo del catálogo")
		}
		return items
	case modelList:
		return m.models
	}
	return nil
}

func (m *home) choose() tea.Cmd {
	m.status = ""
	switch m.page {
	case profileList:
		switch m.selected {
		case 0:
			return m.openChat(provider.Fake{Delay: 400 * time.Millisecond}, "Proveedor simulado", false)
		case 1:
			return m.edit(newAPI, false)
		case 2:
			return m.edit(newPlan, false)
		default:
			index := m.selected - 3
			if index == len(m.items) {
				return m.edit(newAnthropic, false)
			}
			if index == len(m.items)+1 {
				return m.edit(newOllama, false)
			}
			if index == len(m.items)+2 {
				return m.edit(newGemini, false)
			}
			if index == len(m.items)+3 {
				return m.edit(newOpenRouter, false)
			}
			m.profile = m.items[index]
			m.page, m.selected = profileMenu, 0
		}
	case modelList:
		p := m.profile
		p.Model = m.models[m.selected]
		return m.openProfile(p)
	case profileMenu:
		p := m.profile
		plan := p.Mode == auth.ChatGPTMode
		if p.Mode == auth.LocalMode {
			switch m.selected {
			case 0:
				return m.openProfile(p)
			case 1:
				return m.work("Consultando modelos locales…", func(ctx context.Context, _ uint64) homeResult {
					models, err := m.actions.Models(ctx, p)
					return homeResult{models: models, err: err}
				})
			case 2, 3:
				online := m.selected == 3
				return m.work("Verificando Ollama…", func(ctx context.Context, _ uint64) homeResult {
					status, err := m.actions.Doctor(ctx, p, online)
					return homeResult{status: status, err: err}
				})
			}
			return nil
		}
		switch m.selected {
		case 0:
			if !plan {
				return m.openProfile(p)
			}
			return m.work("Consultando modelos…", func(ctx context.Context, _ uint64) homeResult {
				models, err := m.actions.Models(ctx, p)
				return homeResult{models: models, err: err}
			})
		case 1, 2:
			if plan {
				return m.connect(p, "", false, m.selected == 2)
			}
			if m.selected == 2 {
				return m.edit(temporarySecret, true)
			}
			return m.edit(apiSecret, true)
		case 3, 4:
			online := m.selected == 4
			return m.work("Verificando conexión…", func(ctx context.Context, _ uint64) homeResult {
				status, err := m.actions.Doctor(ctx, p, online)
				return homeResult{status: status, err: err}
			})
		case 6:
			if p.Provider == auth.AnthropicProvider || p.Provider == auth.GeminiProvider || p.Provider == auth.OpenRouterProvider {
				return m.work("Consultando modelos…", func(ctx context.Context, _ uint64) homeResult {
					models, err := m.actions.Models(ctx, p)
					return homeResult{models: models, err: err}
				})
			}
		case 5:
			return m.work("Cerrando sesión…", func(ctx context.Context, _ uint64) homeResult {
				status, err := m.actions.Logout(ctx, p)
				return homeResult{status: status, err: err}
			})
		}
	}
	return nil
}

func (m *home) edit(page homePage, secret bool) tea.Cmd {
	m.page, m.modelField = page, false
	m.field = textinput.New()
	m.field.SetVirtualCursor(false)
	m.field.SetWidth(max(1, m.width-3))
	m.field.CharLimit = 200
	if secret {
		m.field.EchoMode = textinput.EchoPassword
		m.field.CharLimit = 2049
	}
	return m.field.Focus()
}

func (m *home) submit() tea.Cmd {
	value := strings.TrimSpace(m.field.Value())
	if value == "" {
		return nil
	}
	if m.page == apiSecret || m.page == temporarySecret {
		ephemeral := m.page == temporarySecret
		m.field.Reset()
		m.page = profileMenu
		return m.connect(m.profile, value, ephemeral, false)
	}
	if (m.page == newAPI || m.page == newAnthropic || m.page == newOllama || m.page == newGemini || m.page == newOpenRouter) && !m.modelField {
		m.id, m.modelField = value, true
		m.field.Reset()
		return nil
	}
	id, model, mode := value, "", auth.ChatGPTMode
	switch m.page {
	case newAPI:
		id, model, mode = m.id, value, auth.APIKeyMode
	case newAnthropic:
		id, model, mode = m.id, value, auth.AnthropicProvider
	case newOllama:
		id, model, mode = m.id, value, auth.OllamaProvider
	case newGemini:
		id, model, mode = m.id, value, auth.GeminiProvider
	case newOpenRouter:
		id, model, mode = m.id, value, auth.OpenRouterProvider
	}
	return m.work("Creando perfil…", func(ctx context.Context, _ uint64) homeResult {
		p, err := m.actions.Create(ctx, id, model, mode)
		return homeResult{profile: &p, err: err}
	})
}

func (m *home) openProfile(p auth.Profile) tea.Cmd {
	return m.work("Abriendo perfil…", func(ctx context.Context, _ uint64) homeResult {
		source, identity, err := m.actions.Open(ctx, p)
		return homeResult{source: source, status: identity, err: err}
	})
}

func (m *home) connect(p auth.Profile, key string, ephemeral, consent bool) tea.Cmd {
	status := "Validando API key…"
	if p.Mode == auth.ChatGPTMode {
		status = "Esperando autorización de ChatGPT · Esc cancela"
	}
	return m.work(status, func(ctx context.Context, id uint64) homeResult {
		source, message, err := m.actions.Connect(ctx, p, key, ephemeral, consent, func(url string) error {
			if m.send != nil {
				m.send(browserNotice{id: id, url: url})
			}
			return ctx.Err()
		})
		return homeResult{source: source, status: message, err: err}
	})
}

func (m *home) View() tea.View {
	if m.chat != nil {
		return m.chat.View()
	}
	lines := []string{"Your Gear · Perfiles"}
	if m.pendingCount > 0 {
		lines = append(lines, fmt.Sprintf("! Recovery Center: %d sesiones pendientes", m.pendingCount), "Elegí el perfil/modelo original para recuperar o iniciá otro chat.")
	} else if m.recoveryIssue {
		lines = append(lines, "! No se pudo consultar las sesiones pendientes")
	}
	var cursor *tea.Cursor
	if m.page == profileMenu || m.page == modelList || m.page >= apiSecret {
		lines = append(lines, m.profile.ID+" · "+m.profile.Provider+" · "+m.profile.Mode+" "+m.profile.Model)
	}
	if m.status != "" {
		lines = append(lines, ansi.Wrap(m.status, m.width, ""))
	}
	if m.link != "" {
		lines = append(lines, ansi.Wrap("Si el navegador no se abre, copiá este enlace:", m.width, ""), ansi.Hardwrap(m.link, m.width, true))
	}
	if m.cancel == nil && m.page >= newAPI {
		label := "Nombre del perfil"
		if m.modelField {
			label = "Identificador exacto del modelo"
		}
		if m.page >= apiSecret {
			label = "API key (entrada oculta)"
		}
		lines = append(lines, label)
		if cursor = m.field.Cursor(); cursor != nil {
			cursor.Position.Y += strings.Count(strings.Join(lines, "\n"), "\n") + 1
		}
		lines = append(lines, m.field.View())
	} else if m.cancel == nil {
		items := m.options()
		rows := max(1, m.height-len(lines)-2)
		start := max(0, m.selected-rows+1)
		for i := start; i < min(len(items), start+rows); i++ {
			prefix := "  "
			if i == m.selected {
				prefix = "> "
			}
			lines = append(lines, prefix+items[i])
		}
	}
	footer := "↑/↓ elegir · Enter abrir · Esc volver · Ctrl+C salir"
	if m.page == profileList {
		footer = "↑/↓ elegir · Enter abrir · R actualizar · Ctrl+C salir"
	}
	if m.cancel != nil {
		footer = "Esc cancelar · Ctrl+C salir"
	}
	lines = append(lines, footer)
	for i, line := range lines {
		if !strings.ContainsRune(line, '\n') {
			lines[i] = ansi.Truncate(line, m.width, "…")
		}
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.Cursor = cursor
	view.AltScreen = true
	return view
}

func safeLine(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, value)
}

func (m *home) refreshPending() {
	if m.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(m.ctx, 3*time.Second)
	defer cancel()
	count, err := m.store.PendingCount(ctx)
	m.pendingCount, m.recoveryIssue = count, err != nil
}
