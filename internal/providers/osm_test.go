package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/onebus/onebus/internal/location"
)

func newMockNominatimServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		w.Header().Set("Content-Type", "application/json")

		switch {
		case strings.Contains(strings.ToLower(q), "jose martins borges"):
			_ = json.NewEncoder(w).Encode([]nominatimResult{
				{
					OSMID:       30069792,
					Lat:         "-19.8857074",
					Lon:         "-44.0279666",
					Class:       "highway",
					Type:        "residential",
					Name:        "Rua José Martins Borges",
					DisplayName: "Rua José Martins Borges, Regional Ressaca, Contagem, Minas Gerais, Brasil",
					Address: nominatimAddress{
						Road:         "Rua José Martins Borges",
						CityDistrict: "Regional Ressaca",
						City:         "Contagem",
					},
				},
			})

		case q == "[highway=bus_stop]":
			// Retorna dois pontos (um mais distante e outro mais próximo) para validar ordenação por Haversine.
			_ = json.NewEncoder(w).Encode([]nominatimResult{
				{
					OSMID:       6565225483,
					Lat:         "-19.8899562",
					Lon:         "-44.0343123",
					Class:       "highway",
					Type:        "bus_stop",
					DisplayName: "Rua Ipê, Chácaras Boa Vista, Contagem, Minas Gerais, Brasil",
					Address: nominatimAddress{
						Road:   "Rua Ipê",
						Suburb: "Chácaras Boa Vista",
						City:   "Contagem",
					},
				},
				{
					OSMID:       6565225484,
					Lat:         "-19.8857444",
					Lon:         "-44.0329638",
					Class:       "highway",
					Type:        "bus_stop",
					DisplayName: "Avenida Antônio José da Rocha, Chácaras Boa Vista, Contagem, Minas Gerais, Brasil",
					Address: nominatimAddress{
						Road:   "Avenida Antônio José da Rocha",
						Suburb: "Chácaras Boa Vista",
						City:   "Contagem",
					},
				},
			})

		default:
			_ = json.NewEncoder(w).Encode([]nominatimResult{})
		}
	}))
}

func TestOSMGeocodeAndNearestBusStop(t *testing.T) {
	srv := newMockNominatimServer(t)
	defer srv.Close()

	p := NewMockProviderWithOSM(srv.URL)

	origin, err := p.ResolvePlace(context.Background(), "rua jose martins borges 351", location.DefaultPoint)
	if err != nil {
		t.Fatalf("ResolvePlace failed: %v", err)
	}
	if origin.City != "Contagem" {
		t.Fatalf("expected city Contagem, got %q", origin.City)
	}
	if origin.Lat > -19.88 || origin.Lat < -19.89 {
		t.Fatalf("expected real geocoded lat near -19.8857, got %.6f", origin.Lat)
	}

	dest, err := p.ResolvePlace(context.Background(), "savassi", location.DefaultPoint)
	if err != nil {
		t.Fatalf("ResolvePlace dest failed: %v", err)
	}

	routes, err := p.FindRoutes(context.Background(), RouteQuery{
		Origin:      origin,
		Destination: dest,
		DepartureAt: time.Now(),
	})
	if err != nil || len(routes) == 0 {
		t.Fatalf("FindRoutes failed: len=%d err=%v", len(routes), err)
	}

	stop := routes[0].FirstStop()
	if stop.Address != "Av. Antônio José da Rocha - Chácaras Boa Vista, Contagem" {
		t.Fatalf("expected nearest bus stop address, got %q", stop.Address)
	}
	if !strings.Contains(stop.Name, "Av. Antônio José da Rocha") {
		t.Fatalf("expected stop name with nearest road, got %q", stop.Name)
	}
	if !strings.Contains(stop.Reference, "do ponto de partida") {
		t.Fatalf("expected distance reference, got %q", stop.Reference)
	}
}

func TestOSMReResolvesSavedManualOriginWithoutAddress(t *testing.T) {
	srv := newMockNominatimServer(t)
	defer srv.Close()

	p := NewMockProviderWithOSM(srv.URL)

	// Simula last_origin.json carregado via pointToPlace (ID="manual", Address="")
	staleOrigin := Place{
		ID:   "manual",
		Name: "rua jose martins borges 351",
		Lat:  -19.9041,
		Lon:  -43.9506,
	}
	dest := Place{ID: "bh-savassi", Name: "Savassi", Lat: -19.9389, Lon: -43.9371}

	routes, err := p.FindRoutes(context.Background(), RouteQuery{
		Origin:      staleOrigin,
		Destination: dest,
		DepartureAt: time.Now(),
	})
	if err != nil || len(routes) == 0 {
		t.Fatalf("FindRoutes failed: len=%d err=%v", len(routes), err)
	}

	stop := routes[0].FirstStop()
	if stop.Address != "Av. Antônio José da Rocha - Chácaras Boa Vista, Contagem" {
		t.Fatalf("expected nearest stop for re-geocoded manual origin, got %q", stop.Address)
	}
}

func TestOfflineFallbackUsesNearestCatalogStopNotGenericPlaceholder(t *testing.T) {
	p := NewMockProvider()

	// Coordenada GPS próxima à Praça Sete, sem endereço preenchido
	gpsOrigin := Place{
		ID:   "current",
		Name: "GPS Termux",
		Lat:  -19.9185,
		Lon:  -43.9380,
	}
	dest := Place{ID: "bh-savassi", Name: "Savassi", Lat: -19.9389, Lon: -43.9371}

	routes, err := p.FindRoutes(context.Background(), RouteQuery{
		Origin:      gpsOrigin,
		Destination: dest,
		DepartureAt: time.Now(),
	})
	if err != nil || len(routes) == 0 {
		t.Fatalf("FindRoutes failed: len=%d err=%v", len(routes), err)
	}

	stop := routes[0].FirstStop()
	if strings.Contains(stop.Address, "Av. principal") {
		t.Fatalf("should never use generic placeholder address, got %q", stop.Address)
	}
	if stop.Address != "Av. Afonso Pena, Centro" {
		t.Fatalf("expected nearest catalog stop address (Praça Sete), got %q", stop.Address)
	}
}
