package location

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolverPriority(t *testing.T) {
	dir := t.TempDir()
	locFile := filepath.Join(dir, "location.json")
	stateFile := filepath.Join(dir, "last_location.json")

	// Fallback quando nada existe
	r := NewResolver(Config{LocationFile: locFile, StateFile: stateFile})
	pt, err := r.Current()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != "fallback" {
		t.Fatalf("expected fallback, got %s", pt.Source)
	}

	// Arquivo JSON
	if err := os.WriteFile(locFile, []byte(`{"lat":-19.9389,"lon":-43.9371,"label":"Savassi"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	pt, err = r.Current()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != "file" || pt.Label != "Savassi" {
		t.Fatalf("unexpected file point: %+v", pt)
	}

	// Env sobrepõe arquivo
	t.Setenv("ONEBUS_LAT", "-19.9443")
	t.Setenv("ONEBUS_LON", "-44.0398")
	t.Setenv("ONEBUS_LABEL", "Eldorado")
	pt, err = r.Current()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Source != "env" || pt.Label != "Eldorado" {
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
	if pt.Source != "flag" || pt.Label != "Mineirão" {
		t.Fatalf("unexpected flag point: %+v", pt)
	}
}

func TestReadPlainTextPoint(t *testing.T) {
	dir := t.TempDir()
	locFile := filepath.Join(dir, "coords.txt")
	if err := os.WriteFile(locFile, []byte("-19.9191,-43.9386|Praça Sete\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	pt, err := readPointFile(locFile, "file")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pt.Label != "Praça Sete" {
		t.Fatalf("expected label Praça Sete, got %q", pt.Label)
	}
}
