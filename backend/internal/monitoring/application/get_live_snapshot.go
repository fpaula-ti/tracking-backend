package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
)

// Clock provides injectable UTC time source for tests.
type Clock interface {
	NowUTC() time.Time
}

type utcClock struct{}

func (utcClock) NowUTC() time.Time { return time.Now().UTC() }

// GetLiveSnapshotUseCase aggregates snapshot for operational map (module 10).
type GetLiveSnapshotUseCase struct {
	reader mdomain.LiveReader
	cache  mdomain.PositionCache
	stale  time.Duration
	clock  Clock
}

// NewGetLiveSnapshotUseCase constructs the use case.
func NewGetLiveSnapshotUseCase(
	reader mdomain.LiveReader,
	cache mdomain.PositionCache,
	staleGPS time.Duration,
	clock Clock,
) *GetLiveSnapshotUseCase {
	if clock == nil {
		clock = utcClock{}
	}
	return &GetLiveSnapshotUseCase{reader: reader, cache: cache, stale: staleGPS, clock: clock}
}

// Execute aggregates one operational_day for tenant (+ optional route_id filter).
func (uc *GetLiveSnapshotUseCase) Execute(ctx context.Context, tenantID uuid.UUID, operationalDateYYYYMMDD string, routeID *uuid.UUID) (mdomain.LiveSnapshot, error) {
	if uc == nil || uc.reader == nil || uc.cache == nil {
		return mdomain.LiveSnapshot{}, ErrUseCaseMisconfigured
	}

	if _, err := time.Parse(time.DateOnly, operationalDateYYYYMMDD); err != nil {
		return mdomain.LiveSnapshot{}, ErrInvalidOperationalDate
	}

	tz, err := uc.reader.GetTenantTimezone(ctx, tenantID)
	if err != nil {
		return mdomain.LiveSnapshot{}, err
	}

	bufMin, err := uc.reader.GetDefaultArrivalBufferMin(ctx, tenantID)
	if err != nil {
		return mdomain.LiveSnapshot{}, err
	}

	opParsed, _ := time.Parse(time.DateOnly, operationalDateYYYYMMDD)
	rows, err := uc.reader.ListExecutionRows(ctx, tenantID, opParsed, routeID)
	if err != nil {
		return mdomain.LiveSnapshot{}, err
	}

	vids := orderedUniqueVehicleIDs(rows)
	positions, err := uc.cache.GetLastPositions(ctx, tenantID, vids)
	if err != nil {
		return mdomain.LiveSnapshot{}, err
	}

	cutoffs := make(map[uuid.UUID]time.Time)
	for _, row := range rows {
		if _, ok := cutoffs[row.RouteID]; ok {
			continue
		}
		deadlineUTC, err := mdomain.OperationalDeadlineUTC(
			operationalDateYYYYMMDD,
			int(row.HourDeadline),
			int(row.MinDeadline),
			int(row.SecDeadline),
			tz,
		)
		if err != nil {
			return mdomain.LiveSnapshot{}, err
		}
		cutoffs[row.RouteID] = deadlineUTC.Add(time.Duration(bufMin) * time.Minute).UTC()
	}

	nowUTC := uc.clock.NowUTC()

	out := mdomain.LiveSnapshot{
		OperationalDate: operationalDateYYYYMMDD,
		GeneratedAt:     nowUTC,
		Vehicles:        make([]mdomain.VehicleMarker, 0, len(rows)),
		Executions:      make([]mdomain.ExecutionSummary, 0, len(rows)),
	}

	for _, row := range rows {
		pend := row.PassengersOnRoute - row.BoardedCount - row.AbsentCount
		if pend < 0 {
			pend = 0
		}
		out.Executions = append(out.Executions, mdomain.ExecutionSummary{
			RouteExecutionID: row.RouteExecutionID,
			RouteID:          row.RouteID,
			RouteName:        row.RouteName,
			RouteCode:        row.RouteCode,
			Direction:        row.Direction,
			Status:           row.Status,
			BoardedCount:     row.BoardedCount,
			AbsentCount:      row.AbsentCount,
			PendingCount:     pend,
			StartedAt:        row.StartedAt,
			EndedAt:          row.EndedAt,
		})

		pos, hasGPS := positions[row.VehicleID]
		var lat, lng *float64
		var rec *time.Time
		positionStale := false
		hasLatLng := false
		if hasGPS && row.Status == "in_progress" {
			llat, llng := pos.Lat, pos.Lng
			lat, lng = &llat, &llng
			recAt := pos.RecordedAt.UTC()
			rec = &recAt
			hasLatLng = true
			if uc.stale > 0 && nowUTC.Sub(pos.RecordedAt.UTC()) > uc.stale {
				positionStale = true
			}
		}

		var eta *time.Time
		if hasLatLng {
			encoded := ""
			if row.EncodedPolyline != nil {
				encoded = *row.EncodedPolyline
			}
			if remainingKm, ok := mdomain.RemainingKmAlongEncodedGooglePolyline(*lat, *lng, encoded); ok {
				sk := pos.SpeedKmh
				eta = mdomain.EstimatedETAUTC(nowUTC, remainingKm, sk)
			}
		}

		ms := mdomain.ComputeMarkerStatus(row.Status, hasLatLng, positionStale, eta, cutoffs[row.RouteID], nowUTC)

		markerStale := positionStale && hasLatLng // RN-10.5 absence does not imply stale bit

		out.Vehicles = append(out.Vehicles, mdomain.VehicleMarker{
			RouteExecutionID: row.RouteExecutionID,
			VehicleID:        row.VehicleID,
			VehicleLabel:     row.VehicleLabel,
			Lat:              lat,
			Lng:              lng,
			RecordedAt:       rec,
			Stale:            markerStale,
			MarkerStatus:     ms,
		})
	}

	return out, nil
}

func orderedUniqueVehicleIDs(rows []mdomain.ExecutionRow) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(rows))
	vids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if _, ok := seen[r.VehicleID]; ok {
			continue
		}
		seen[r.VehicleID] = struct{}{}
		vids = append(vids, r.VehicleID)
	}
	return vids
}
