package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/onebus/onebus/internal/location"
	"github.com/onebus/onebus/internal/providers"
	"github.com/onebus/onebus/internal/ui"
)

func main() {
	var (
		latStr       = flag.String("lat", "", "latitude atual (sobrepõe env/arquivo)")
		lonStr       = flag.String("lon", "", "longitude atual (sobrepõe env/arquivo)")
		label        = flag.String("label", "", "rótulo opcional para a localização atual")
		locationFile = flag.String("location-file", "", "arquivo com coordenadas (JSON ou 'lat,lon|rótulo')")
		providerName = flag.String("provider", "mock", "provedor: mock | pbh | transcon | otimo")
		checkLoc     = flag.Bool("check-location", false, "mostra a localização resolvida e encerra")
	)
	flag.Parse()

	cfg := location.Config{
		FlagLabel:    *label,
		LocationFile: *locationFile,
	}

	if *latStr != "" || *lonStr != "" {
		if *latStr == "" || *lonStr == "" {
			fmt.Fprintln(os.Stderr, "erro: informe --lat e --lon juntos")
			os.Exit(1)
		}
		var lat, lon float64
		if _, err := fmt.Sscanf(*latStr, "%f", &lat); err != nil {
			fmt.Fprintf(os.Stderr, "erro: latitude inválida: %s\n", *latStr)
			os.Exit(1)
		}
		if _, err := fmt.Sscanf(*lonStr, "%f", &lon); err != nil {
			fmt.Fprintf(os.Stderr, "erro: longitude inválida: %s\n", *lonStr)
			os.Exit(1)
		}
		cfg.FlagLat = &lat
		cfg.FlagLon = &lon
	}

	resolver := location.NewResolver(cfg)
	pt, err := resolver.Current()
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro ao resolver localização: %v\n", err)
		os.Exit(1)
	}

	if *checkLoc {
		if !pt.IsDefined() {
			fmt.Println("Local não definido [fonte=unset]")
			return
		}
		fmt.Printf("%s (%.6f, %.6f) [fonte=%s]\n", pt.DisplayWithFreshness(time.Now()), pt.Lat, pt.Lon, pt.Source)
		return
	}

	provider, err := selectProvider(*providerName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro: %v\n", err)
		os.Exit(1)
	}

	model := ui.NewModel(provider, resolver, pt)
	prog := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "erro ao executar onebus: %v\n", err)
		os.Exit(1)
	}
}

func selectProvider(name string) (providers.TransitProvider, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "mock":
		return providers.NewMockProviderWithOSM(os.Getenv("ONEBUS_NOMINATIM_URL")), nil
	case "pbh", "sumob":
		return providers.NewPBHProvider(os.Getenv("ONEBUS_PBH_GTFS"), os.Getenv("ONEBUS_PBH_GTFSRT_URL")), nil
	case "transcon", "contagem":
		return providers.NewTransConProvider(os.Getenv("ONEBUS_TRANSCON_GTFS")), nil
	case "otimo":
		return providers.NewOtimoProvider(os.Getenv("ONEBUS_OTIMO_URL"), os.Getenv("ONEBUS_NOMINATIM_URL")), nil
	default:
		return nil, fmt.Errorf("provedor desconhecido: %q (use: mock, pbh, transcon, otimo)", name)
	}
}
