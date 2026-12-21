package providers

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/onebus/onebus/internal/location"
)

// MockProvider fornece dados realistas de Belo Horizonte e Contagem/RMBH
// para validar navegação, fuzzy match, agendamento e countdown antes dos feeds reais.
type MockProvider struct {
	places []Place
	osm    *OSMClient
}

// NewMockProvider inicializa o catálogo local de locais e rotas da RMBH (modo offline/testes).
func NewMockProvider() *MockProvider {
	return &MockProvider{
		places: defaultMockPlaces(),
	}
}

// NewMockProviderWithOSM inicializa o MockProvider com geocodificação e busca
// do ponto de ônibus mais próximo via OpenStreetMap Nominatim (com fallback offline).
func NewMockProviderWithOSM(nominatimURL string) *MockProvider {
	return &MockProvider{
		places: defaultMockPlaces(),
		osm:    NewOSMClient(nominatimURL),
	}
}

func defaultMockPlaces() []Place {
	return []Place{
		{ID: "bh-praca7", Name: "Praça Sete", Address: "Av. Afonso Pena, Centro", City: "Belo Horizonte", Reference: "Obelisco / Pirulito", Lat: -19.9191, Lon: -43.9386},
		{ID: "bh-savassi", Name: "Savassi", Address: "Praça Diogo de Vasconcelos", City: "Belo Horizonte", Reference: "Em frente à drogaria", Lat: -19.9389, Lon: -43.9371},
		{ID: "bh-rodoviaria", Name: "Rodoviária de BH", Address: "Praça Rio Branco, Centro", City: "Belo Horizonte", Reference: "Plataforma urbana", Lat: -19.9163, Lon: -43.9429},
		{ID: "bh-pampulha", Name: "Pampulha / Mineirão", Address: "Av. Antônio Abrahão Caram, 1001", City: "Belo Horizonte", Reference: "Esplanada Sul", Lat: -19.8659, Lon: -43.9711},
		{ID: "bh-ufmg", Name: "UFMG (Campus Pampulha)", Address: "Av. Antônio Carlos, 6627", City: "Belo Horizonte", Reference: "Portaria Antônio Carlos", Lat: -19.8700, Lon: -43.9675},
		{ID: "bh-bhshopping", Name: "BH Shopping", Address: "BR-356, 3049 - Belvedere", City: "Belo Horizonte", Reference: "Ponto coberto na marginal", Lat: -19.9746, Lon: -43.9447},
		{ID: "bh-joaoxxiii", Name: "Hospital João XXIII", Address: "Av. Alfredo Balena, 400", City: "Belo Horizonte", Reference: "Estação de transferência", Lat: -19.9277, Lon: -43.9301},
		{ID: "bh-barreiro", Name: "Estação Barreiro", Address: "Av. Afonso Vaz de Melo", City: "Belo Horizonte", Reference: "Terminal integrado", Lat: -19.9762, Lon: -44.0177},
		{ID: "bh-vendanova", Name: "Estação Venda Nova", Address: "Av. Padre Pedro Pinto, 2277", City: "Belo Horizonte", Reference: "Plataforma MOVE", Lat: -19.8147, Lon: -43.9570},
		{ID: "ct-eldorado", Name: "Estação Eldorado", Address: "Av. João César de Oliveira, 315", City: "Contagem", Reference: "Terminal Eldorado / Metrô", Lat: -19.9443, Lon: -44.0398},
		{ID: "ct-shopping", Name: "Shopping Contagem", Address: "Av. Severino Ballesteros, 850", City: "Contagem", Reference: "Acesso principal Cabral", Lat: -19.8749, Lon: -44.0226},
		{ID: "ct-industrial", Name: "Cidade Industrial", Address: "Av. Cardeal Eugênio Pacelli", City: "Contagem", Reference: "Próximo à Praça da Cemig", Lat: -19.9547, Lon: -44.0211},
		{ID: "ct-bigshopping", Name: "Big Shopping Contagem", Address: "Av. João César de Oliveira, 1275", City: "Contagem", Reference: "Ponto na avenida central", Lat: -19.9369, Lon: -44.0419},
		{ID: "rm-confins", Name: "Aeroporto de Confins", Address: "Rod. LMG-800, km 7,9", City: "Confins", Reference: "Desembarque / Conexão", Lat: -19.6337, Lon: -43.9686},
	}
}

func (m *MockProvider) Name() string {
	return "mock-rmbh"
}

func (m *MockProvider) ResolvePlace(ctx context.Context, query string, near location.Point) (Place, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return m.nearestPlace(near), nil
	}

	// Para endereços de rua explícitos (ex.: "rua jose martins borges 351"),
	// prioriza geocodificação real via OpenStreetMap quando habilitada.
	if m.osm != nil && looksLikeStreetAddress(q) {
		if geo, err := m.osm.Geocode(ctx, q, near); err == nil {
			return geo, nil
		}
	}

	if match, ok := m.matchCatalogStrong(q); ok {
		return match, nil
	}

	if m.osm != nil {
		if geo, err := m.osm.Geocode(ctx, q, near); err == nil {
			return geo, nil
		}
	}

	matches, err := m.SuggestPlaces(ctx, q, near, 1)
	if err != nil {
		return Place{}, err
	}
	if len(matches) > 0 && !looksLikeStreetAddress(q) {
		return matches[0], nil
	}

	// Fallback offline preservando o texto digitado.
	return Place{
		ID:        "custom-" + normalize(q),
		Name:      q,
		Address:   q,
		City:      "Belo Horizonte / Contagem",
		Reference: "Ponto mais próximo estimado",
		Lat:       near.Lat,
		Lon:       near.Lon,
	}, nil
}

func looksLikeStreetAddress(raw string) bool {
	n := normalize(raw)
	for _, r := range n {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	prefixes := []string{"rua ", "r. ", "r ", "av ", "av. ", "avenida ", "alameda ", "travessa ", "rodovia ", "rod. ", "estrada "}
	for _, p := range prefixes {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

func (m *MockProvider) matchCatalogStrong(query string) (Place, bool) {
	nq := normalize(query)
	if nq == "" {
		return Place{}, false
	}
	for _, p := range m.places {
		nameNorm := normalize(p.Name)
		if nameNorm == nq || strings.HasPrefix(nameNorm, nq) || strings.Contains(nameNorm, nq) {
			return p, true
		}
	}
	return Place{}, false
}

func (m *MockProvider) SuggestPlaces(_ context.Context, query string, _ location.Point, limit int) ([]Place, error) {
	nq := normalize(query)
	if nq == "" {
		if limit > 0 && limit < len(m.places) {
			return append([]Place(nil), m.places[:limit]...), nil
		}
		return append([]Place(nil), m.places...), nil
	}

	type scored struct {
		place Place
		score int
	}
	var results []scored
	tokens := strings.Fields(nq)

	for _, p := range m.places {
		haystack := normalize(p.Name + " " + p.Address + " " + p.City + " " + p.Reference)
		nameNorm := normalize(p.Name)
		score := 0

		switch {
		case nameNorm == nq:
			score = 100
		case strings.HasPrefix(nameNorm, nq):
			score = 80
		case strings.Contains(nameNorm, nq):
			score = 65
		case strings.Contains(haystack, nq):
			score = 50
		}

		for _, t := range tokens {
			if strings.Contains(nameNorm, t) {
				score += 20
			} else if strings.Contains(haystack, t) {
				score += 10
			}
		}

		if score > 0 {
			results = append(results, scored{place: p, score: score})
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		return results[i].score > results[j].score
	})

	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}

	out := make([]Place, len(results))
	for i, r := range results {
		out[i] = r.place
	}
	return out, nil
}

func (m *MockProvider) FindRoutes(ctx context.Context, q RouteQuery) ([]RouteOption, error) {
	baseTime := q.DepartureAt
	if baseTime.IsZero() {
		baseTime = time.Now()
	}

	origin := q.Origin
	// Quando a origem veio de last_origin.json (apenas rótulo manual sem endereço),
	// tenta geocodificar novamente para obter as coordenadas reais antes de buscar o ponto.
	if m.osm != nil && origin.ID == "manual" && origin.Address == "" && strings.TrimSpace(origin.Name) != "" {
		if resolved, err := m.ResolvePlace(ctx, origin.Name, origin.Point()); err == nil {
			origin = resolved
		}
	}

	dist := location.DistanceKm(origin.Point(), q.Destination.Point())
	if dist < 1.2 {
		dist = 3.5
	}

	originStop := m.resolveOriginStop(ctx, origin)

	midStop := Stop{
		ID:        "st-mid-transfer",
		Name:      "Estação de Transferência Central",
		Address:   "Av. Amazonas, Centro",
		Reference: "Plataforma B",
		Lat:       -19.9212,
		Lon:       -43.9410,
	}

	destStop := Stop{
		ID:        "st-dest-" + q.Destination.ID,
		Name:      "Ponto " + q.Destination.Name,
		Address:   q.Destination.Address,
		Reference: q.Destination.Reference,
		Lat:       q.Destination.Lat,
		Lon:       q.Destination.Lon,
	}

	// Templates de linhas reais da RMBH para tornar o protótipo verossímil.
	templates := []struct {
		lines      []string
		lineNames  []string
		agencies   []string
		waitMin    int
		extraMin   int
		fareCents  int
		note       string
		isTransfer bool
	}{
		{
			lines:      []string{"4110", "2420"},
			lineNames:  []string{"Dom Cabral / Belvedere", "Est. Eldorado / Centro"},
			agencies:   []string{"BHTrans/SUMOB", "TransCon"},
			waitMin:    5,
			extraMin:   8,
			fareCents:  1050,
			note:       "Mais rápida com baldeação",
			isTransfer: true,
		},
		{
			lines:     []string{"5106"},
			lineNames: []string{"Bandeirantes / BH Shopping"},
			agencies:  []string{"BHTrans/SUMOB"},
			waitMin:   8,
			extraMin:  14,
			fareCents: 575,
			note:      "Linha direta",
		},
		{
			lines:      []string{"SC02", "2104"},
			lineNames:  []string{"Circular Centro", "Nova Gameleira / BH Shopping"},
			agencies:   []string{"BHTrans/SUMOB", "BHTrans/SUMOB"},
			waitMin:    12,
			extraMin:   11,
			fareCents:  1150,
			note:       "Boa frequência",
			isTransfer: true,
		},
		{
			lines:     []string{"3052"},
			lineNames: []string{"Estação Diamante / BH Shopping"},
			agencies:  []string{"BHTrans/SUMOB"},
			waitMin:   17,
			extraMin:  18,
			fareCents: 575,
			note:      "Econômica (direta)",
		},
	}

	if q.Destination.ID == "rm-confins" || origin.ID == "rm-confins" {
		templates[0].lines = []string{"5250"}
		templates[0].lineNames = []string{"Conexão Aeroporto Convencional"}
		templates[0].agencies = []string{"DER-MG/ÓTIMO"}
		templates[0].fareCents = 2489
		templates[0].isTransfer = false
		templates[0].note = "Linha aeroporto"
	} else if strings.Contains(q.Destination.City, "Contagem") || strings.Contains(origin.City, "Contagem") {
		templates[0].lines = []string{"4110", "2420"}
		templates[0].fareCents = 1125
		templates[1].lines = []string{"6350"}
		templates[1].lineNames = []string{"Estação Eldorado / Vilarinho"}
		templates[1].agencies = []string{"TransCon"}
		templates[1].fareCents = 590
	}

	baseDuration := int(math.Round(dist*3.6)) + 8
	if baseDuration < 12 {
		baseDuration = 12
	}

	options := make([]RouteOption, 0, len(templates))
	for i, tpl := range templates {
		if q.MaxOptions > 0 && len(options) >= q.MaxOptions {
			break
		}
		departAt := baseTime.Add(time.Duration(tpl.waitMin) * time.Minute)
		if q.Scheduled {
			departAt = baseTime.Add(time.Duration(i*15) * time.Minute)
		}

		legs := make([]Leg, len(tpl.lines))
		for j, code := range tpl.lines {
			board := originStop
			alight := destStop
			if tpl.isTransfer && j == 0 {
				alight = midStop
			} else if tpl.isTransfer && j == 1 {
				board = midStop
			}
			legDur := (baseDuration + tpl.extraMin) / len(tpl.lines)
			legs[j] = Leg{
				LineCode:        code,
				LineName:        tpl.lineNames[j],
				Agency:          tpl.agencies[j],
				BoardingStop:    board,
				AlightingStop:   alight,
				DurationMinutes: legDur,
				FareCents:       tpl.fareCents / len(tpl.lines),
			}
		}

		options = append(options, RouteOption{
			ID:             fmt.Sprintf("mock-%d-%s", i, strings.Join(tpl.lines, "-")),
			Legs:           legs,
			Origin:         origin,
			Destination:    q.Destination,
			DepartAt:       departAt,
			Duration:       time.Duration(baseDuration+tpl.extraMin) * time.Minute,
			TotalFareCents: tpl.fareCents,
			Realtime:       !q.Scheduled,
			Scheduled:      q.Scheduled,
			Provider:       m.Name(),
			Note:           tpl.note,
		})
	}

	return options, nil
}

func (m *MockProvider) resolveOriginStop(ctx context.Context, origin Place) Stop {
	// 1. Busca o ponto de ônibus real mais próximo via OpenStreetMap/Nominatim.
	if m.osm != nil {
		if stop, err := m.osm.FindNearestBusStop(ctx, origin.Point()); err == nil && stop.Address != "" {
			return stop
		}
	}

	// 2. Fallback offline: se a origem já possui um endereço real do catálogo, usa-o.
	if origin.Address != "" && origin.Address != "Endereço aproximado (RMBH)" {
		ref := origin.Reference
		if ref == "" {
			ref = "Ponto mais próximo do local de partida"
		}
		return Stop{
			ID:        "st-orig-" + origin.ID,
			Name:      "Ponto " + origin.Name,
			Address:   origin.Address,
			Reference: ref,
			Lat:       origin.Lat,
			Lon:       origin.Lon,
		}
	}

	// 3. Fallback offline para coordenadas GPS/origem sem endereço:
	// usa o ponto cadastrado mais próximo por distância geodésica.
	nearest := m.nearestPlace(origin.Point())
	dist := location.DistanceKm(origin.Point(), nearest.Point())
	ref := fmt.Sprintf("%s do ponto de partida", formatDistanceLabel(dist))
	if nearest.Reference != "" {
		ref = fmt.Sprintf("%s (%s)", ref, nearest.Reference)
	}
	return Stop{
		ID:        "st-near-" + nearest.ID,
		Name:      "Ponto " + nearest.Name,
		Address:   nearest.Address,
		Reference: ref,
		Lat:       nearest.Lat,
		Lon:       nearest.Lon,
	}
}

func (m *MockProvider) GetLiveStatus(_ context.Context, option RouteOption) (LiveStatus, error) {
	now := time.Now()
	next := option.DepartAt
	status := "No horário"
	msg := "Acompanhe a aproximação pelo código da linha."

	// Em modo tempo real, simula pequena atualização de telemetria ao pressionar 'r'.
	if !option.Scheduled {
		remaining := next.Sub(now)
		switch {
		case remaining <= 90*time.Second:
			status = "Em aproximação"
			msg = "Veículo próximo ao ponto de embarque."
		case remaining <= 6*time.Minute:
			status = "A caminho"
			msg = "Previsão atualizada em tempo real."
		default:
			status = "Programado"
			msg = "Aguardando saída do terminal de origem."
		}
	} else {
		status = "Agendado"
		msg = "Lembrete ativo para o horário programado."
	}

	vehicle := "Veículo #" + strings.ReplaceAll(option.LineChain(), " > ", "")
	if len(option.Legs) > 0 {
		vehicle = fmt.Sprintf("Linha %s (%s)", option.Legs[0].LineCode, option.Legs[0].Agency)
	}

	return LiveStatus{
		Option:          option,
		StatusLabel:     status,
		NextDepartureAt: next,
		BoardingStop:    option.FirstStop(),
		VehicleLabel:    vehicle,
		Message:         msg,
		UpdatedAt:       now,
	}, nil
}

func (m *MockProvider) nearestPlace(p location.Point) Place {
	best := m.places[0]
	bestDist := location.DistanceKm(p, best.Point())
	for _, candidate := range m.places[1:] {
		if d := location.DistanceKm(p, candidate.Point()); d < bestDist {
			best = candidate
			bestDist = d
		}
	}
	return best
}

func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsMark(r) {
			continue
		}
		switch r {
		case 'á', 'à', 'ã', 'â', 'ä':
			r = 'a'
		case 'é', 'è', 'ê', 'ë':
			r = 'e'
		case 'í', 'ì', 'î', 'ï':
			r = 'i'
		case 'ó', 'ò', 'õ', 'ô', 'ö':
			r = 'o'
		case 'ú', 'ù', 'û', 'ü':
			r = 'u'
		case 'ç':
			r = 'c'
		}
		b.WriteRune(r)
	}
	return b.String()
}
