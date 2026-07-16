package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// CreatePassengerUseCase orchestrates passenger creation (RN-07.2, RN-07.7, RN-07.8, RN-07.11).
type CreatePassengerUseCase struct {
	passengerRepo domain.PassengerRepository
	pickupRepo    domain.PickupPointRepository
	routeReader   domain.RouteReader
	vehicleReader domain.VehicleReader
	txRepo        domain.PassengerTxRepository
}

func NewCreatePassengerUseCase(
	passengerRepo domain.PassengerRepository,
	pickupRepo domain.PickupPointRepository,
	routeReader domain.RouteReader,
	vehicleReader domain.VehicleReader,
	txRepo domain.PassengerTxRepository,
) *CreatePassengerUseCase {
	return &CreatePassengerUseCase{
		passengerRepo: passengerRepo, pickupRepo: pickupRepo, routeReader: routeReader, vehicleReader: vehicleReader, txRepo: txRepo,
	}
}

type CreatePassengerInput struct {
	TenantID uuid.UUID
	Name     string
	ClientID uuid.UUID
	RouteID  *uuid.UUID
	// PickupPointID optional; requires route (direct or via pickup).
	PickupPointID           *uuid.UUID
	Document                *string
	ResidentialStreet       string
	ResidentialNumber       *string
	ResidentialNeighborhood *string
	ResidentialCity         string
	ResidentialState        string
	ResidentialZip          *string
	ResidentialLat          *float64
	ResidentialLng          *float64
	GeocodeQuality          *domain.GeocodeQuality
	PhotoURL                *string
	Notes                   *string
}

type CreatePassengerOutput struct {
	PassengerID            uuid.UUID
	UserID                 uuid.UUID
	ActivationCode         string
	SuggestedPickupPointID *uuid.UUID
}

func (uc *CreatePassengerUseCase) Execute(ctx context.Context, in CreatePassengerInput) (*CreatePassengerOutput, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, &domain.ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	}
	if strings.TrimSpace(in.ResidentialStreet) == "" {
		return nil, &domain.ValidationError{Field: "residential_street", Rule: "required", Message: "residential_street is required"}
	}
	if strings.TrimSpace(in.ResidentialCity) == "" {
		return nil, &domain.ValidationError{Field: "residential_city", Rule: "required", Message: "residential_city is required"}
	}
	if strings.TrimSpace(in.ResidentialState) == "" {
		return nil, &domain.ValidationError{Field: "residential_state", Rule: "required", Message: "residential_state is required"}
	}
	if err := validateResidentialCoords(in.ResidentialLat, in.ResidentialLng); err != nil {
		return nil, err
	}
	if in.PickupPointID != nil && in.RouteID == nil {
		// route resolved from pickup in tx
	} else if in.PickupPointID == nil && in.RouteID != nil {
		// sem parada — OK
	} else if in.PickupPointID != nil && in.RouteID != nil {
		pp, err := uc.pickupRepo.GetByID(ctx, in.TenantID, *in.PickupPointID)
		if err != nil {
			return nil, err
		}
		if pp.RouteID != *in.RouteID {
			return nil, &domain.ValidationError{Field: "pickup_point_id", Rule: "route_mismatch", Message: "pickup point does not belong to route_id"}
		}
	}

	gq := domain.GeocodeNone
	if in.GeocodeQuality != nil && *in.GeocodeQuality != "" {
		gq = *in.GeocodeQuality
		if !gq.Valid() {
			return nil, &domain.ValidationError{Field: "geocode_quality", Rule: "enum", Message: "geocode_quality must be none, partial, or ok"}
		}
	}

	var suggested *uuid.UUID
	var capacityRouteID *uuid.UUID

	if in.PickupPointID != nil {
		pp, err := uc.pickupRepo.GetByID(ctx, in.TenantID, *in.PickupPointID)
		if err != nil {
			return nil, err
		}
		capacityRouteID = &pp.RouteID
		routeClient, vehicleID, err := uc.routeReader.GetRouteForPassengerValidation(ctx, in.TenantID, pp.RouteID)
		if err != nil {
			return nil, err
		}
		if routeClient != in.ClientID {
			return nil, &domain.ClientMismatchError{}
		}
		if err := uc.checkCapacity(ctx, in.TenantID, pp.RouteID, vehicleID); err != nil {
			return nil, err
		}
		if in.ResidentialLat != nil && in.ResidentialLng != nil {
			suggested = suggestNearestPickup(ctx, uc.pickupRepo, in.TenantID, pp.RouteID, *in.ResidentialLat, *in.ResidentialLng, *in.PickupPointID)
		}
	} else if in.RouteID != nil {
		capacityRouteID = in.RouteID
		routeClient, vehicleID, err := uc.routeReader.GetRouteForPassengerValidation(ctx, in.TenantID, *in.RouteID)
		if err != nil {
			return nil, err
		}
		if routeClient != in.ClientID {
			return nil, &domain.ClientMismatchError{}
		}
		if err := uc.checkCapacity(ctx, in.TenantID, *in.RouteID, vehicleID); err != nil {
			return nil, err
		}
		if in.ResidentialLat != nil && in.ResidentialLng != nil {
			suggested = suggestNearestPickup(ctx, uc.pickupRepo, in.TenantID, *in.RouteID, *in.ResidentialLat, *in.ResidentialLng, uuid.Nil)
		}
	}
	_ = capacityRouteID

	raw, err := generatePassengerActivationRawCode(6)
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), 12)
	if err != nil {
		return nil, err
	}

	email := fmt.Sprintf("passenger.%s@%s.passenger.internal", uuid.NewString(), strings.ReplaceAll(in.TenantID.String(), "-", ""))

	res, err := uc.txRepo.CreatePassenger(ctx, domain.CreatePassengerTxInput{
		TenantID:                in.TenantID,
		Name:                    name,
		Email:                   email,
		ClientID:                in.ClientID,
		RouteID:                 in.RouteID,
		PickupPointID:           in.PickupPointID,
		Document:                in.Document,
		ResidentialStreet:       strings.TrimSpace(in.ResidentialStreet),
		ResidentialNumber:       in.ResidentialNumber,
		ResidentialNeighborhood: in.ResidentialNeighborhood,
		ResidentialCity:         strings.TrimSpace(in.ResidentialCity),
		ResidentialState:        strings.TrimSpace(in.ResidentialState),
		ResidentialZip:          in.ResidentialZip,
		ResidentialLat:          in.ResidentialLat,
		ResidentialLng:          in.ResidentialLng,
		GeocodeQuality:          gq,
		PhotoURL:                in.PhotoURL,
		Notes:                   in.Notes,
		ActivationCodeHash:      string(hash),
	})
	if err != nil {
		return nil, err
	}
	return &CreatePassengerOutput{
		PassengerID:            res.PassengerID,
		UserID:                 res.UserID,
		ActivationCode:         raw,
		SuggestedPickupPointID: suggested,
	}, nil
}

func (uc *CreatePassengerUseCase) checkCapacity(ctx context.Context, tenantID, routeID, vehicleID uuid.UUID) error {
	n, err := uc.passengerRepo.CountActiveOnRoute(ctx, tenantID, routeID)
	if err != nil {
		return err
	}
	cap, err := uc.vehicleReader.GetPassengerCapacity(ctx, tenantID, vehicleID)
	if err != nil {
		return err
	}
	if n+1 > cap {
		return &domain.CapacityExceededError{Capacity: cap, Passengers: n + 1}
	}
	return nil
}

func suggestNearestPickup(ctx context.Context, pickupRepo domain.PickupPointRepository, tenantID, routeID uuid.UUID, lat, lng float64, exclude uuid.UUID) *uuid.UUID {
	pts, err := pickupRepo.ListByRoute(ctx, tenantID, routeID)
	if err != nil || len(pts) == 0 {
		return nil
	}
	var best uuid.UUID
	var bestD float64 = -1
	home := domain.LatLng{Lat: lat, Lng: lng}
	for _, p := range pts {
		if p.ID == exclude {
			continue
		}
		d := domain.HaversineMeters(home, domain.LatLng{Lat: p.Lat, Lng: p.Lng})
		if bestD < 0 || d < bestD {
			bestD = d
			best = p.ID
		}
	}
	if best == uuid.Nil {
		return nil
	}
	return &best
}
