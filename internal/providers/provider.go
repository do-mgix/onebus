package providers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/onebus/onebus/internal/location"
)

// Place representa uma origem, destino ou ponto de referência resolvido.
type Place struct {
	ID        string
	Name      string
	Address   string
	City      string
	Reference string
	Lat       float64
	Lon       float64
}

// Point converte Place para location.Point.
func (p Place) Point() location.Point {
	return location.Point{
		Lat:   p.Lat,
		Lon:   p.Lon,
		Label: p.Name,
	}
}

// Stop representa um ponto/estação de embarque ou desembarque.
type Stop struct {
	ID        string
	Name      string
	Address   string
	Reference string
	Lat       float64
	Lon       float64
}

// Leg representa um trecho (uma linha de ônibus) dentro de uma rota.
type Leg struct {
	LineCode        string
	LineName        string
	Agency          string // ex.: "BHTrans/SUMOB", "TransCon", "DER-MG/ÓTIMO"
	BoardingStop    Stop
	AlightingStop   Stop
	DurationMinutes int
	FareCents       int
}

// RouteOption representa uma alternativa completa de deslocamento.
type RouteOption struct {
	ID             string
	Legs           []Leg
	Origin         Place
	Destination    Place
	DepartAt       time.Time
	Duration       time.Duration
	TotalFareCents int
	Realtime       bool
	Scheduled      bool
	Provider       string
	Note           string
}

// LineChain retorna os códigos das linhas encadeadas, ex.: "4110 > 2420".
func (o RouteOption) LineChain() string {
	codes := make([]string, 0, len(o.Legs))
	for _, leg := range o.Legs {
		codes = append(codes, leg.LineCode)
	}
	return strings.Join(codes, " > ")
}

// FirstStop retorna o ponto de embarque do primeiro trecho.
func (o RouteOption) FirstStop() Stop {
	if len(o.Legs) == 0 {
		return Stop{}
	}
	return o.Legs[0].BoardingStop
}

// CompactLine formata a rota para listagem enxuta em terminais estreitos:
// ex.: "4110 > 2420  |  sai em 5m  |  R$ 24,89"
func (o RouteOption) CompactLine(now time.Time) string {
	var when string
	if o.Scheduled {
		when = o.DepartAt.Format("15:04")
	} else {
		when = "sai em " + FormatShortDuration(o.DepartAt.Sub(now))
	}
	return fmt.Sprintf("%s  |  %s  |  %s", o.LineChain(), when, FormatBRL(o.TotalFareCents))
}

// RouteQuery define os parâmetros de busca de rotas.
type RouteQuery struct {
	Origin      Place
	Destination Place
	DepartureAt time.Time
	Scheduled   bool
	MaxOptions  int
}

// LiveStatus representa o estado atualizado da rota selecionada (Tela 3).
type LiveStatus struct {
	Option          RouteOption
	StatusLabel     string // ex.: "Em aproximação", "No horário", "Atraso leve"
	NextDepartureAt time.Time
	BoardingStop    Stop
	VehicleLabel    string
	Message         string
	UpdatedAt       time.Time
}

// TransitProvider é o contrato modular que desacopla a UI das fontes de dados.
// Adapters reais (PBH/SUMOB GTFS+GTFS-RT, TransCon, ÓTIMO/Nominatim) devem implementar esta interface.
type TransitProvider interface {
	Name() string
	ResolvePlace(ctx context.Context, query string, near location.Point) (Place, error)
	SuggestPlaces(ctx context.Context, query string, near location.Point, limit int) ([]Place, error)
	FindRoutes(ctx context.Context, q RouteQuery) ([]RouteOption, error)
	GetLiveStatus(ctx context.Context, option RouteOption) (LiveStatus, error)
}

// FormatBRL formata centavos no padrão brasileiro (ex.: 2489 -> "R$ 24,89").
func FormatBRL(cents int) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	reais := cents / 100
	rem := cents % 100
	return fmt.Sprintf("%sR$ %d,%02d", sign, reais, rem)
}

// FormatShortDuration exibe minutos compactos para a lista de opções.
func FormatShortDuration(d time.Duration) string {
	if d <= 0 {
		return "agora"
	}
	mins := int((d + 30*time.Second) / time.Minute)
	if mins < 1 {
		return "<1m"
	}
	if mins >= 60 {
		h := mins / 60
		m := mins % 60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%02dm", h, m)
	}
	return fmt.Sprintf("%dm", mins)
}

// FormatCountdown exibe a contagem regressiva na Focused View.
func FormatCountdown(d time.Duration) string {
	if d <= 0 {
		return "embarque agora"
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm %02ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}
