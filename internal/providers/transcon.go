package providers

import (
	"context"
	"errors"

	"github.com/onebus/onebus/internal/location"
)

// TransConProvider é o adapter planejado para o GTFS estático da TransCon (Contagem).
type TransConProvider struct {
	GTFSStaticPath string
}

func NewTransConProvider(gtfsStaticPath string) *TransConProvider {
	return &TransConProvider{GTFSStaticPath: gtfsStaticPath}
}

func (t *TransConProvider) Name() string {
	return "transcon-contagem"
}

func (t *TransConProvider) ResolvePlace(_ context.Context, _ string, _ location.Point) (Place, error) {
	// TODO(transcon): indexar paradas de Contagem (stops.txt) com suporte a fuzzy match.
	return Place{}, errors.New("TransConProvider.ResolvePlace ainda não implementado")
}

func (t *TransConProvider) SuggestPlaces(_ context.Context, _ string, _ location.Point, _ int) ([]Place, error) {
	// TODO(transcon): sugerir pontos e estações de Contagem (ex.: Eldorado, Cabral, Industrial).
	return nil, errors.New("TransConProvider.SuggestPlaces ainda não implementado")
}

func (t *TransConProvider) FindRoutes(_ context.Context, _ RouteQuery) ([]RouteOption, error) {
	// TODO(transcon): calcular rotas a partir de stop_times.txt/calendar.txt da TransCon.
	return nil, errors.New("TransConProvider.FindRoutes ainda não implementado")
}

func (t *TransConProvider) GetLiveStatus(_ context.Context, _ RouteOption) (LiveStatus, error) {
	// TODO(transcon): retornar horário estático quando não houver feed GTFS-RT público.
	return LiveStatus{}, errors.New("TransConProvider.GetLiveStatus ainda não implementado")
}
