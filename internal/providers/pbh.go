package providers

import (
	"context"
	"errors"

	"github.com/onebus/onebus/internal/location"
)

// PBHProvider é o adapter planejado para os dados abertos da PBH/SUMOB
// (GTFS estático + feed GTFS-RT de posições de veículos e trip updates).
type PBHProvider struct {
	GTFSStaticPath string
	GTFSRTURL      string
}

func NewPBHProvider(gtfsStaticPath, gtfsRTURL string) *PBHProvider {
	return &PBHProvider{
		GTFSStaticPath: gtfsStaticPath,
		GTFSRTURL:      gtfsRTURL,
	}
}

func (p *PBHProvider) Name() string {
	return "pbh-sumob"
}

func (p *PBHProvider) ResolvePlace(_ context.Context, _ string, _ location.Point) (Place, error) {
	// TODO(pbh): integrar geocodificação (ex.: Nominatim/OSM) ou índice local de stops.txt.
	return Place{}, errors.New("PBHProvider.ResolvePlace ainda não implementado")
}

func (p *PBHProvider) SuggestPlaces(_ context.Context, _ string, _ location.Point, _ int) ([]Place, error) {
	// TODO(pbh): buscar stops.txt por proximidade e nome normalizado.
	return nil, errors.New("PBHProvider.SuggestPlaces ainda não implementado")
}

func (p *PBHProvider) FindRoutes(_ context.Context, _ RouteQuery) ([]RouteOption, error) {
	// TODO(pbh): carregar routes.txt, trips.txt, stop_times.txt e combinar com GTFS-RT (TripUpdate/VehiclePosition).
	return nil, errors.New("PBHProvider.FindRoutes ainda não implementado")
}

func (p *PBHProvider) GetLiveStatus(_ context.Context, _ RouteOption) (LiveStatus, error) {
	// TODO(pbh): consultar feed GTFS-RT em cache (respeitando TTL baixo para economizar banda no servidor).
	return LiveStatus{}, errors.New("PBHProvider.GetLiveStatus ainda não implementado")
}
