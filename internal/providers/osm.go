package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/onebus/onebus/internal/location"
)

const (
	defaultNominatimURL = "https://nominatim.openstreetmap.org"
	osmHTTPTimeout      = 4 * time.Second
	osmUserAgent        = "onebus/1.0 (+https://github.com/onebus/onebus)"
	// Bounding box da Região Metropolitana de Belo Horizonte (lonW,latN,lonE,latS).
	rmbhViewbox = "-44.30,-19.55,-43.75,-20.15"
)

// OSMClient consulta a API Nominatim do OpenStreetMap para geocodificar
// endereços livres e localizar o ponto de ônibus mais próximo.
type OSMClient struct {
	baseURL    string
	httpClient *http.Client

	mu          sync.Mutex
	geoCache    map[string]Place
	stopCache   map[string]Stop
}

// NewOSMClient cria um cliente Nominatim com cache em memória e timeout curto.
func NewOSMClient(baseURL string) *OSMClient {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultNominatimURL
	}
	return &OSMClient{
		baseURL: base,
		httpClient: &http.Client{
			Timeout: osmHTTPTimeout,
		},
		geoCache:  make(map[string]Place),
		stopCache: make(map[string]Stop),
	}
}

type nominatimResult struct {
	OSMType     string           `json:"osm_type"`
	OSMID       int64            `json:"osm_id"`
	Lat         string           `json:"lat"`
	Lon         string           `json:"lon"`
	Class       string           `json:"class"`
	Type        string           `json:"type"`
	Name        string           `json:"name"`
	DisplayName string           `json:"display_name"`
	Address     nominatimAddress `json:"address"`
}

type nominatimAddress struct {
	Road          string `json:"road"`
	Pedestrian    string `json:"pedestrian"`
	Footway       string `json:"footway"`
	HouseNumber   string `json:"house_number"`
	Suburb        string `json:"suburb"`
	Neighbourhood string `json:"neighbourhood"`
	Quarter       string `json:"quarter"`
	CityDistrict  string `json:"city_district"`
	City          string `json:"city"`
	Town          string `json:"town"`
	Municipality  string `json:"municipality"`
}

// Geocode resolve um endereço ou local textual para coordenadas reais na RMBH/BR.
func (c *OSMClient) Geocode(ctx context.Context, query string, _ location.Point) (Place, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return Place{}, errors.New("endereço vazio")
	}
	cacheKey := normalize(q)

	c.mu.Lock()
	if cached, ok := c.geoCache[cacheKey]; ok {
		c.mu.Unlock()
		return cached, nil
	}
	c.mu.Unlock()

	results, err := c.search(ctx, url.Values{
		"format":         {"json"},
		"addressdetails": {"1"},
		"limit":          {"3"},
		"countrycodes":   {"br"},
		"viewbox":        {rmbhViewbox},
		"bounded":        {"1"},
		"q":              {q},
	})
	if err != nil {
		return Place{}, err
	}
	if len(results) == 0 {
		results, err = c.search(ctx, url.Values{
			"format":         {"json"},
			"addressdetails": {"1"},
			"limit":          {"3"},
			"countrycodes":   {"br"},
			"q":              {q + ", Minas Gerais"},
		})
		if err != nil {
			return Place{}, err
		}
	}
	if len(results) == 0 {
		return Place{}, fmt.Errorf("endereço não encontrado: %s", q)
	}

	best := results[0]
	lat, lon, err := parseLatLon(best.Lat, best.Lon)
	if err != nil {
		return Place{}, err
	}

	addr := formatNominatimAddress(best.Address, best.DisplayName)
	name := strings.TrimSpace(best.Name)
	if name == "" {
		name = q
	} else if best.Address.HouseNumber != "" && !strings.Contains(name, best.Address.HouseNumber) {
		name = fmt.Sprintf("%s, %s", name, best.Address.HouseNumber)
	}

	place := Place{
		ID:      fmt.Sprintf("osm-%d", best.OSMID),
		Name:    name,
		Address: addr,
		City:    firstNonEmpty(best.Address.City, best.Address.Town, best.Address.Municipality, "RMBH"),
		Lat:     lat,
		Lon:     lon,
	}

	c.mu.Lock()
	c.geoCache[cacheKey] = place
	c.mu.Unlock()
	return place, nil
}

// FindNearestBusStop localiza o ponto de ônibus real (highway=bus_stop) mais
// próximo do ponto de partida informado.
func (c *OSMClient) FindNearestBusStop(ctx context.Context, origin location.Point) (Stop, error) {
	if !origin.IsDefined() && origin.Lat == 0 && origin.Lon == 0 {
		return Stop{}, errors.New("coordenada de origem indefinida")
	}

	cacheKey := fmt.Sprintf("%.4f,%.4f", origin.Lat, origin.Lon)
	c.mu.Lock()
	if cached, ok := c.stopCache[cacheKey]; ok {
		c.mu.Unlock()
		return cached, nil
	}
	c.mu.Unlock()

	var results []nominatimResult
	var err error
	for _, delta := range []float64{0.008, 0.02} {
		viewbox := fmt.Sprintf("%.6f,%.6f,%.6f,%.6f",
			origin.Lon-delta,
			origin.Lat+delta,
			origin.Lon+delta,
			origin.Lat-delta,
		)
		results, err = c.search(ctx, url.Values{
			"format":         {"json"},
			"addressdetails": {"1"},
			"limit":          {"40"},
			"viewbox":        {viewbox},
			"bounded":        {"1"},
			"q":              {"[highway=bus_stop]"},
		})
		if err != nil {
			return Stop{}, err
		}
		if len(results) > 0 {
			break
		}
	}

	if len(results) == 0 {
		return Stop{}, errors.New("nenhum ponto de ônibus próximo encontrado")
	}

	var best Stop
	bestDist := math.MaxFloat64
	found := false

	for _, r := range results {
		lat, lon, err := parseLatLon(r.Lat, r.Lon)
		if err != nil {
			continue
		}
		d := location.DistanceKm(origin, location.Point{Lat: lat, Lon: lon})
		if d < bestDist {
			bestDist = d
			found = true

			addr := formatNominatimAddress(r.Address, r.DisplayName)
			road := abbreviateStreet(firstNonEmpty(r.Address.Road, r.Address.Pedestrian, r.Address.Footway))
			stopName := strings.TrimSpace(r.Name)
			if stopName == "" {
				if road != "" {
					stopName = "Ponto " + road
				} else if addr != "" {
					stopName = "Ponto " + addr
				} else {
					stopName = "Ponto de ônibus mais próximo"
				}
			}

			best = Stop{
				ID:        fmt.Sprintf("osm-stop-%d", r.OSMID),
				Name:      stopName,
				Address:   addr,
				Reference: fmt.Sprintf("%s do ponto de partida", formatDistanceLabel(d)),
				Lat:       lat,
				Lon:       lon,
			}
		}
	}

	if !found {
		return Stop{}, errors.New("nenhum ponto de ônibus válido encontrado")
	}

	c.mu.Lock()
	c.stopCache[cacheKey] = best
	c.mu.Unlock()
	return best, nil
}

func (c *OSMClient) search(ctx context.Context, params url.Values) ([]nominatimResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, osmHTTPTimeout)
		defer cancel()
	}

	endpoint := c.baseURL + "/search?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", osmUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nominatim retornou HTTP %d", resp.StatusCode)
	}

	var results []nominatimResult
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return nil, err
	}
	return results, nil
}

func parseLatLon(latStr, lonStr string) (float64, float64, error) {
	lat, err := strconv.ParseFloat(strings.TrimSpace(latStr), 64)
	if err != nil {
		return 0, 0, err
	}
	lon, err := strconv.ParseFloat(strings.TrimSpace(lonStr), 64)
	if err != nil {
		return 0, 0, err
	}
	return lat, lon, nil
}

func formatNominatimAddress(a nominatimAddress, fallbackDisplay string) string {
	road := abbreviateStreet(firstNonEmpty(a.Road, a.Pedestrian, a.Footway))
	suburb := firstNonEmpty(a.Suburb, a.Neighbourhood, a.Quarter, a.CityDistrict)
	city := firstNonEmpty(a.City, a.Town, a.Municipality)

	var parts []string
	if road != "" {
		if num := strings.TrimSpace(a.HouseNumber); num != "" {
			parts = append(parts, fmt.Sprintf("%s, %s", road, num))
		} else {
			parts = append(parts, road)
		}
	}
	if suburb != "" && !strings.EqualFold(suburb, road) {
		parts = append(parts, suburb)
	}
	if city != "" {
		parts = append(parts, city)
	}

	if len(parts) > 0 {
		if len(parts) >= 2 {
			return parts[0] + " - " + strings.Join(parts[1:], ", ")
		}
		return parts[0]
	}

	// Fallback limpo a partir do display_name (primeiros 3 segmentos relevantes).
	segs := strings.Split(fallbackDisplay, ",")
	var clean []string
	for _, s := range segs {
		s = strings.TrimSpace(s)
		if s != "" {
			clean = append(clean, s)
		}
		if len(clean) == 3 {
			break
		}
	}
	return abbreviateStreet(strings.Join(clean, ", "))
}

func abbreviateStreet(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(s, "Avenida "):
		return "Av. " + strings.TrimPrefix(s, "Avenida ")
	case strings.HasPrefix(s, "avenida "):
		return "Av. " + strings.TrimPrefix(s, "avenida ")
	case strings.HasPrefix(s, "Rodovia "):
		return "Rod. " + strings.TrimPrefix(s, "Rodovia ")
	default:
		return s
	}
}

func formatDistanceLabel(km float64) string {
	meters := km * 1000
	if meters < 1000 {
		if meters < 100 {
			m := int(math.Round(meters))
			if m < 10 {
				m = 10
			}
			return fmt.Sprintf("~%dm", m)
		}
		m := int(math.Round(meters/10.0)) * 10
		return fmt.Sprintf("~%dm", m)
	}
	return fmt.Sprintf("~%.1fkm", km)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
