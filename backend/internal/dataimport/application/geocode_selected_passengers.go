package application

import (
	"context"
	"strings"

	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	passengerdomain "github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

type GeocodeSelectedPassengersUseCase struct {
	passengerRepo passengerdomain.PassengerRepository
	updateUC      *passengerapp.UpdatePassengerUseCase
	geocoder      passengerdomain.AddressGeocoder
}

func NewGeocodeSelectedPassengersUseCase(
	passengerRepo passengerdomain.PassengerRepository,
	updateUC *passengerapp.UpdatePassengerUseCase,
	geocoder passengerdomain.AddressGeocoder,
) *GeocodeSelectedPassengersUseCase {
	return &GeocodeSelectedPassengersUseCase{
		passengerRepo: passengerRepo,
		updateUC:      updateUC,
		geocoder:      geocoder,
	}
}

func (uc *GeocodeSelectedPassengersUseCase) Execute(ctx context.Context, in GeocodeSelectedPassengersInput) (*GeocodeSelectedPassengersOutput, error) {
	if err := validateRowsLimit("passenger_ids", len(in.PassengerIDs)); err != nil {
		return nil, err
	}
	results := make([]GeocodeSelectedPassengersResult, 0, len(in.PassengerIDs))
	for _, passengerID := range in.PassengerIDs {
		res := GeocodeSelectedPassengersResult{PassengerID: passengerID, Success: false}
		p, err := uc.passengerRepo.GetByID(ctx, in.TenantID, passengerID)
		if err != nil {
			msg := err.Error()
			res.Error = &msg
			results = append(results, res)
			continue
		}
		g, err := uc.geocoder.Geocode(ctx, passengerdomain.AddressQuery{
			Address: strings.TrimSpace(p.ResidentialStreet),
			City:    strings.TrimSpace(p.ResidentialCity),
			State:   strings.TrimSpace(p.ResidentialState),
		})
		if err != nil {
			msg := err.Error()
			res.Error = &msg
			results = append(results, res)
			continue
		}
		lat := g.Lat
		lng := g.Lng
		quality := passengerdomain.GeocodeOK
		if _, err := uc.updateUC.Execute(ctx, passengerapp.UpdatePassengerInput{
			TenantID:       in.TenantID,
			ID:             passengerID,
			ResidentialLat: &lat,
			ResidentialLng: &lng,
			GeocodeQuality: &quality,
		}); err != nil {
			msg := err.Error()
			res.Error = &msg
			results = append(results, res)
			continue
		}
		res.Success = true
		res.GeocodeQuality = string(quality)
		results = append(results, res)
	}
	return &GeocodeSelectedPassengersOutput{Results: results}, nil
}
