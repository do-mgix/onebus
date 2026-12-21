package location

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Point representa uma coordenada geográfica com rótulo e origem de leitura.
type Point struct {
	Lat       float64   `json:"lat"`
	Lon       float64   `json:"lon"`
	Label     string    `json:"label,omitempty"`
	Source    string    `json:"source,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// DisplayLabel retorna um nome curto adequado para terminais estreitos.
func (p Point) DisplayLabel() string {
	if strings.TrimSpace(p.Label) != "" {
		return strings.TrimSpace(p.Label)
	}
	return fmt.Sprintf("%.4f, %.4f", p.Lat, p.Lon)
}

// DefaultPoint é usado apenas quando nenhuma fonte externa ou cache local existe.
var DefaultPoint = Point{
	Lat:    -19.9191,
	Lon:    -43.9386,
	Label:  "Praça Sete, BH",
	Source: "fallback",
}

// Config controla as fontes aceitas pelo Resolver.
type Config struct {
	FlagLat      *float64
	FlagLon      *float64
	FlagLabel    string
	LocationFile string
	StateFile    string
}

// Resolver resolve a localização atual respeitando a prioridade:
// 1. Flags CLI (--lat / --lon)
// 2. Variáveis de ambiente (ONEBUS_LAT / ONEBUS_LON)
// 3. Arquivo local de coordenadas (--location-file ou ONEBUS_LOCATION_FILE ou padrão)
// 4. Último local salvo (last_location.json)
// 5. Fallback padrão (Praça Sete, BH)
type Resolver struct {
	cfg Config
}

// NewResolver cria um Resolver com caminhos padrão em ~/.config/onebus/.
func NewResolver(cfg Config) *Resolver {
	if cfg.StateFile == "" {
		cfg.StateFile = defaultConfigPath("last_location.json")
	}
	if cfg.LocationFile == "" {
		if envFile := strings.TrimSpace(os.Getenv("ONEBUS_LOCATION_FILE")); envFile != "" {
			cfg.LocationFile = envFile
		} else {
			cfg.LocationFile = defaultConfigPath("location.json")
		}
	}
	return &Resolver{cfg: cfg}
}

// Current retorna a localização atual e salva em cache quando vem de uma fonte ativa.
func (r *Resolver) Current() (Point, error) {
	// 1. Flags CLI
	if r.cfg.FlagLat != nil && r.cfg.FlagLon != nil {
		p := Point{
			Lat:       *r.cfg.FlagLat,
			Lon:       *r.cfg.FlagLon,
			Label:     strings.TrimSpace(r.cfg.FlagLabel),
			Source:    "flag",
			UpdatedAt: time.Now(),
		}
		if err := validatePoint(p); err != nil {
			return Point{}, err
		}
		_ = r.Save(p)
		return p, nil
	}

	// 2. Variáveis de ambiente
	if latStr, lonStr := strings.TrimSpace(os.Getenv("ONEBUS_LAT")), strings.TrimSpace(os.Getenv("ONEBUS_LON")); latStr != "" && lonStr != "" {
		lat, errLat := strconv.ParseFloat(latStr, 64)
		lon, errLon := strconv.ParseFloat(lonStr, 64)
		if errLat != nil || errLon != nil {
			return Point{}, fmt.Errorf("coordenadas inválidas em ONEBUS_LAT/ONEBUS_LON: %q, %q", latStr, lonStr)
		}
		p := Point{
			Lat:       lat,
			Lon:       lon,
			Label:     strings.TrimSpace(os.Getenv("ONEBUS_LABEL")),
			Source:    "env",
			UpdatedAt: time.Now(),
		}
		if err := validatePoint(p); err != nil {
			return Point{}, err
		}
		_ = r.Save(p)
		return p, nil
	}

	// 3. Arquivo local de coordenadas (atualizado externamente por script/Termux/cron)
	if r.cfg.LocationFile != "" {
		if p, err := readPointFile(r.cfg.LocationFile, "file"); err == nil {
			_ = r.Save(p)
			return p, nil
		}
	}

	// 4. Último local salvo
	if r.cfg.StateFile != "" {
		if p, err := readPointFile(r.cfg.StateFile, "last_saved"); err == nil {
			return p, nil
		}
	}

	// 5. Fallback
	p := DefaultPoint
	p.UpdatedAt = time.Now()
	return p, nil
}

// Save persiste o ponto como último local conhecido.
func (r *Resolver) Save(p Point) error {
	if r.cfg.StateFile == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(r.cfg.StateFile), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.cfg.StateFile, data, 0o600)
}

// readPointFile aceita JSON {"lat":...,"lon":...,"label":...} ou texto "lat,lon" / "lat,lon|label".
func readPointFile(path, source string) (Point, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Point{}, err
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return Point{}, errors.New("arquivo de localização vazio")
	}

	var p Point
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &p); err != nil {
			return Point{}, err
		}
	} else {
		// Formato texto simples: "-19.9191,-43.9386" ou "-19.9191,-43.9386|Savassi"
		coordPart := trimmed
		if idx := strings.Index(trimmed, "|"); idx >= 0 {
			coordPart = strings.TrimSpace(trimmed[:idx])
			p.Label = strings.TrimSpace(trimmed[idx+1:])
		}
		sep := ","
		if !strings.Contains(coordPart, ",") {
			sep = " "
		}
		parts := strings.FieldsFunc(coordPart, func(r rune) bool {
			return string(r) == sep || r == '\t' || r == ' '
		})
		if len(parts) < 2 {
			return Point{}, fmt.Errorf("formato de coordenadas inválido em %s", path)
		}
		lat, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil {
			return Point{}, err
		}
		lon, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil {
			return Point{}, err
		}
		p.Lat = lat
		p.Lon = lon
	}

	if err := validatePoint(p); err != nil {
		return Point{}, err
	}
	p.Source = source
	if p.UpdatedAt.IsZero() {
		if info, err := os.Stat(path); err == nil {
			p.UpdatedAt = info.ModTime()
		} else {
			p.UpdatedAt = time.Now()
		}
	}
	return p, nil
}

func validatePoint(p Point) error {
	if p.Lat < -90 || p.Lat > 90 || p.Lon < -180 || p.Lon > 180 {
		return fmt.Errorf("coordenadas fora do intervalo válido: lat=%.6f lon=%.6f", p.Lat, p.Lon)
	}
	return nil
}

func defaultConfigPath(name string) string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "onebus", name)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "onebus", name)
}

// DistanceKm calcula a distância aproximada em quilômetros via fórmula de Haversine.
func DistanceKm(a, b Point) float64 {
	const earthRadiusKm = 6371.0
	dLat := degToRad(b.Lat - a.Lat)
	dLon := degToRad(b.Lon - a.Lon)
	lat1 := degToRad(a.Lat)
	lat2 := degToRad(b.Lat)

	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(h))
}

func degToRad(d float64) float64 {
	return d * math.Pi / 180.0
}
