package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/onebus/onebus/internal/location"
	"github.com/onebus/onebus/internal/providers"
)

func TestOrderFlowToFocusedView(t *testing.T) {
	p := providers.NewMockProvider()
	m := NewModel(p, nil, location.Point{
		Lat:       -19.9167,
		Lon:       -43.9345,
		Label:     "GPS Termux",
		Source:    location.SourceTermux,
		UpdatedAt: time.Now(),
	})

	// Menu -> tecla "1" abre Pedir ônibus
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = next.(Model)
	if m.screen != ScreenOrder || m.edit != editDest {
		t.Fatalf("expected ScreenOrder editing dest, got screen=%v edit=%v", m.screen, m.edit)
	}

	// Digita destino e confirma com Enter
	m.destInput.SetValue("savassi")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.edit != editNone || len(m.routes) == 0 {
		t.Fatalf("expected routes after search, edit=%v len=%d", m.edit, len(m.routes))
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
	if !strings.Contains(view, "Origem:") || !strings.Contains(view, "GPS Termux") {
		t.Fatalf("expected origin display in focused view, got:\n%s", view)
	}
	expectedAddr := m.liveStatus.BoardingStop.Address
	if expectedAddr == "" || !strings.Contains(view, "End.: "+expectedAddr) {
		t.Fatalf("expected boarding stop address in focused view, want %q, got:\n%s", expectedAddr, view)
	}
	expectedTime := m.liveStatus.NextDepartureAt.Format("15:04")
	if !strings.Contains(view, "Chegada est.: "+expectedTime) {
		t.Fatalf("expected estimated arrival time %q in focused view, got:\n%s", expectedTime, view)
	}
}

func TestScheduleFlowShowsStopAddressAndETA(t *testing.T) {
	p := providers.NewMockProvider()
	m := NewModel(p, nil, location.Point{
		Lat:       -19.9191,
		Lon:       -43.9386,
		Label:     "Praça Sete",
		Source:    location.SourceManual,
		UpdatedAt: time.Now(),
	})

	// Menu -> tecla "2" abre Agendar ônibus
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	m = next.(Model)
	if m.screen != ScreenSchedule || m.edit != editDest {
		t.Fatalf("expected ScreenSchedule editing dest, got screen=%v edit=%v", m.screen, m.edit)
	}

	m.destInput.SetValue("eldorado")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.edit != editNone || len(m.routes) == 0 {
		t.Fatalf("expected routes after search, edit=%v len=%d", m.edit, len(m.routes))
	}

	// Seleciona opção 1
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = next.(Model)
	if m.screen != ScreenFocused {
		t.Fatalf("expected ScreenFocused, got %v", m.screen)
	}

	view := m.View()
	if !strings.Contains(view, "ROTA SELECIONADA") {
		t.Fatalf("expected schedule banner in focused view, got:\n%s", view)
	}
	expectedAddr := m.liveStatus.BoardingStop.Address
	if expectedAddr == "" || !strings.Contains(view, "End.: "+expectedAddr) {
		t.Fatalf("expected boarding stop address in scheduled focused view, want %q, got:\n%s", expectedAddr, view)
	}
	expectedETA := m.liveStatus.NextDepartureAt.Format("02/01 15:04")
	if !strings.Contains(view, "Chegada est.: "+expectedETA) {
		t.Fatalf("expected exact scheduled arrival time %q in focused view, got:\n%s", expectedETA, view)
	}
}

func TestUnsetLocationFocusesLocalAndShortcuts(t *testing.T) {
	dir := t.TempDir()
	locFile := filepath.Join(dir, "location.json")
	stateFile := filepath.Join(dir, "last_origin.json")
	ts := time.Now().Format(time.RFC3339)
	if err := os.WriteFile(locFile, []byte(fmt.Sprintf(`{"lat":-19.9167,"lon":-43.9345,"label":"GPS Termux","updated_at":"%s"}`, ts)), 0o600); err != nil {
		t.Fatal(err)
	}

	// Resolver sem arquivo de localização inicialmente para testar estado unset
	emptyRes := location.NewResolver(location.Config{
		LocationFile: filepath.Join(dir, "missing.json"),
		StateFile:    stateFile,
	})
	p := providers.NewMockProvider()
	m := NewModel(p, emptyRes, location.UnsetPoint)

	// Abrir Tela 2 sem local definido -> foca imediatamente em L
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = next.(Model)
	if m.edit != editLocal {
		t.Fatalf("expected focus on editLocal when unset, got %v", m.edit)
	}
	if !strings.Contains(m.View(), "Local não definido") {
		t.Fatalf("expected 'Local não definido' in view, got:\n%s", m.View())
	}

	// Agora troca para resolver com GPS e testa L manual + Enter vazio para recarregar GPS
	m.locRes = location.NewResolver(location.Config{LocationFile: locFile, StateFile: stateFile})

	// Define local manual via L
	m.localInput.SetValue("eldorado")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.current.Source != location.SourceManual {
		t.Fatalf("expected manual source, got %s", m.current.Source)
	}
	if _, err := os.Stat(stateFile); err != nil {
		t.Fatalf("expected last_origin.json to be saved: %v", err)
	}

	// Define destino via D
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	if m.edit != editDest {
		t.Fatalf("expected editDest, got %v", m.edit)
	}
	m.destInput.SetValue("savassi")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if len(m.routes) == 0 {
		t.Fatalf("expected routes after setting D")
	}

	// L com campo vazio recarrega GPS e recalcula rotas
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'L'}})
	m = next.(Model)
	m.localInput.SetValue("")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.current.Source != location.SourceTermux || m.current.Label != "GPS Termux" {
		t.Fatalf("expected termux GPS reload on empty L, got %+v", m.current)
	}
	if len(m.routes) == 0 {
		t.Fatalf("expected routes recalculated after GPS reload")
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

func TestKeyGRemoteFetchAndFallback(t *testing.T) {
	dir := t.TempDir()
	locFile := filepath.Join(dir, "location.json")
	stateFile := filepath.Join(dir, "last_origin.json")

	resOK := location.NewResolver(location.Config{
		LocationFile: locFile,
		StateFile:    stateFile,
		LocationCmd:  `printf '{"latitude":-19.9389,"longitude":-43.9371}\n'`,
	})
	p := providers.NewMockProvider()
	m := NewModel(p, resOK, location.Point{
		Lat:       -19.9443,
		Lon:       -44.0398,
		Label:     "Eldorado",
		Source:    location.SourceManual,
		UpdatedAt: time.Now(),
	})
	if err := resOK.SaveManual(m.current); err != nil {
		t.Fatal(err)
	}

	// Abre Tela 2, define destino e pressiona g -> fetch remoto bem-sucedido
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = next.(Model)
	m.destInput.SetValue("confins")
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.edit != editNone || len(m.routes) == 0 {
		t.Fatalf("expected routes after setting dest, edit=%v len=%d", m.edit, len(m.routes))
	}

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected async cmd for remote GPS fetch")
	}
	if m.statusMsg != "Atualizando GPS..." {
		t.Fatalf("expected loading status, got %q", m.statusMsg)
	}
	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(Model)
	if m.current.Source != location.SourceTermux || m.current.Label != "GPS Termux" {
		t.Fatalf("expected termux point after g, got %+v", m.current)
	}
	if m.statusMsg != "GPS atualizado" || m.errMsg != "" {
		t.Fatalf("unexpected status/err: status=%q err=%q", m.statusMsg, m.errMsg)
	}
	if _, err := os.Stat(stateFile); !os.IsNotExist(err) {
		t.Fatalf("expected manual override cleared, stat err=%v", err)
	}
	if len(m.routes) == 0 {
		t.Fatal("expected routes recalculated after g")
	}

	// Tela 2b com comando falhando -> fallback para location.json em cache
	m.screen = ScreenSchedule
	m.locRes = location.NewResolver(location.Config{
		LocationFile: locFile,
		StateFile:    stateFile,
		LocationCmd:  `exit 1`,
	})
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected async cmd on ScreenSchedule")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.statusMsg != "GPS recarregado (cache)" || m.errMsg != "" {
		t.Fatalf("expected cache fallback status, status=%q err=%q", m.statusMsg, m.errMsg)
	}

	// Sem comando e sem arquivo -> erro curto "Falha ao ler GPS"
	m.locRes = location.NewResolver(location.Config{
		LocationFile: filepath.Join(dir, "missing.json"),
		StateFile:    stateFile,
	})
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("expected sync fallback when no cmd configured")
	}
	if m.errMsg != "Falha ao ler GPS" || m.statusMsg != "" {
		t.Fatalf("expected failure status, status=%q err=%q", m.statusMsg, m.errMsg)
	}
}
