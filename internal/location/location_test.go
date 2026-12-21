package location

import (
	"context"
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

func TestFetchRemoteGPS(t *testing.T) {
	dir := t.TempDir()
	locFile := filepath.Join(dir, "location.json")
	stateFile := filepath.Join(dir, "last_origin.json")

	r := NewResolver(Config{
		LocationFile: locFile,
		StateFile:    stateFile,
		LocationCmd:  `printf '{"latitude":-19.9389,"longitude":-43.9371,"accuracy":15}\n'`,
	})
	if !r.HasLocationCmd() {
		t.Fatal("expected HasLocationCmd to be true")
	}

	pt, err := r.FetchRemoteGPS(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != SourceTermux || pt.Label != "GPS Termux" {
		t.Fatalf("unexpected point: %+v", pt)
	}
	if pt.Lat != -19.9389 || pt.Lon != -43.9371 {
		t.Fatalf("unexpected coords: %+v", pt)
	}
	if pt.UpdatedAt.IsZero() {
		t.Fatal("expected UpdatedAt to be set")
	}

	// Confere persistência em location.json
	saved, err := r.ReadGPSFile()
	if err != nil {
		t.Fatalf("expected saved location.json: %v", err)
	}
	if saved.Label != "GPS Termux" || saved.Lat != -19.9389 || saved.Lon != -43.9371 {
		t.Fatalf("unexpected saved point: %+v", saved)
	}

	// ClearManual remove last_origin.json
	if err := r.SaveManual(pt); err != nil {
		t.Fatal(err)
	}
	if err := r.ClearManual(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stateFile); !os.IsNotExist(err) {
		t.Fatalf("expected last_origin.json removed, got err=%v", err)
	}
}

func TestFetchRemoteGPSErrors(t *testing.T) {
	dir := t.TempDir()
	locFile := filepath.Join(dir, "location.json")

	// JSON sem latitude/longitude
	rMissing := NewResolver(Config{
		LocationFile: locFile,
		LocationCmd:  `printf '{"accuracy":10}\n'`,
	})
	if _, err := rMissing.FetchRemoteGPS(context.Background()); err == nil {
		t.Fatal("expected error for JSON without latitude/longitude")
	}

	// Comando com exit code != 0
	rFail := NewResolver(Config{
		LocationFile: locFile,
		LocationCmd:  `exit 1`,
	})
	if _, err := rFail.FetchRemoteGPS(context.Background()); err == nil {
		t.Fatal("expected error for failing command")
	}

	// Timeout curto via context
	rSlow := NewResolver(Config{
		LocationFile: locFile,
		LocationCmd:  `sleep 2 && printf '{"latitude":-19.9,"longitude":-43.9}'`,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := rSlow.FetchRemoteGPS(ctx); err == nil {
		t.Fatal("expected timeout error for slow command")
	}
}
