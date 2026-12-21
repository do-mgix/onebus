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

// Screen representa os 3 estados principais da aplicação (com 2b para Agendar).
type Screen int

const (
	ScreenMenu Screen = iota
	ScreenOrder
	ScreenSchedule // Tela 2b: Agendar ônibus
	ScreenFocused
)

type orderStep int

const (
	orderInputDest orderStep = iota
	orderSelectRoute
)

type scheduleStep int

const (
	schedInputOrigin scheduleStep = iota
	schedInputDest
	schedInputWhen
	schedSelectRoute
)

type tickMsg time.Time

type liveStatusMsg struct {
	status providers.LiveStatus
	err    error
}

// Model concentra o estado da TUI Bubble Tea.
type Model struct {
	provider providers.TransitProvider
	locRes   *location.Resolver
	current  location.Point

	screen Screen
	width  int
	height int
	now    time.Time
	errMsg string

	// Tela 1: Menu Principal
	menuCursor int

	// Tela 2: Pedir ônibus (tempo real)
	orderStep   orderStep
	destInput   textinput.Model
	suggestions []providers.Place
	originPlace providers.Place
	destPlace   providers.Place
	routes      []providers.RouteOption
	routeCursor int

	// Tela 2b: Agendar ônibus (futuro)
	schedStep       scheduleStep
	schedOriginIn   textinput.Model
	schedDestIn     textinput.Model
	schedWhenIn     textinput.Model
	schedWhen       time.Time
	schedOriginText string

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
	destIn := newCompactInput("ex.: Savassi, Eldorado, Confins...")
	sOrigIn := newCompactInput("Enter para usar local atual")
	sDestIn := newCompactInput("ex.: Shopping Contagem, UFMG...")
	sWhenIn := newCompactInput("ex.: 14:30 ou 21/12 14:30")

	now := time.Now()
	defaultWhen := roundUpHour(now.Add(1 * time.Hour))

	return Model{
		provider:      p,
		locRes:        locRes,
		current:       initial,
		screen:        ScreenMenu,
		width:         52,
		height:        24,
		now:           now,
		destInput:     destIn,
		schedOriginIn: sOrigIn,
		schedDestIn:   sDestIn,
		schedWhenIn:   sWhenIn,
		schedWhen:     defaultWhen,
		originPlace: providers.Place{
			ID:   "current",
			Name: initial.DisplayLabel(),
			Lat:  initial.Lat,
			Lon:  initial.Lon,
		},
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
		m.destInput.Width = inputW
		m.schedOriginIn.Width = inputW
		m.schedDestIn.Width = inputW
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

	case tea.KeyMsg:
		// Saída imediata com Ctrl+C em qualquer tela.
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.errMsg = ""
		switch m.screen {
		case ScreenMenu:
			return m.updateMenu(msg)
		case ScreenOrder:
			return m.updateOrder(msg)
		case ScreenSchedule:
			return m.updateSchedule(msg)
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
	case "j", "down":
		m.menuCursor = (m.menuCursor + 1) % 2
	case "k", "up":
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
	m.orderStep = orderInputDest
	m.routes = nil
	m.routeCursor = 0
	m.destPlace = providers.Place{}
	m.destInput.SetValue("")
	m.destInput.Focus()
	m.updateSuggestions("")
	return m, textinput.Blink
}

func (m Model) openSchedule() (tea.Model, tea.Cmd) {
	m.refreshCurrentLocation()
	m.screen = ScreenSchedule
	m.schedStep = schedInputOrigin
	m.routes = nil
	m.routeCursor = 0
	m.destPlace = providers.Place{}
	m.schedOriginIn.SetValue("")
	m.schedDestIn.SetValue("")
	m.schedWhenIn.SetValue(m.schedWhen.Format("02/01 15:04"))
	m.schedOriginIn.Focus()
	m.schedDestIn.Blur()
	m.schedWhenIn.Blur()
	m.updateSuggestions("")
	return m, textinput.Blink
}

func (m Model) updateOrder(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.orderStep == orderInputDest {
		switch msg.String() {
		case "esc":
			m.screen = ScreenMenu
			m.destInput.Blur()
			return m, nil
		case "enter":
			query := strings.TrimSpace(m.destInput.Value())
			if query == "" {
				m.errMsg = "Digite um destino antes de confirmar."
				return m, nil
			}
			dest, err := m.provider.ResolvePlace(context.Background(), query, m.current)
			if err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
			m.destPlace = dest
			routes, err := m.provider.FindRoutes(context.Background(), providers.RouteQuery{
				Origin:      m.originPlace,
				Destination: m.destPlace,
				DepartureAt: time.Now(),
				Scheduled:   false,
				MaxOptions:  5,
			})
			if err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
			m.routes = routes
			m.routeCursor = 0
			m.orderStep = orderSelectRoute
			m.destInput.Blur()
			return m, nil
		}

		var cmd tea.Cmd
		m.destInput, cmd = m.destInput.Update(msg)
		m.updateSuggestions(m.destInput.Value())
		return m, cmd
	}

	// orderSelectRoute
	return m.handleRouteSelection(msg, func() (tea.Model, tea.Cmd) {
		m.orderStep = orderInputDest
		m.destInput.Focus()
		return m, textinput.Blink
	}, "PEDINDO ÔNIBUS")
}

func (m Model) updateSchedule(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.schedStep {
	case schedInputOrigin:
		switch msg.String() {
		case "esc":
			m.screen = ScreenMenu
			m.schedOriginIn.Blur()
			return m, nil
		case "enter":
			raw := strings.TrimSpace(m.schedOriginIn.Value())
			if raw == "" {
				m.originPlace = providers.Place{
					ID:   "current",
					Name: m.current.DisplayLabel(),
					Lat:  m.current.Lat,
					Lon:  m.current.Lon,
				}
				m.schedOriginText = m.current.DisplayLabel()
			} else {
				orig, err := m.provider.ResolvePlace(context.Background(), raw, m.current)
				if err != nil {
					m.errMsg = err.Error()
					return m, nil
				}
				m.originPlace = orig
				m.schedOriginText = orig.Name
			}
			m.schedStep = schedInputDest
			m.schedOriginIn.Blur()
			m.schedDestIn.Focus()
			m.updateSuggestions(m.schedDestIn.Value())
			return m, textinput.Blink
		}
		var cmd tea.Cmd
		m.schedOriginIn, cmd = m.schedOriginIn.Update(msg)
		m.updateSuggestions(m.schedOriginIn.Value())
		return m, cmd

	case schedInputDest:
		switch msg.String() {
		case "esc":
			m.schedStep = schedInputOrigin
			m.schedDestIn.Blur()
			m.schedOriginIn.Focus()
			return m, textinput.Blink
		case "enter":
			raw := strings.TrimSpace(m.schedDestIn.Value())
			if raw == "" {
				m.errMsg = "Digite um destino."
				return m, nil
			}
			dest, err := m.provider.ResolvePlace(context.Background(), raw, m.current)
			if err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
			m.destPlace = dest
			m.schedStep = schedInputWhen
			m.schedDestIn.Blur()
			m.schedWhenIn.Focus()
			return m, textinput.Blink
		}
		var cmd tea.Cmd
		m.schedDestIn, cmd = m.schedDestIn.Update(msg)
		m.updateSuggestions(m.schedDestIn.Value())
		return m, cmd

	case schedInputWhen:
		switch msg.String() {
		case "esc":
			m.schedStep = schedInputDest
			m.schedWhenIn.Blur()
			m.schedDestIn.Focus()
			return m, textinput.Blink
		case "enter":
			parsed, err := parseScheduleTime(m.schedWhenIn.Value(), time.Now())
			if err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
			m.schedWhen = parsed
			routes, err := m.provider.FindRoutes(context.Background(), providers.RouteQuery{
				Origin:      m.originPlace,
				Destination: m.destPlace,
				DepartureAt: parsed,
				Scheduled:   true,
				MaxOptions:  5,
			})
			if err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
			m.routes = routes
			m.routeCursor = 0
			m.schedStep = schedSelectRoute
			m.schedWhenIn.Blur()
			return m, nil
		}
		var cmd tea.Cmd
		m.schedWhenIn, cmd = m.schedWhenIn.Update(msg)
		return m, cmd

	case schedSelectRoute:
		return m.handleRouteSelection(msg, func() (tea.Model, tea.Cmd) {
			m.schedStep = schedInputWhen
			m.schedWhenIn.Focus()
			return m, textinput.Blink
		}, "ROTA SELECIONADA")
	}

	return m, nil
}

func (m Model) handleRouteSelection(msg tea.KeyMsg, onBack func() (tea.Model, tea.Cmd), transition string) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "esc", "b", "e":
		return onBack()
	case "j", "down":
		if len(m.routes) > 0 {
			m.routeCursor = (m.routeCursor + 1) % len(m.routes)
		}
	case "k", "up":
		if len(m.routes) > 0 {
			m.routeCursor = (m.routeCursor - 1 + len(m.routes)) % len(m.routes)
		}
	case "enter":
		if len(m.routes) > 0 {
			return m.openFocused(m.routes[m.routeCursor], transition)
		}
	default:
		if idx, err := strconv.Atoi(msg.String()); err == nil && idx >= 1 && idx <= len(m.routes) {
			m.routeCursor = idx - 1
			return m.openFocused(m.routes[m.routeCursor], transition)
		}
	}
	return m, nil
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
	m.originPlace = providers.Place{
		ID:   "current",
		Name: p.DisplayLabel(),
		Lat:  p.Lat,
		Lon:  p.Lon,
	}
}

func (m *Model) updateSuggestions(query string) {
	sug, err := m.provider.SuggestPlaces(context.Background(), query, m.current, 4)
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
