package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/onebus/onebus/internal/location"
	"github.com/onebus/onebus/internal/providers"
)

func (m Model) View() string {
	var b strings.Builder

	switch m.screen {
	case ScreenMenu:
		m.renderMenu(&b)
	case ScreenOrder:
		m.renderRouteScreen(&b, false)
	case ScreenSchedule:
		m.renderRouteScreen(&b, true)
	case ScreenFocused:
		m.renderFocused(&b)
	}

	if m.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(styleErr.Render("! " + m.errMsg))
		b.WriteString("\n")
	} else if m.statusMsg != "" {
		b.WriteString("\n")
		b.WriteString(styleStatus.Render(m.statusMsg))
		b.WriteString("\n")
	}

	return b.String()
}

func (m Model) renderHeader(b *strings.Builder, subtitle string) {
	head := styleBrand.Render("onebus")
	if subtitle != "" {
		head += "  " + styleMuted.Render(subtitle)
	}
	b.WriteString(head + "\n")
	b.WriteString(divider(m.width) + "\n")
}

func (m Model) renderMenu(b *strings.Builder) {
	m.renderHeader(b, "BH / Contagem")
	b.WriteString("\n")

	items := []string{
		"Pedir ônibus",
		"Agendar ônibus",
	}
	for i, item := range items {
		prefix := "  "
		line := fmt.Sprintf("%d. %s", i+1, item)
		if m.menuCursor == i {
			prefix = styleAccent.Render("> ")
			line = styleSelected.Render(line)
		}
		b.WriteString(prefix + line + "\n")
	}

	b.WriteString("\n")
	locLine := "local: " + m.current.DisplayWithFreshness(m.now)
	if m.current.IsDefined() && m.current.Source != "" {
		locLine += fmt.Sprintf(" (%s)", m.current.Source)
	}
	b.WriteString(styleMuted.Render(truncate(locLine, m.maxCols())) + "\n")
	b.WriteString(styleMuted.Render(fmt.Sprintf("fonte: %s", m.provider.Name())) + "\n")
	b.WriteString("\n")
	b.WriteString(styleMuted.Render("1-2 / j,k / enter  |  q sair") + "\n")
}

func (m Model) renderRouteScreen(b *strings.Builder, scheduled bool) {
	title := "Pedir ônibus"
	if scheduled {
		title = "Agendar ônibus"
	}
	m.renderHeader(b, title)

	origLabel := m.current.DisplayWithFreshness(m.now)
	destLabel := "[Destino]"
	if m.destPlace.Name != "" {
		destLabel = m.destPlace.Name
	} else if m.edit == editDest {
		if v := strings.TrimSpace(m.destInput.Value()); v != "" {
			destLabel = v
		}
	}

	routeBanner := fmt.Sprintf("[%s] -> [%s]", origLabel, destLabel)
	b.WriteString(styleAccent.Render(truncate(routeBanner, m.maxCols())) + "\n")
	if scheduled {
		b.WriteString(styleMuted.Render("saída: "+m.schedWhen.Format("02/01 15:04")) + "\n")
	}
	b.WriteString("\n")

	switch m.edit {
	case editLocal:
		b.WriteString("Local (Enter vazio = recarregar GPS):\n")
		b.WriteString(m.localInput.View() + "\n\n")
		m.renderSuggestions(b)
		b.WriteString("\n" + styleMuted.Render("enter aplicar  |  esc cancelar") + "\n")
		return

	case editDest:
		b.WriteString("Destino:\n")
		b.WriteString(m.destInput.View() + "\n\n")
		m.renderSuggestions(b)
		b.WriteString("\n" + styleMuted.Render("enter buscar  |  esc cancelar") + "\n")
		return

	case editWhen:
		b.WriteString("Quando (ex.: 14:30, 21/12 14:30, amanha 07:30):\n")
		b.WriteString(m.schedWhenIn.View() + "\n\n")
		b.WriteString(styleMuted.Render("enter aplicar horário  |  esc cancelar") + "\n")
		return
	}

	m.renderRouteList(b)
	footer := "L local | D destino | g GPS | 1-9/enter | esc | q"
	if scheduled {
		footer = "L local | D destino | h hora | g GPS | enter | esc"
	}
	b.WriteString("\n" + styleMuted.Render(truncate(footer, m.maxCols())) + "\n")
}

func (m Model) renderFocused(b *strings.Builder) {
	opt := m.selectedRoute
	status := m.liveStatus
	stop := status.BoardingStop
	if stop.Name == "" {
		stop = opt.FirstStop()
	}

	banner := m.transitionText
	if banner == "" {
		banner = "ROTA SELECIONADA"
	}
	if m.showFlash {
		m.renderHeader(b, "")
		b.WriteString(styleStatus.Render(">> "+banner+" <<") + "\n\n")
	} else {
		m.renderHeader(b, banner)
		b.WriteString("\n")
	}

	eta := status.NextDepartureAt
	if eta.IsZero() {
		eta = opt.DepartAt
	}
	remaining := eta.Sub(m.now)
	etaLabel := formatEstimatedTime(eta, m.now, opt.Scheduled)
	if etaLabel != "" {
		b.WriteString(fmt.Sprintf("Saída em: %s (%s)\n",
			styleAccent.Render(providers.FormatCountdown(remaining)),
			etaLabel,
		))
	} else {
		b.WriteString(fmt.Sprintf("Saída em: %s\n",
			styleAccent.Render(providers.FormatCountdown(remaining)),
		))
	}

	stateLabel := status.StatusLabel
	if stateLabel == "" {
		stateLabel = "Acompanhando"
	}
	b.WriteString(fmt.Sprintf("Status:   %s\n", styleStatus.Render(stateLabel)))
	b.WriteString(fmt.Sprintf("Origem:   %s\n", truncate(m.originDisplayForFocus(), m.maxCols()-10)))
	b.WriteString(fmt.Sprintf("Linha(s): %s\n", styleSelected.Render(opt.LineChain())))
	b.WriteString(fmt.Sprintf("Tarifa:   %s  |  Duração ~%s\n",
		providers.FormatBRL(opt.TotalFareCents),
		providers.FormatShortDuration(opt.Duration),
	))

	b.WriteString("\n" + styleMuted.Render("Onde esperar:") + "\n")
	b.WriteString("  " + truncate(stop.Name, m.maxCols()-2) + "\n")
	addr := stop.Address
	if addr == "" {
		addr = m.originPlace.Address
	}
	if addr != "" {
		for _, line := range wrapWithPrefix("  End.: ", addr, m.maxCols()) {
			b.WriteString(line + "\n")
		}
	}
	if etaLabel != "" {
		if remaining > 0 {
			b.WriteString(fmt.Sprintf("  Chegada est.: %s (em %s)\n",
				styleAccent.Render(etaLabel),
				providers.FormatCountdown(remaining),
			))
		} else {
			b.WriteString(fmt.Sprintf("  Chegada est.: %s (embarque agora)\n",
				styleAccent.Render(etaLabel),
			))
		}
	}
	if stop.Reference != "" {
		b.WriteString("  " + styleMuted.Render("ref: "+truncate(stop.Reference, m.maxCols()-7)) + "\n")
	}

	if len(opt.Legs) > 0 {
		b.WriteString("\n" + styleMuted.Render("Trechos:") + "\n")
		for i, leg := range opt.Legs {
			line := fmt.Sprintf("  %d) %s - %s", i+1, leg.LineCode, leg.LineName)
			b.WriteString(truncate(line, m.maxCols()) + "\n")
		}
	}

	if status.Message != "" {
		b.WriteString("\n" + styleWarn.Render(truncate(status.Message, m.maxCols())) + "\n")
	}

	if !m.lastRefresh.IsZero() {
		b.WriteString(styleMuted.Render("atualizado às "+m.lastRefresh.Format("15:04:05")) + "\n")
	}

	b.WriteString("\n" + styleMuted.Render("r atualizar  |  b/esc voltar  |  m menu  |  q sair") + "\n")
}

func formatEstimatedTime(eta, now time.Time, scheduled bool) string {
	if eta.IsZero() {
		return ""
	}
	if scheduled || eta.Year() != now.Year() || eta.YearDay() != now.YearDay() {
		return eta.Format("02/01 15:04")
	}
	return eta.Format("15:04")
}

func (m Model) originDisplayForFocus() string {
	label := m.current.DisplayWithFreshness(m.now)
	switch m.current.Source {
	case location.SourceManual:
		return label + " (manual)"
	case location.SourceLastOrigin:
		return label + " (salvo)"
	default:
		return label
	}
}

func (m Model) renderSuggestions(b *strings.Builder) {
	if len(m.suggestions) == 0 {
		return
	}
	b.WriteString(styleMuted.Render("Sugestões:") + "\n")
	for _, p := range m.suggestions {
		line := fmt.Sprintf("  · %s (%s)", p.Name, p.City)
		b.WriteString(styleMuted.Render(truncate(line, m.maxCols())) + "\n")
	}
}

func (m Model) renderRouteList(b *strings.Builder) {
	if len(m.routes) == 0 {
		if !m.current.IsDefined() {
			b.WriteString(styleMuted.Render("Pressione L para definir o local atual.") + "\n")
		} else if m.destPlace.Name == "" {
			b.WriteString(styleMuted.Render("Pressione D para informar o destino.") + "\n")
		} else {
			b.WriteString(styleMuted.Render("Nenhuma rota encontrada para esse trajeto.") + "\n")
		}
		return
	}

	for i, opt := range m.routes {
		line := fmt.Sprintf("%d. %s", i+1, opt.CompactLine(m.now))
		line = truncate(line, m.maxCols()-2)
		if m.routeCursor == i {
			b.WriteString(styleAccent.Render("> ") + styleSelected.Render(line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
		if opt.Note != "" && m.routeCursor == i {
			b.WriteString("    " + styleMuted.Render(truncate(opt.Note, m.maxCols()-4)) + "\n")
		}
	}
}

func (m Model) maxCols() int {
	if m.width <= 0 {
		return 52
	}
	if m.width > 72 {
		return 72
	}
	return m.width
}
