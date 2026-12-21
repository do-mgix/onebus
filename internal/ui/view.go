package ui

import (
	"fmt"
	"strings"

	"github.com/onebus/onebus/internal/providers"
)

func (m Model) View() string {
	var b strings.Builder

	switch m.screen {
	case ScreenMenu:
		m.renderMenu(&b)
	case ScreenOrder:
		m.renderOrder(&b)
	case ScreenSchedule:
		m.renderSchedule(&b)
	case ScreenFocused:
		m.renderFocused(&b)
	}

	if m.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(styleErr.Render("! " + m.errMsg))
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
	locLine := fmt.Sprintf("local: %s (%s)", m.current.DisplayLabel(), m.current.Source)
	b.WriteString(styleMuted.Render(truncate(locLine, m.maxCols())) + "\n")
	b.WriteString(styleMuted.Render(fmt.Sprintf("fonte: %s", m.provider.Name())) + "\n")
	b.WriteString("\n")
	b.WriteString(styleMuted.Render("1-2 / j,k / enter  |  q sair") + "\n")
}

func (m Model) renderOrder(b *strings.Builder) {
	m.renderHeader(b, "Pedir ônibus")

	destLabel := "[Destino]"
	if m.destPlace.Name != "" {
		destLabel = m.destPlace.Name
	} else if v := strings.TrimSpace(m.destInput.Value()); v != "" {
		destLabel = v
	}
	routeBanner := fmt.Sprintf("[%s] -> [%s]", m.current.DisplayLabel(), destLabel)
	b.WriteString(styleAccent.Render(truncate(routeBanner, m.maxCols())) + "\n\n")

	if m.orderStep == orderInputDest {
		b.WriteString("Destino:\n")
		b.WriteString(m.destInput.View() + "\n\n")
		m.renderSuggestions(b)
		b.WriteString("\n" + styleMuted.Render("enter buscar  |  esc voltar") + "\n")
		return
	}

	m.renderRouteList(b)
	b.WriteString("\n" + styleMuted.Render("1-9 / j,k / enter  |  e destino  |  esc voltar  |  q sair") + "\n")
}

func (m Model) renderSchedule(b *strings.Builder) {
	m.renderHeader(b, "Agendar ônibus")

	origLabel := m.current.DisplayLabel()
	if m.schedOriginText != "" {
		origLabel = m.schedOriginText
	}
	destLabel := "[Destino]"
	if m.destPlace.Name != "" {
		destLabel = m.destPlace.Name
	}
	b.WriteString(styleAccent.Render(truncate(fmt.Sprintf("[%s] -> [%s]", origLabel, destLabel), m.maxCols())) + "\n")

	switch m.schedStep {
	case schedInputOrigin:
		b.WriteString(styleMuted.Render("passo 1/3: origem") + "\n\n")
		b.WriteString("Origem (vazio = local atual):\n")
		b.WriteString(m.schedOriginIn.View() + "\n\n")
		m.renderSuggestions(b)
		b.WriteString("\n" + styleMuted.Render("enter avançar  |  esc voltar") + "\n")

	case schedInputDest:
		b.WriteString(styleMuted.Render("passo 2/3: destino") + "\n\n")
		b.WriteString("Destino:\n")
		b.WriteString(m.schedDestIn.View() + "\n\n")
		m.renderSuggestions(b)
		b.WriteString("\n" + styleMuted.Render("enter avançar  |  esc voltar") + "\n")

	case schedInputWhen:
		b.WriteString(styleMuted.Render("passo 3/3: data e hora") + "\n\n")
		b.WriteString("Quando (ex.: 14:30, 21/12 14:30, amanha 07:30):\n")
		b.WriteString(m.schedWhenIn.View() + "\n\n")
		b.WriteString(styleMuted.Render("enter buscar horários  |  esc voltar") + "\n")

	case schedSelectRoute:
		b.WriteString(styleMuted.Render("saída: "+m.schedWhen.Format("02/01 15:04")) + "\n\n")
		m.renderRouteList(b)
		b.WriteString("\n" + styleMuted.Render("1-9 / j,k / enter  |  e horário  |  esc voltar  |  q sair") + "\n")
	}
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

	remaining := status.NextDepartureAt.Sub(m.now)
	if opt.Scheduled && remaining > 0 {
		b.WriteString(fmt.Sprintf("Saída em: %s (%s)\n",
			styleAccent.Render(providers.FormatCountdown(remaining)),
			opt.DepartAt.Format("02/01 15:04"),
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
	b.WriteString(fmt.Sprintf("Linha(s): %s\n", styleSelected.Render(opt.LineChain())))
	b.WriteString(fmt.Sprintf("Tarifa:   %s  |  Duração ~%s\n",
		providers.FormatBRL(opt.TotalFareCents),
		providers.FormatShortDuration(opt.Duration),
	))

	b.WriteString("\n" + styleMuted.Render("Onde esperar:") + "\n")
	b.WriteString("  " + truncate(stop.Name, m.maxCols()-2) + "\n")
	if stop.Address != "" {
		b.WriteString("  " + styleMuted.Render(truncate(stop.Address, m.maxCols()-2)) + "\n")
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
		b.WriteString(styleMuted.Render("Nenhuma rota encontrada para esse trajeto.") + "\n")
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
