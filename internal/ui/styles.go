package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Paleta minimalista: alto contraste em terminais móveis (Termux/SSH),
// sem excesso de cores ou bordas pesadas.
var (
	styleBrand = lipgloss.NewStyle().
			Bold(true)

	styleMuted = lipgloss.NewStyle().
			Foreground(lipgloss.Color("244"))

	styleAccent = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("39"))

	styleSelected = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("229"))

	styleStatus = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("42"))

	styleWarn = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214"))

	styleErr = lipgloss.NewStyle().
			Foreground(lipgloss.Color("203"))

	styleDivider = lipgloss.NewStyle().
			Foreground(lipgloss.Color("238"))
)

func divider(width int) string {
	w := width
	if w <= 0 {
		w = 40
	}
	if w > 64 {
		w = 64
	}
	return styleDivider.Render(strings.Repeat("─", w))
}

func truncate(s string, max int) string {
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}
