package providers

import (
	"context"
	"errors"

	"github.com/onebus/onebus/internal/location"
)

// OtimoProvider é o adapter planejado para linhas metropolitanas (ÓTIMO / DER-MG)
// e geocodificação aberta (ex.: Nominatim / OpenStreetMap).
type OtimoProvider struct {
	BaseURL      string
	NominatimURL string
}

func NewOtimoProvider(baseURL, nominatimURL string) *OtimoProvider {
	return &OtimoProvider{
		BaseURL:      baseURL,
		NominatimURL: nominatimURL,
	}
}

func (o *OtimoProvider) Name() string {
	return "otimo-rmbh"
}

func (o *OtimoProvider) ResolvePlace(_ context.Context, _ string, _ location.Point) (Place, error) {
	// TODO(otimo): consultar Nominatim/OSM com bounded=1 para a RMBH e cache local em disco.
	return Place{}, errors.New("OtimoProvider.ResolvePlace ainda não implementado")
}

func (o *OtimoProvider) SuggestPlaces(_ context.Context, _ string, _ location.Point, _ int) ([]Place, error) {
	// TODO(otimo): combinar cache local + autocomplete limitado para reduzir tráfego via SSH/servidor.
	return nil, errors.New("OtimoProvider.SuggestPlaces ainda não implementado")
}

func (o *OtimoProvider) FindRoutes(_ context.Context, _ RouteQuery) ([]RouteOption, error) {
	// TODO(otimo): plugar scraper/API metropolitana do ÓTIMO ou composição multimodal com PBH/TransCon.
	return nil, errors.New("OtimoProvider.FindRoutes ainda não implementado")
}

func (o *OtimoProvider) GetLiveStatus(_ context.Context, _ RouteOption) (LiveStatus, error) {
	// TODO(otimo): atualizar status periódico quando o endpoint do operador estiver disponível.
	return LiveStatus{}, errors.New("OtimoProvider.GetLiveStatus ainda não implementado")
}
