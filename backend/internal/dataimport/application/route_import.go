package application

import (
	"context"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
	passengerapp "github.com/FlavioVilaca/tracking/internal/passenger/application"
	passengerdomain "github.com/FlavioVilaca/tracking/internal/passenger/domain"
	routeapp "github.com/FlavioVilaca/tracking/internal/route/application"
	"github.com/google/uuid"
)

type RouteImportUseCase struct {
	lookup        domain.LookupReader
	passengerRepo passengerdomain.PassengerRepository
	createRouteUC *routeapp.CreateRouteUseCase
	updateRouteUC *routeapp.UpdateRouteUseCase
	createPaxUC   *passengerapp.CreatePassengerUseCase
	updatePaxUC   *passengerapp.UpdatePassengerUseCase
}

func NewRouteImportUseCase(
	lookup domain.LookupReader,
	passengerRepo passengerdomain.PassengerRepository,
	createRouteUC *routeapp.CreateRouteUseCase,
	updateRouteUC *routeapp.UpdateRouteUseCase,
	createPaxUC *passengerapp.CreatePassengerUseCase,
	updatePaxUC *passengerapp.UpdatePassengerUseCase,
) *RouteImportUseCase {
	return &RouteImportUseCase{
		lookup:        lookup,
		passengerRepo: passengerRepo,
		createRouteUC: createRouteUC,
		updateRouteUC: updateRouteUC,
		createPaxUC:   createPaxUC,
		updatePaxUC:   updatePaxUC,
	}
}

func (uc *RouteImportUseCase) Preview(ctx context.Context, in RouteImportInput) (*PreviewOutput, error) {
	if err := validateRowsLimit("rows", len(in.Rows)); err != nil {
		return nil, err
	}

	rows := make([]PreviewRow, 0, len(in.Rows))
	seenPassenger := map[string]int{}
	routeBuckets := map[string][]int{}
	blockingCount := 0

	for i, row := range in.Rows {
		item := PreviewRow{RowIndex: i, Errors: make([]string, 0)}
		routeCode := strings.TrimSpace(row.RouteCode)
		if routeCode == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "route_code is required")
		}
		if strings.TrimSpace(row.RouteName) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "route_name is required")
		}
		carrierDigits := duplicateKey(row.CarrierDocument)
		if carrierDigits == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "carrier_document is required")
		} else {
			carrier, err := uc.lookup.FindCarrierByDocumentDigits(ctx, in.TenantID, carrierDigits)
			if err != nil {
				return nil, err
			}
			if carrier == nil {
				item.Blocking = true
				item.Errors = append(item.Errors, "carrier not found for carrier_document")
			}
		}
		if strings.TrimSpace(row.PassengerName) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "passenger_name is required")
		}
		if strings.TrimSpace(valueOrEmpty(row.ArrivalDeadline)) == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "arrival_deadline is required")
		}

		plateDigits := duplicateKey(row.VehicleLicensePlate)
		if plateDigits == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "vehicle_license_plate is required")
		} else {
			v, err := uc.lookup.FindVehicleByPlateDigits(ctx, in.TenantID, plateDigits)
			if err != nil {
				return nil, err
			}
			if v == nil {
				item.Blocking = true
				item.Errors = append(item.Errors, "vehicle not found for vehicle_license_plate")
			}
		}

		driverDigits := duplicateKey(row.DriverDocument)
		if driverDigits == "" {
			item.Blocking = true
			item.Errors = append(item.Errors, "driver_document is required")
		} else {
			d, err := uc.lookup.FindDriverByDocumentDigits(ctx, in.TenantID, driverDigits)
			if err != nil {
				return nil, err
			}
			if d == nil {
				item.Blocking = true
				item.Errors = append(item.Errors, "driver not found for driver_document")
			}
		}

		pKey := importPassengerDupKey(row.PassengerDocument, row.EmployeeNumber)
		if pKey != "" {
			if prev, ok := seenPassenger[pKey]; ok {
				item.Blocking = true
				item.Errors = append(item.Errors, "duplicate passenger key in file")
				p := prev
				item.DuplicateOfRowIndex = &p
			} else {
				seenPassenger[pKey] = i
			}
		}

		docDigits := duplicateKey(row.PassengerDocument)
		if docDigits != "" {
			existing, err := uc.lookup.FindPassengerByDocumentDigits(ctx, in.TenantID, docDigits)
			if err != nil {
				return nil, err
			}
			_ = existing
		}

		rows = append(rows, item)
		routeBuckets[strings.ToLower(routeCode)] = append(routeBuckets[strings.ToLower(routeCode)], i)
	}

	// Capacity validation by grouped route_code.
	for routeCode, idxs := range routeBuckets {
		if routeCode == "" {
			continue
		}
		baseRow := in.Rows[idxs[0]]
		vehicle, err := uc.lookup.FindVehicleByPlateDigits(ctx, in.TenantID, duplicateKey(baseRow.VehicleLicensePlate))
		if err != nil {
			return nil, err
		}
		if vehicle == nil {
			continue
		}
		existingRoute, err := uc.lookup.FindRouteByCode(ctx, in.TenantID, baseRow.RouteCode)
		if err != nil {
			return nil, err
		}

		current := 0
		if existingRoute != nil {
			current, err = uc.passengerRepo.CountActiveOnRoute(ctx, in.TenantID, existingRoute.ID)
			if err != nil {
				return nil, err
			}
		}
		additional := 0
		for _, idx := range idxs {
			row := in.Rows[idx]
			docDigits := duplicateKey(row.PassengerDocument)
			existingPax, err := uc.lookup.FindPassengerByDocumentDigits(ctx, in.TenantID, docDigits)
			if err != nil {
				return nil, err
			}
			if existingRoute != nil && existingPax != nil && existingPax.RouteID != nil && *existingPax.RouteID == existingRoute.ID {
				continue
			}
			additional++
		}
		if current+additional > vehicle.PassengerCapacity {
			for _, idx := range idxs {
				rows[idx].Blocking = true
				rows[idx].Errors = append(rows[idx].Errors, "route capacity exceeded for grouped route_code")
			}
		}
	}

	for _, row := range rows {
		if row.Blocking {
			blockingCount++
		}
	}

	return &PreviewOutput{
		Rows:      rows,
		CanCommit: blockingCount == 0,
		Summary: map[string]any{
			"total_rows":       len(in.Rows),
			"blocking_rows":    blockingCount,
			"routes_count":     len(routeBuckets),
			"passengers_count": len(in.Rows),
		},
	}, nil
}

func (uc *RouteImportUseCase) Execute(ctx context.Context, in RouteImportInput) (*RouteImportExecuteOutput, error) {
	prev, err := uc.Preview(ctx, in)
	if err != nil {
		return nil, err
	}
	if !prev.CanCommit {
		return nil, domain.ErrCannotCommit
	}

	grouped := map[string][]RouteImportRow{}
	for _, row := range in.Rows {
		grouped[strings.ToLower(strings.TrimSpace(row.RouteCode))] = append(grouped[strings.ToLower(strings.TrimSpace(row.RouteCode))], row)
	}

	out := &RouteImportExecuteOutput{
		CreatedRouteIDs:     make([]uuid.UUID, 0),
		UpdatedRouteIDs:     make([]uuid.UUID, 0),
		CreatedPassengerIDs: make([]uuid.UUID, 0),
		UpdatedPassengerIDs: make([]uuid.UUID, 0),
	}
	for _, rows := range grouped {
		first := rows[0]
		vehicle, err := uc.lookup.FindVehicleByPlateDigits(ctx, in.TenantID, duplicateKey(first.VehicleLicensePlate))
		if err != nil {
			return nil, err
		}
		driver, err := uc.lookup.FindDriverByDocumentDigits(ctx, in.TenantID, duplicateKey(first.DriverDocument))
		if err != nil {
			return nil, err
		}
		carrier, err := uc.lookup.FindCarrierByDocumentDigits(ctx, in.TenantID, duplicateKey(first.CarrierDocument))
		if err != nil {
			return nil, err
		}
		if carrier == nil {
			return nil, domain.ErrCannotCommit
		}
		existingRoute, err := uc.lookup.FindRouteByCode(ctx, in.TenantID, first.RouteCode)
		if err != nil {
			return nil, err
		}
		var routeID uuid.UUID
		if existingRoute == nil {
			createdRoute, err := uc.createRouteUC.Execute(ctx, routeapp.CreateRouteInput{
				TenantID:        in.TenantID,
				Name:            strings.TrimSpace(first.RouteName),
				Code:            strings.TrimSpace(first.RouteCode),
				CarrierID:       carrier.ID,
				VehicleID:       vehicle.ID,
				DriverID:        driver.ID,
				ArrivalDeadline: strings.TrimSpace(valueOrEmpty(first.ArrivalDeadline)),
			})
			if err != nil {
				return nil, err
			}
			routeID = createdRoute.ID
			out.CreatedRouteIDs = append(out.CreatedRouteIDs, createdRoute.ID)
		} else {
			updatedRoute, err := uc.updateRouteUC.Execute(ctx, routeapp.UpdateRouteInput{
				TenantID:        in.TenantID,
				ID:              existingRoute.ID,
				Name:            strings.TrimSpace(first.RouteName),
				Code:            strings.TrimSpace(first.RouteCode),
				CarrierID:       carrier.ID,
				VehicleID:       vehicle.ID,
				DriverID:        driver.ID,
				ArrivalDeadline: strings.TrimSpace(valueOrEmpty(first.ArrivalDeadline)),
			})
			if err != nil {
				return nil, err
			}
			routeID = updatedRoute.ID
			out.UpdatedRouteIDs = append(out.UpdatedRouteIDs, updatedRoute.ID)
		}

		for _, row := range rows {
			docDigits := duplicateKey(row.PassengerDocument)
			existingPax, err := uc.lookup.FindPassengerByDocumentDigits(ctx, in.TenantID, docDigits)
			if err != nil {
				return nil, err
			}
			if existingPax == nil {
				createOut, err := uc.createPaxUC.Execute(ctx, passengerapp.CreatePassengerInput{
					TenantID:                in.TenantID,
					Name:                    strings.TrimSpace(row.PassengerName),
					RouteID:                 &routeID,
					PickupPointID:           nil,
					Document:                trimPtr(row.PassengerDocument),
					ResidentialStreet:       strings.TrimSpace(valueOrEmpty(row.ResidentialStreet)),
					ResidentialNumber:       trimPtr(row.ResidentialNumber),
					ResidentialNeighborhood: trimPtr(row.ResidentialNeighborhood),
					ResidentialCity:         strings.TrimSpace(valueOrEmpty(row.ResidentialCity)),
					ResidentialState:        strings.TrimSpace(valueOrEmpty(row.ResidentialState)),
					ResidentialZip:          trimPtr(row.ResidentialZip),
				})
				if err != nil {
					return nil, err
				}
				out.CreatedPassengerIDs = append(out.CreatedPassengerIDs, createOut.PassengerID)
				continue
			}

			if _, err := uc.updatePaxUC.Execute(ctx, passengerapp.UpdatePassengerInput{
				TenantID:                in.TenantID,
				ID:                      existingPax.ID,
				Name:                    stringPtr(row.PassengerName),
				Document:                trimPtr(row.PassengerDocument),
				ResidentialStreet:       trimPtr(row.ResidentialStreet),
				ResidentialNumber:       trimPtr(row.ResidentialNumber),
				ResidentialNeighborhood: trimPtr(row.ResidentialNeighborhood),
				ResidentialCity:         trimPtr(row.ResidentialCity),
				ResidentialState:        trimPtr(row.ResidentialState),
				ResidentialZip:          trimPtr(row.ResidentialZip),
			}); err != nil {
				return nil, err
			}
			if err := uc.passengerRepo.UpdateRouteAndPickup(ctx, in.TenantID, existingPax.ID, &routeID, nil); err != nil {
				return nil, err
			}
			out.UpdatedPassengerIDs = append(out.UpdatedPassengerIDs, existingPax.ID)
		}
	}
	return out, nil
}
