package location

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResolverPriority(t *testing.T) {
	dir := t.TempDir()
	locFile := filepath.Join(dir, "location.json")
	stateFile := filepath.Join(dir, "last_origin.json")

	// Sem nada -> unset ("Local não definido")
	r := NewResolver(Config{LocationFile: locFile, StateFile: stateFile})
	pt, err := r.Current()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != SourceUnset || pt.IsDefined() {
		t.Fatalf("expected unset, got %+v", pt)
	}
	if pt.DisplayLabel() != "Local não definido" {
		t.Fatalf("unexpected display label: %q", pt.DisplayLabel())
	}

	// Último local manual salvo -> last_origin
	manual := Point{
		Lat:       -19.9191,
		Lon:       -43.9386,
		Label:     "Praça Sete, BH",
		Source:    SourceManual,
		UpdatedAt: time.Now(),
	}
	if err := r.SaveManual(manual); err != nil {
		t.Fatal(err)
	}
	pt, err = r.Current()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != SourceLastOrigin || pt.Label != "Praça Sete, BH" {
		t.Fatalf("expected last_origin, got %+v", pt)
	}

	// Arquivo JSON do Termux sobrepõe last_origin quando recente
	recentTS := time.Now().Add(-5 * time.Minute).Format(time.RFC3339)
	if err := os.WriteFile(locFile, []byte(fmt.Sprintf(`{"lat":-19.9389,"lon":-43.9371,"label":"GPS Termux","updated_at":"%s"}`, recentTS)), 0o600); err != nil {
		t.Fatal(err)
	}
	pt, err = r.Current()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != SourceTermux || pt.Label != "GPS Termux" {
		t.Fatalf("unexpected termux point: %+v", pt)
	}

	// Env sobrepõe arquivo
	t.Setenv("ONEBUS_LAT", "-19.9443")
	t.Setenv("ONEBUS_LON", "-44.0398")
	t.Setenv("ONEBUS_LABEL", "Eldorado")
	pt, err = r.Current()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != SourceEnv || pt.Label != "Eldorado" {
		t.Fatalf("unexpected env point: %+v", pt)
	}

	// Flag sobrepõe env
	lat, lon := -19.8659, -43.9711
	rFlag := NewResolver(Config{
		FlagLat:      &lat,
		FlagLon:      &lon,
		FlagLabel:    "Mineirão",
		LocationFile: locFile,
		StateFile:    stateFile,
	})
	pt, err = rFlag.Current()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != SourceFlag || pt.Label != "Mineirão" {
		t.Fatalf("unexpected flag point: %+v", pt)
	}
}

func TestUpdatedAtFreshnessRules(t *testing.T) {
	now := time.Date(2026, 12, 20, 23, 0, 0, 0, time.Local)
	dir := t.TempDir()
	locFile := filepath.Join(dir, "location.json")
	stateFile := filepath.Join(dir, "last_origin.json")
	r := NewResolver(Config{LocationFile: locFile, StateFile: stateFile})

	// Ausente -> [?]
	if err := os.WriteFile(locFile, []byte(`{"lat":-19.9167,"lon":-43.9345,"label":"GPS Termux"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	pt, err := r.CurrentAt(now)
	if err != nil {
		t.Fatal(err)
	}
	if got := pt.DisplayWithFreshness(now); got != "GPS Termux [?]" {
		t.Fatalf("expected [?], got %q", got)
	}

	// Inválido -> não bloqueia e mostra [?]
	if err := os.WriteFile(locFile, []byte(`{"lat":-19.9167,"lon":-43.9345,"label":"GPS Termux","updated_at":"invalido"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	pt, err = r.CurrentAt(now)
	if err != nil {
		t.Fatal(err)
	}
	if got := pt.DisplayWithFreshness(now); got != "GPS Termux [?]" {
		t.Fatalf("expected [?] for invalid timestamp, got %q", got)
	}

	// Recente (<= 15m) -> sem aviso
	ts := now.Add(-10 * time.Minute).Format(time.RFC3339)
	if err := os.WriteFile(locFile, []byte(fmt.Sprintf(`{"lat":-19.9167,"lon":-43.9345,"label":"GPS Termux","updated_at":"%s"}`, ts)), 0o600); err != nil {
		t.Fatal(err)
	}
	pt, err = r.CurrentAt(now)
	if err != nil {
		t.Fatal(err)
	}
	if got := pt.DisplayWithFreshness(now); got != "GPS Termux" {
		t.Fatalf("expected clean label, got %q", got)
	}

	// Desatualizado (> 15m) -> aviso curto
	ts = now.Add(-23 * time.Minute).Format(time.RFC3339)
	if err := os.WriteFile(locFile, []byte(fmt.Sprintf(`{"lat":-19.9167,"lon":-43.9345,"label":"GPS Termux","updated_at":"%s"}`, ts)), 0o600); err != nil {
		t.Fatal(err)
	}
	pt, err = r.CurrentAt(now)
	if err != nil {
		t.Fatal(err)
	}
	if got := pt.DisplayWithFreshness(now); !strings.Contains(got, "há 23m") {
		t.Fatalf("expected stale warning, got %q", got)
	}

	// Muito antigo (> 24h) sem last_origin mais recente -> GPS antigo
	ts = now.Add(-30 * time.Hour).Format(time.RFC3339)
	if err := os.WriteFile(locFile, []byte(fmt.Sprintf(`{"lat":-19.9167,"lon":-43.9345,"label":"GPS Termux","updated_at":"%s"}`, ts)), 0o600); err != nil {
		t.Fatal(err)
	}
	pt, err = r.CurrentAt(now)
	if err != nil {
		t.Fatal(err)
	}
	if got := pt.DisplayWithFreshness(now); !strings.Contains(got, "GPS antigo") {
		t.Fatalf("expected old GPS warning, got %q", got)
	}

	// Muito antigo (> 24h) COM last_origin mais recente -> prefere last_origin
	manual := Point{
		Lat:       -19.9389,
		Lon:       -43.9371,
		Label:     "Savassi",
		Source:    SourceManual,
		UpdatedAt: now.Add(-2 * time.Hour),
	}
	if err := r.SaveManual(manual); err != nil {
		t.Fatal(err)
	}
	pt, err = r.CurrentAt(now)
	if err != nil {
		t.Fatal(err)
	}
	if pt.Source != SourceLastOrigin || pt.Label != "Savassi" {
		t.Fatalf("expected last_origin to win over >24h GPS, got %+v", pt)
	}
}

func TestReadPlainTextPoint(t *testing.T) {
	dir := t.TempDir()
	locFile := filepath.Join(dir, "coords.txt")
	if err := os.WriteFile(locFile, []byte("-19.9191,-43.9386|Praça Sete\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	pt, err := readPointFile(locFile, SourceTermux)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Label != "Praça Sete" {
		t.Fatalf("expected label Praça Sete, got %q", pt.Label)
	}
}
