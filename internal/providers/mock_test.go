package providers

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/onebus/onebus/internal/location"
)

func TestMockProviderFuzzyMatch(t *testing.T) {
	p := NewMockProvider()
	place, err := p.ResolvePlace(context.Background(), "eldorado", location.DefaultPoint)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(place.Name, "Eldorado") {
		t.Fatalf("expected Eldorado match, got %q", place.Name)
	}
}

func TestCompactLineFormat(t *testing.T) {
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.Local)
	opt := RouteOption{
		Legs:           []Leg{{LineCode: "4110"}, {LineCode: "2420"}},
		DepartAt:       now.Add(5 * time.Minute),
		TotalFareCents: 2489,
	}
	got := opt.CompactLine(now)
	want := "4110 > 2420  |  sai em 5m  |  R$ 24,89"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFormatCountdown(t *testing.T) {
	if got := FormatCountdown(5*time.Minute + 7*time.Second); got != "5m 07s" {
		t.Fatalf("got %q, want %q", got, "5m 07s")
	}
	if got := FormatCountdown(0); got != "embarque agora" {
		t.Fatalf("got %q, want %q", got, "embarque agora")
	}
}
