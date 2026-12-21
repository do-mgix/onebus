package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/onebus/onebus/internal/location"
	"github.com/onebus/onebus/internal/providers"
)

// Screen representa os estados principais da aplicação (com 2b para Agendar).
type Screen int

const (
	ScreenMenu Screen = iota
	ScreenOrder
	ScreenSchedule // Tela 2b: Agendar ônibus
	ScreenFocused
)

type editTarget int

const (
	editNone editTarget = iota
	editLocal
	editDest
	editWhen
)

type tickMsg time.Time

type liveStatusMsg struct {
	status providers.LiveStatus
	err    error
}

type gpsRefreshMsg struct {
	point     location.Point
	fromCache bool
	scheduled bool
	err       error
}

// Model concentra o estado da TUI Bubble Tea.
type Model struct {
	provider providers.TransitProvider
	locRes   *location.Resolver
	current  location.Point

	screen Screen
	width  int
	height int
	now       time.Time
	errMsg    string
	statusMsg string

	// Tela 1: Menu Principal
	menuCursor int

	// Estado compartilhado de edição inline (Telas 2 e 2b)
	edit        editTarget
	localInput  textinput.Model
	destInput   textinput.Model
	schedWhenIn textinput.Model

	// Origem/destino/rotas ativos
	suggestions []providers.Place
	originPlace providers.Place
	destPlace   providers.Place
	routes      []providers.RouteOption
	routeCursor int

	// Tela 2b: Agendar ônibus (futuro)
	schedWhen time.Time

	// Tela 3: Focused View
	previousScreen Screen
	selectedRoute  providers.RouteOption
	liveStatus     providers.LiveStatus
	transitionText string
	lastRefresh    time.Time
	showFlash      bool
	flashTicks     int
}

// NewModel cria o estado inicial da interface.
func NewModel(p providers.TransitProvider, locRes *location.Resolver, initial location.Point) Model {
	localIn := newCompactInput("ex.: Savassi (vazio = recarregar GPS)")
	destIn := newCompactInput("ex.: Savassi, Eldorado, Confins...")
	sWhenIn := newCompactInput("ex.: 14:30 ou 21/12 14:30")

	now := time.Now()
	defaultWhen := roundUpHour(now.Add(1 * time.Hour))

	var origin providers.Place
	if initial.IsDefined() {
		origin = pointToPlace(initial)
	}

	return Model{
		provider:    p,
		locRes:      locRes,
		current:     initial,
		screen:      ScreenMenu,
		width:       52,
		height:      24,
		now:         now,
		localInput:  localIn,
		destInput:   destIn,
		schedWhenIn: sWhenIn,
		schedWhen:   defaultWhen,
		originPlace: origin,
	}
}

func pointToPlace(p location.Point) providers.Place {
	if !p.IsDefined() {
		return providers.Place{}
	}
	id := "current"
	if p.Source == location.SourceManual || p.Source == location.SourceLastOrigin {
		id = "manual"
	}
	return providers.Place{
		ID:   id,
		Name: p.DisplayLabel(),
		Lat:  p.Lat,
		Lon:  p.Lon,
	}
}

func newCompactInput(placeholder string) textinput.Model {
	in := textinput.New()
	in.Placeholder = placeholder
	in.CharLimit = 80
	in.Width = 36
	return in
}

func (m Model) Init() tea.Cmd {
	return tickEverySecond()
}

func tickEverySecond() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		inputW := msg.Width - 6
		if inputW < 20 {
			inputW = 20
		}
		if inputW > 56 {
			inputW = 56
		}
		m.localInput.Width = inputW
		m.destInput.Width = inputW
		m.schedWhenIn.Width = inputW
		return m, nil

	case tickMsg:
		m.now = time.Time(msg)
		if m.screen == ScreenFocused && m.showFlash {
			m.flashTicks--
			if m.flashTicks <= 0 {
				m.showFlash = false
			}
		}
		return m, tickEverySecond()

	case liveStatusMsg:
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.liveStatus = msg.status
		m.lastRefresh = msg.status.UpdatedAt
		m.errMsg = ""
		return m, nil

	case gpsRefreshMsg:
		m.now = time.Now()
		if msg.err != nil {
			m.statusMsg = ""
			m.errMsg = "Falha ao ler GPS"
			return m, nil
		}
		m.applyGPSPoint(msg.point, msg.scheduled)
		m.errMsg = ""
		if msg.fromCache {
			m.statusMsg = "GPS recarregado (cache)"
		} else {
			m.statusMsg = "GPS atualizado"
		}
		return m, nil

	case tea.KeyMsg:
		// Saída imediata com Ctrl+C em qualquer tela.
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.errMsg = ""
		m.statusMsg = ""
		switch m.screen {
		case ScreenMenu:
			return m.updateMenu(msg)
		case ScreenOrder:
			return m.updateRouteScreen(msg, false)
		case ScreenSchedule:
			return m.updateRouteScreen(msg, true)
		case ScreenFocused:
			return m.updateFocused(msg)
		}
	}

	return m, nil
}

func (m Model) updateMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		return m, tea.Quit
	case "j", "down", "k", "up":
		m.menuCursor = (m.menuCursor + 1) % 2
	case "1":
		return m.openOrder()
	case "2":
		return m.openSchedule()
	case "enter":
		if m.menuCursor == 0 {
			return m.openOrder()
		}
		return m.openSchedule()
	}
	return m, nil
}

func (m Model) openOrder() (tea.Model, tea.Cmd) {
	m.refreshCurrentLocation()
	m.screen = ScreenOrder
	m.routes = nil
	m.routeCursor = 0
	m.destPlace = providers.Place{}
	m.blurAllInputs()
	if !m.current.IsDefined() {
		return m.startEditLocal()
	}
	return m.startEditDest()
}

func (m Model) openSchedule() (tea.Model, tea.Cmd) {
	m.refreshCurrentLocation()
	m.screen = ScreenSchedule
	m.routes = nil
	m.routeCursor = 0
	m.destPlace = providers.Place{}
	m.schedWhenIn.SetValue(m.schedWhen.Format("02/01 15:04"))
	m.blurAllInputs()
	if !m.current.IsDefined() {
		return m.startEditLocal()
	}
	return m.startEditDest()
}

func (m *Model) blurAllInputs() {
	m.localInput.Blur()
	m.destInput.Blur()
	m.schedWhenIn.Blur()
}

func (m Model) startEditLocal() (tea.Model, tea.Cmd) {
	m.blurAllInputs()
	m.edit = editLocal
	m.localInput.SetValue("")
	if m.current.IsDefined() {
		m.localInput.Placeholder = fmt.Sprintf("atual: %s (vazio = recarregar GPS)", m.current.DisplayLabel())
	} else {
		m.localInput.Placeholder = "digite o local ou vazio para ler GPS"
	}
	m.localInput.Focus()
	m.updateSuggestions("")
	return m, textinput.Blink
}

func (m Model) startEditDest() (tea.Model, tea.Cmd) {
	m.blurAllInputs()
	m.edit = editDest
	m.destInput.SetValue("")
	if m.destPlace.Name != "" {
		m.destInput.Placeholder = fmt.Sprintf("atual: %s", m.destPlace.Name)
	} else {
		m.destInput.Placeholder = "ex.: Savassi, Eldorado, Confins..."
	}
	m.destInput.Focus()
	m.updateSuggestions("")
	return m, textinput.Blink
}

func (m Model) startEditWhen() (tea.Model, tea.Cmd) {
	m.blurAllInputs()
	m.edit = editWhen
	m.schedWhenIn.SetValue(m.schedWhen.Format("02/01 15:04"))
	m.schedWhenIn.Focus()
	return m, textinput.Blink
}

func (m Model) updateRouteScreen(msg tea.KeyMsg, scheduled bool) (tea.Model, tea.Cmd) {
	transition := "PEDINDO ÔNIBUS"
	if scheduled {
		transition = "ROTA SELECIONADA"
	}

	switch m.edit {
	case editLocal:
		return m.handleEditLocal(msg, scheduled)
	case editDest:
		return m.handleEditDest(msg, scheduled)
	case editWhen:
		return m.handleEditWhen(msg, scheduled)
	}

	// Modo normal: navegação nas rotas e atalhos L / D / g / h
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "esc":
		m.screen = ScreenMenu
		return m, nil
	case "l", "L":
		return m.startEditLocal()
	case "d", "D", "e":
		return m.startEditDest()
	case "h", "H", "t":
		if scheduled {
			return m.startEditWhen()
		}
	case "g", "G", "r":
		return m.triggerGPSRefresh(scheduled)
	case "j", "down":
		if len(m.routes) > 0 {
			m.routeCursor = (m.routeCursor + 1) % len(m.routes)
		}
	case "k", "up":
		if len(m.routes) > 0 {
			m.routeCursor = (m.routeCursor - 1 + len(m.routes)) % len(m.routes)
		}
	case "enter":
		if !m.validateReadyForFocus() {
			return m, nil
		}
		if len(m.routes) > 0 {
			return m.openFocused(m.routes[m.routeCursor], transition)
		}
		m.errMsg = "Nenhuma rota disponível para confirmar."
	default:
		if idx, err := strconv.Atoi(msg.String()); err == nil && idx >= 1 && idx <= len(m.routes) {
			if !m.validateReadyForFocus() {
				return m, nil
			}
			m.routeCursor = idx - 1
			return m.openFocused(m.routes[m.routeCursor], transition)
		}
	}
	return m, nil
}

func (m Model) handleEditLocal(msg tea.KeyMsg, scheduled bool) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.edit = editNone
		m.localInput.Blur()
		return m, nil
	case "enter":
		raw := strings.TrimSpace(m.localInput.Value())
		if raw == "" {
			// Enter com campo vazio recarrega o GPS do arquivo do Termux.
			if m.locRes == nil {
				m.errMsg = "Arquivo GPS não disponível."
				return m, nil
			}
			pt, err := m.locRes.ReadGPSFile()
			if err != nil {
				m.errMsg = "GPS não encontrado em location.json."
				return m, nil
			}
			m.current = pt
			m.originPlace = pointToPlace(pt)
		} else {
			orig, err := m.provider.ResolvePlace(context.Background(), raw, m.referencePoint())
			if err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
			now := m.now
			if now.IsZero() {
				now = time.Now()
			}
			m.current = location.Point{
				Lat:       orig.Lat,
				Lon:       orig.Lon,
				Label:     orig.Name,
				Source:    location.SourceManual,
				UpdatedAt: now,
			}
			m.originPlace = orig
			if m.locRes != nil {
				_ = m.locRes.SaveManual(m.current)
			}
		}

		m.edit = editNone
		m.localInput.Blur()
		if m.destPlace.Name != "" {
			m.recalculateRoutes(scheduled)
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.localInput, cmd = m.localInput.Update(msg)
	m.updateSuggestions(m.localInput.Value())
	return m, cmd
}

func (m Model) handleEditDest(msg tea.KeyMsg, scheduled bool) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.edit = editNone
		m.destInput.Blur()
		return m, nil
	case "enter":
		raw := strings.TrimSpace(m.destInput.Value())
		if raw == "" {
			m.errMsg = "Digite um destino antes de confirmar."
			return m, nil
		}
		dest, err := m.provider.ResolvePlace(context.Background(), raw, m.referencePoint())
		if err != nil {
			m.errMsg = err.Error()
			return m, nil
		}
		m.destPlace = dest
		m.edit = editNone
		m.destInput.Blur()
		if m.current.IsDefined() && m.originPlace.Name != "" {
			m.recalculateRoutes(scheduled)
		} else {
			m.errMsg = "Defina o local atual (L) para buscar rotas."
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.destInput, cmd = m.destInput.Update(msg)
	m.updateSuggestions(m.destInput.Value())
	return m, cmd
}

func (m Model) handleEditWhen(msg tea.KeyMsg, scheduled bool) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.edit = editNone
		m.schedWhenIn.Blur()
		return m, nil
	case "enter":
		parsed, err := parseScheduleTime(m.schedWhenIn.Value(), time.Now())
		if err != nil {
			m.errMsg = err.Error()
			return m, nil
		}
		m.schedWhen = parsed
		m.edit = editNone
		m.schedWhenIn.Blur()
		if m.current.IsDefined() && m.originPlace.Name != "" && m.destPlace.Name != "" {
			m.recalculateRoutes(scheduled)
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.schedWhenIn, cmd = m.schedWhenIn.Update(msg)
	return m, cmd
}

func (m Model) triggerGPSRefresh(scheduled bool) (tea.Model, tea.Cmd) {
	if m.locRes == nil {
		m.statusMsg = ""
		m.errMsg = "Falha ao ler GPS"
		return m, nil
	}
	if !m.locRes.HasLocationCmd() {
		m.reloadGPSFromDisk(scheduled)
		return m, nil
	}
	m.errMsg = ""
	m.statusMsg = "Atualizando GPS..."
	res := m.locRes
	return m, func() tea.Msg {
		pt, err := res.FetchRemoteGPS(context.Background())
		if err == nil {
			return gpsRefreshMsg{
				point:     pt,
				fromCache: false,
				scheduled: scheduled,
			}
		}
		cached, cacheErr := res.ReadGPSFile()
		if cacheErr != nil {
			return gpsRefreshMsg{
				scheduled: scheduled,
				err:       err,
			}
		}
		return gpsRefreshMsg{
			point:     cached,
			fromCache: true,
			scheduled: scheduled,
		}
	}
}

func (m *Model) reloadGPSFromDisk(scheduled bool) {
	m.now = time.Now()
	if m.locRes == nil {
		m.statusMsg = ""
		m.errMsg = "Falha ao ler GPS"
		return
	}
	pt, err := m.locRes.ReadGPSFile()
	if err != nil {
		m.statusMsg = ""
		m.errMsg = "Falha ao ler GPS"
		return
	}
	m.applyGPSPoint(pt, scheduled)
	m.errMsg = ""
	m.statusMsg = "GPS recarregado (cache)"
}

func (m *Model) applyGPSPoint(pt location.Point, scheduled bool) {
	if m.locRes != nil {
		_ = m.locRes.ClearManual()
	}
	m.current = pt
	m.originPlace = pointToPlace(pt)
	if m.destPlace.Name != "" {
		m.recalculateRoutes(scheduled)
	}
}

func (m *Model) recalculateRoutes(scheduled bool) {
	if !m.current.IsDefined() || m.originPlace.Name == "" || m.destPlace.Name == "" {
		m.routes = nil
		return
	}
	departAt := time.Now()
	if scheduled {
		departAt = m.schedWhen
	}
	routes, err := m.provider.FindRoutes(context.Background(), providers.RouteQuery{
		Origin:      m.originPlace,
		Destination: m.destPlace,
		DepartureAt: departAt,
		Scheduled:   scheduled,
		MaxOptions:  5,
	})
	if err != nil {
		m.errMsg = err.Error()
		m.routes = nil
		return
	}
	m.routes = routes
	m.routeCursor = 0
}

func (m *Model) validateReadyForFocus() bool {
	if !m.current.IsDefined() || m.originPlace.Name == "" {
		m.errMsg = "Local atual inválido ou não definido. Pressione L."
		return false
	}
	if m.destPlace.Name == "" || m.destPlace.ID == "" {
		m.errMsg = "Destino inválido ou não definido. Pressione D."
		return false
	}
	return true
}

func (m Model) referencePoint() location.Point {
	if m.current.IsDefined() {
		return m.current
	}
	return location.DefaultPoint
}

func (m Model) openFocused(opt providers.RouteOption, transition string) (tea.Model, tea.Cmd) {
	m.previousScreen = m.screen
	m.selectedRoute = opt
	m.screen = ScreenFocused
	m.transitionText = transition
	m.showFlash = true
	m.flashTicks = 2

	status, err := m.provider.GetLiveStatus(context.Background(), opt)
	if err != nil {
		m.errMsg = err.Error()
		m.liveStatus = providers.LiveStatus{
			Option:          opt,
			StatusLabel:     "Acompanhando",
			NextDepartureAt: opt.DepartAt,
			BoardingStop:    opt.FirstStop(),
			UpdatedAt:       time.Now(),
		}
	} else {
		m.liveStatus = status
		m.lastRefresh = status.UpdatedAt
	}
	return m, nil
}

func (m Model) updateFocused(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "b", "esc":
		m.screen = m.previousScreen
		return m, nil
	case "m":
		m.screen = ScreenMenu
		return m, nil
	case "r":
		opt := m.selectedRoute
		provider := m.provider
		return m, func() tea.Msg {
			st, err := provider.GetLiveStatus(context.Background(), opt)
			return liveStatusMsg{status: st, err: err}
		}
	}
	return m, nil
}

func (m *Model) refreshCurrentLocation() {
	if m.locRes == nil {
		return
	}
	p, err := m.locRes.Current()
	if err != nil {
		return
	}
	m.current = p
	m.originPlace = pointToPlace(p)
}

func (m *Model) updateSuggestions(query string) {
	sug, err := m.provider.SuggestPlaces(context.Background(), query, m.referencePoint(), 4)
	if err != nil {
		m.suggestions = nil
		return
	}
	m.suggestions = sug
}

// parseScheduleTime aceita "HH:MM", "DD/MM HH:MM", "hoje HH:MM" ou "amanha HH:MM".
func parseScheduleTime(raw string, now time.Time) (time.Time, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return roundUpHour(now.Add(1 * time.Hour)), nil
	}
	s = strings.ReplaceAll(s, "amanhã", "amanha")

	if strings.HasPrefix(s, "hoje ") {
		t, err := time.ParseInLocation("15:04", strings.TrimSpace(strings.TrimPrefix(s, "hoje ")), now.Location())
		if err != nil {
			return time.Time{}, fmt.Errorf("horário inválido: use HH:MM ou DD/MM HH:MM")
		}
		return time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location()), nil
	}
	if strings.HasPrefix(s, "amanha ") {
		t, err := time.ParseInLocation("15:04", strings.TrimSpace(strings.TrimPrefix(s, "amanha ")), now.Location())
		if err != nil {
			return time.Time{}, fmt.Errorf("horário inválido: use HH:MM ou DD/MM HH:MM")
		}
		next := now.AddDate(0, 0, 1)
		return time.Date(next.Year(), next.Month(), next.Day(), t.Hour(), t.Minute(), 0, 0, now.Location()), nil
	}
	if len(s) == 5 && strings.Contains(s, ":") {
		t, err := time.ParseInLocation("15:04", s, now.Location())
		if err != nil {
			return time.Time{}, fmt.Errorf("horário inválido: use HH:MM (ex.: 14:30)")
		}
		res := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
		if res.Before(now) {
			res = res.AddDate(0, 0, 1)
		}
		return res, nil
	}
	if t, err := time.ParseInLocation("02/01 15:04", s, now.Location()); err == nil {
		res := time.Date(now.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
		if res.Before(now.Add(-24 * time.Hour)) {
			res = res.AddDate(1, 0, 0)
		}
		return res, nil
	}
	return time.Time{}, fmt.Errorf("formato inválido: use 14:30, 21/12 14:30 ou amanha 07:30")
}

func roundUpHour(t time.Time) time.Time {
	if t.Minute() == 0 && t.Second() == 0 {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location()).Add(time.Hour)
}
