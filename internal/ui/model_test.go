package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/onebus/onebus/internal/location"
	"github.com/onebus/onebus/internal/providers"
)

func TestOrderFlowToFocusedView(t *testing.T) {
	p := providers.NewMockProvider()
	m := NewModel(p, nil, location.DefaultPoint)

	// Menu -> tecla "1" abre Pedir ônibus
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = next.(Model)
	if m.screen != ScreenOrder {
		t.Fatalf("expected ScreenOrder, got %v", m.screen)
	}

	// Digita destino e confirma com Enter
	m.destInput.SetValue("savassi")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.orderStep != orderSelectRoute || len(m.routes) == 0 {
		t.Fatalf("expected routes after search, step=%v len=%d", m.orderStep, len(m.routes))
	}

	// Seleciona opção 1 com tecla "1"
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = next.(Model)
	if m.screen != ScreenFocused {
		t.Fatalf("expected ScreenFocused, got %v", m.screen)
	}
	view := m.View()
	if !strings.Contains(view, "PEDINDO ÔNIBUS") {
		t.Fatalf("expected transition banner in focused view, got:\n%s", view)
	}
}

func TestParseScheduleTime(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)

	got, err := parseScheduleTime("14:30", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Hour() != 14 || got.Minute() != 30 || got.Day() != 20 {
		t.Fatalf("unexpected parsed time: %v", got)
	}

	got, err = parseScheduleTime("amanha 07:30", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Day() != 21 || got.Hour() != 7 || got.Minute() != 30 {
		t.Fatalf("unexpected parsed tomorrow time: %v", got)
	}
}
