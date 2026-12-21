package location

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// SourceFlag indica origem vinda de flags CLI (--lat / --lon).
	SourceFlag = "flag"
	// SourceEnv indica origem vinda de variáveis de ambiente (ONEBUS_LAT / ONEBUS_LON).
	SourceEnv = "env"
	// SourceTermux indica origem vinda do arquivo JSON do Termux (location.json).
	SourceTermux = "termux"
	// SourceManual indica origem definida manualmente pelo usuário na sessão (tecla L).
	SourceManual = "manual"
	// SourceLastOrigin indica origem recuperada de last_origin.json.
	SourceLastOrigin = "last_origin"
	// SourceUnset indica que nenhuma localização foi definida.
	SourceUnset = "unset"

	// RecentThreshold define até quando o GPS é considerado recente.
	RecentThreshold = 15 * time.Minute
	// OldThreshold define a partir de quando o GPS é considerado muito antigo.
	OldThreshold = 24 * time.Hour

	// RemoteGPSTimeout é o timeout curto para fetch remoto via ONEBUS_LOCATION_CMD.
	RemoteGPSTimeout = 4 * time.Second
)

// ErrNoLocationCmd indica que ONEBUS_LOCATION_CMD não está configurada.
var ErrNoLocationCmd = errors.New("ONEBUS_LOCATION_CMD não configurada")

// Freshness representa o estado de validade do timestamp updated_at.
type Freshness int

const (
	FreshnessUnknown Freshness = iota // ausente ou inválido
	FreshnessRecent                   // <= 15 min
	FreshnessStale                    // > 15 min e <= 24 h
	FreshnessOld                      // > 24 h
)

// Point representa uma coordenada geográfica com rótulo e origem de leitura.
type Point struct {
	Lat       float64   `json:"lat"`
	Lon       float64   `json:"lon"`
	Label     string    `json:"label,omitempty"`
	Source    string    `json:"source,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// IsDefined informa se o ponto possui uma localização ativa válida.
func (p Point) IsDefined() bool {
	return p.Source != "" && p.Source != SourceUnset
}

// DisplayLabel retorna um nome curto adequado para terminais estreitos.
func (p Point) DisplayLabel() string {
	if !p.IsDefined() {
		return "Local não definido"
	}
	if strings.TrimSpace(p.Label) != "" {
		return strings.TrimSpace(p.Label)
	}
	if p.Source == SourceTermux {
		return "GPS Termux"
	}
	return fmt.Sprintf("%.4f, %.4f", p.Lat, p.Lon)
}

// FreshnessAt avalia a validade do timestamp updated_at em relação a now.
func (p Point) FreshnessAt(now time.Time) Freshness {
	if p.UpdatedAt.IsZero() {
		return FreshnessUnknown
	}
	age := now.Sub(p.UpdatedAt)
	if age <= RecentThreshold {
		return FreshnessRecent
	}
	if age > OldThreshold {
		return FreshnessOld
	}
	return FreshnessStale
}

// DisplayWithFreshness retorna o rótulo com indicador discreto de validade do GPS.
func (p Point) DisplayWithFreshness(now time.Time) string {
	if !p.IsDefined() {
		return "Local não definido"
	}
	base := p.DisplayLabel()
	if p.Source != SourceTermux {
		return base
	}
	switch p.FreshnessAt(now) {
	case FreshnessUnknown:
		return base + " [?]"
	case FreshnessStale:
		return fmt.Sprintf("%s (há %s)", base, formatAge(now.Sub(p.UpdatedAt)))
	case FreshnessOld:
		return base + " (GPS antigo)"
	default:
		return base
	}
}

func formatAge(d time.Duration) string {
	if d < time.Minute {
		return "<1m"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	hours := int(d.Hours())
	if hours < 24 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dd", hours/24)
}

// DefaultPoint é mantido como referência de centro de BH para provedores e testes.
var DefaultPoint = Point{
	Lat:    -19.9191,
	Lon:    -43.9386,
	Label:  "Praça Sete, BH",
	Source: SourceManual,
}

// UnsetPoint representa o estado inicial sem localização definida.
var UnsetPoint = Point{
	Source: SourceUnset,
}

// Config controla as fontes aceitas pelo Resolver.
type Config struct {
	FlagLat      *float64
	FlagLon      *float64
	FlagLabel    string
	LocationFile string
	LocationCmd  string
	StateFile    string
}

// Resolver resolve a localização atual respeitando a prioridade:
// 1. Flags CLI (--lat / --lon)
// 2. Variáveis de ambiente (ONEBUS_LAT / ONEBUS_LON)
// 3. Arquivo JSON do Termux (--location-file ou ONEBUS_LOCATION_FILE ou ~/.config/onebus/location.json)
// 4. Último local manual salvo (~/.config/onebus/last_origin.json)
// 5. Estado "Local não definido" (source = unset)
type Resolver struct {
	cfg Config
}

// NewResolver cria um Resolver com caminhos padrão em ~/.config/onebus/.
func NewResolver(cfg Config) *Resolver {
	if cfg.StateFile == "" {
		cfg.StateFile = defaultConfigPath("last_origin.json")
	}
	if cfg.LocationFile == "" {
		if envFile := strings.TrimSpace(os.Getenv("ONEBUS_LOCATION_FILE")); envFile != "" {
			cfg.LocationFile = envFile
		} else {
			cfg.LocationFile = defaultConfigPath("location.json")
		}
	}
	if cfg.LocationCmd == "" {
		cfg.LocationCmd = strings.TrimSpace(os.Getenv("ONEBUS_LOCATION_CMD"))
	}
	return &Resolver{cfg: cfg}
}

// HasLocationCmd informa se há um comando configurado em ONEBUS_LOCATION_CMD.
func (r *Resolver) HasLocationCmd() bool {
	return strings.TrimSpace(r.cfg.LocationCmd) != ""
}

// Current retorna a localização atual usando time.Now().
func (r *Resolver) Current() (Point, error) {
	return r.CurrentAt(time.Now())
}

// CurrentAt retorna a localização atual avaliando a validade do GPS em relação a now.
func (r *Resolver) CurrentAt(now time.Time) (Point, error) {
	// 1. Flags CLI
	if r.cfg.FlagLat != nil && r.cfg.FlagLon != nil {
		p := Point{
			Lat:       *r.cfg.FlagLat,
			Lon:       *r.cfg.FlagLon,
			Label:     strings.TrimSpace(r.cfg.FlagLabel),
			Source:    SourceFlag,
			UpdatedAt: now,
		}
		if err := validatePoint(p); err != nil {
			return Point{}, err
		}
		return p, nil
	}

	// 2. Variáveis de ambiente (ONEBUS_LAT / ONEBUS_LON)
	if latStr, lonStr := strings.TrimSpace(os.Getenv("ONEBUS_LAT")), strings.TrimSpace(os.Getenv("ONEBUS_LON")); latStr != "" && lonStr != "" {
		lat, errLat := strconv.ParseFloat(latStr, 64)
		lon, errLon := strconv.ParseFloat(lonStr, 64)
		if errLat == nil && errLon == nil {
			p := Point{
				Lat:       lat,
				Lon:       lon,
				Label:     strings.TrimSpace(os.Getenv("ONEBUS_LABEL")),
				Source:    SourceEnv,
				UpdatedAt: now,
			}
			if err := validatePoint(p); err == nil {
				return p, nil
			}
		}
	}

	// 3. Arquivo JSON do Termux
	if r.cfg.LocationFile != "" {
		if p, err := readPointFile(r.cfg.LocationFile, SourceTermux); err == nil {
			if p.FreshnessAt(now) == FreshnessOld && r.cfg.StateFile != "" {
				if last, errLast := readPointFile(r.cfg.StateFile, SourceLastOrigin); errLast == nil {
					if !last.UpdatedAt.IsZero() && last.UpdatedAt.After(p.UpdatedAt) {
						return last, nil
					}
				}
			}
			return p, nil
		}
	}

	// 4. Último local manual salvo (last_origin.json)
	if r.cfg.StateFile != "" {
		if p, err := readPointFile(r.cfg.StateFile, SourceLastOrigin); err == nil {
			return p, nil
		}
	}

	// 5. Estado "Local não definido"
	return UnsetPoint, nil
}

// ReadGPSFile relê diretamente o arquivo de localização do Termux.
func (r *Resolver) ReadGPSFile() (Point, error) {
	if r.cfg.LocationFile == "" {
		return Point{}, errors.New("arquivo de localização não configurado")
	}
	return readPointFile(r.cfg.LocationFile, SourceTermux)
}

// FetchRemoteGPS executa ONEBUS_LOCATION_CMD com timeout curto, faz o parse de
// latitude/longitude no JSON retornado, atualiza location.json e retorna o ponto.
func (r *Resolver) FetchRemoteGPS(ctx context.Context) (Point, error) {
	cmdStr := strings.TrimSpace(r.cfg.LocationCmd)
	if cmdStr == "" {
		return Point{}, ErrNoLocationCmd
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, RemoteGPSTimeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", cmdStr)
	out, err := cmd.Output()
	if err != nil {
		return Point{}, fmt.Errorf("falha ao executar comando de GPS: %w", err)
	}

	p, err := parseTermuxLocationJSON(out, time.Now())
	if err != nil {
		return Point{}, err
	}

	if err := r.SaveGPS(p); err != nil {
		return Point{}, err
	}
	return p, nil
}

// SaveGPS persiste o ponto obtido do GPS no arquivo location.json.
func (r *Resolver) SaveGPS(p Point) error {
	if r.cfg.LocationFile == "" {
		return errors.New("arquivo de localização não configurado")
	}
	if strings.TrimSpace(p.Label) == "" {
		p.Label = "GPS Termux"
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now()
	}
	p.Source = SourceTermux

	if err := os.MkdirAll(filepath.Dir(r.cfg.LocationFile), 0o755); err != nil {
		return err
	}
	payload := struct {
		Lat       float64 `json:"lat"`
		Lon       float64 `json:"lon"`
		Label     string  `json:"label"`
		UpdatedAt string  `json:"updated_at"`
	}{
		Lat:       p.Lat,
		Lon:       p.Lon,
		Label:     p.Label,
		UpdatedAt: p.UpdatedAt.Format(time.RFC3339),
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.cfg.LocationFile, data, 0o600)
}

// ClearManual remove o override manual salvo em last_origin.json, se existir.
func (r *Resolver) ClearManual() error {
	if r.cfg.StateFile == "" {
		return nil
	}
	if err := os.Remove(r.cfg.StateFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func parseTermuxLocationJSON(raw []byte, now time.Time) (Point, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return Point{}, errors.New("resposta JSON de GPS vazia")
	}
	var payload struct {
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return Point{}, fmt.Errorf("JSON de GPS inválido: %w", err)
	}
	if payload.Latitude == nil || payload.Longitude == nil {
		return Point{}, errors.New("JSON de GPS sem latitude/longitude")
	}
	p := Point{
		Lat:       *payload.Latitude,
		Lon:       *payload.Longitude,
		Label:     "GPS Termux",
		Source:    SourceTermux,
		UpdatedAt: now,
	}
	if err := validatePoint(p); err != nil {
		return Point{}, err
	}
	return p, nil
}

// Save persiste o ponto como último local manual conhecido (last_origin.json).
func (r *Resolver) Save(p Point) error {
	return r.SaveManual(p)
}

// SaveManual grava o local definido manualmente pelo usuário em last_origin.json.
func (r *Resolver) SaveManual(p Point) error {
	if r.cfg.StateFile == "" {
		return nil
	}
	if !p.IsDefined() {
		return nil
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now()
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

// rawPoint aceita updated_at opcional ou inválido sem rejeitar as coordenadas.
type rawPoint struct {
	Lat       float64         `json:"lat"`
	Lon       float64         `json:"lon"`
	Label     string          `json:"label,omitempty"`
	Source    string          `json:"source,omitempty"`
	UpdatedAt json.RawMessage `json:"updated_at,omitempty"`
}

// readPointFile aceita JSON {"lat":...,"lon":...,"label":...,"updated_at":...} ou texto "lat,lon" / "lat,lon|label".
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
		var rp rawPoint
		if err := json.Unmarshal([]byte(trimmed), &rp); err != nil {
			return Point{}, err
		}
		p.Lat = rp.Lat
		p.Lon = rp.Lon
		p.Label = rp.Label
		if len(rp.UpdatedAt) > 0 {
			var ts string
			if err := json.Unmarshal(rp.UpdatedAt, &ts); err == nil {
				ts = strings.TrimSpace(ts)
				if ts != "" {
					if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
						p.UpdatedAt = parsed
					} else if parsed, err := time.Parse(time.RFC3339Nano, ts); err == nil {
						p.UpdatedAt = parsed
					}
				}
			}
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
