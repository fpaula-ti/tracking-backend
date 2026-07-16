package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	polyline "github.com/twpayne/go-polyline"

	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
)

type fixedClock struct{ t time.Time }

func (f fixedClock) NowUTC() time.Time { return f.t }

type stubLiveReader struct {
	tz        string
	tzErr     error
	bufMin    int32
	bufErr    error
	rows      []mdomain.ExecutionRow
	rowsErr   error
	boardRows []mdomain.RouteBoardRow
	boardErr  error
	exists    bool
	existsErr error
	listCalls int
	routeArg  *uuid.UUID
}

func (s *stubLiveReader) ListExecutionRows(ctx context.Context, tenantID uuid.UUID, operationalDate time.Time, routeID *uuid.UUID) ([]mdomain.ExecutionRow, error) {
	s.listCalls++
	s.routeArg = routeID
	_ = ctx
	_ = tenantID
	_ = operationalDate
	return s.rows, s.rowsErr
}

func (s *stubLiveReader) RouteExists(ctx context.Context, tenantID uuid.UUID, routeID uuid.UUID) (bool, error) {
	_ = ctx
	_ = tenantID
	_ = routeID
	return s.exists, s.existsErr
}

func (s *stubLiveReader) ListExecutionBoardRows(ctx context.Context, tenantID uuid.UUID, routeID uuid.UUID, operationalDate time.Time) ([]mdomain.RouteBoardRow, error) {
	_ = ctx
	_ = tenantID
	_ = routeID
	_ = operationalDate
	return s.boardRows, s.boardErr
}

func (s *stubLiveReader) GetTenantTimezone(ctx context.Context, tenantID uuid.UUID) (string, error) {
	_ = ctx
	_ = tenantID
	return s.tz, s.tzErr
}

func (s *stubLiveReader) GetDefaultArrivalBufferMin(ctx context.Context, tenantID uuid.UUID) (int32, error) {
	_ = ctx
	_ = tenantID
	return s.bufMin, s.bufErr
}

type stubPosCache struct {
	out map[uuid.UUID]mdomain.LastKnownPosition
	err error
}

func (s *stubPosCache) GetLastPositions(ctx context.Context, tenantID uuid.UUID, vehicleIDs []uuid.UUID) (map[uuid.UUID]mdomain.LastKnownPosition, error) {
	_ = ctx
	_ = tenantID
	_ = vehicleIDs
	return s.out, s.err
}

func TestGetLiveSnapshot_Execute_Unconfigured(t *testing.T) {
	t.Parallel()
	uc := NewGetLiveSnapshotUseCase(nil, &stubPosCache{out: map[uuid.UUID]mdomain.LastKnownPosition{}}, time.Minute, nil)
	out, err := uc.Execute(context.Background(), uuid.New(), "2026-08-15", nil)
	require.ErrorIs(t, err, ErrUseCaseMisconfigured)
	require.Empty(t, out.Vehicles)
}

func TestGetLiveSnapshot_Execute_InvalidDate(t *testing.T) {
	t.Parallel()
	r := &stubLiveReader{tz: "UTC"}
	c := &stubPosCache{out: map[uuid.UUID]mdomain.LastKnownPosition{}}
	uc := NewGetLiveSnapshotUseCase(r, c, time.Minute, nil)
	_, err := uc.Execute(context.Background(), uuid.New(), "not-a-date", nil)
	require.ErrorIs(t, err, ErrInvalidOperationalDate)
}

func TestGetLiveSnapshot_Execute_DelegatesRouteFilter(t *testing.T) {
	t.Parallel()
	rid := uuid.New()
	r := &stubLiveReader{tz: "UTC", rows: []mdomain.ExecutionRow{}}
	c := &stubPosCache{out: map[uuid.UUID]mdomain.LastKnownPosition{}}
	uc := NewGetLiveSnapshotUseCase(r, c, 0, fixedClock{t: time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)})
	_, err := uc.Execute(context.Background(), uuid.New(), "2026-08-15", &rid)
	require.NoError(t, err)
	require.Equal(t, 1, r.listCalls)
	require.NotNil(t, r.routeArg)
	require.Equal(t, rid, *r.routeArg)
}

func TestGetLiveSnapshot_Execute_InProgress_WithGPS_okMarker(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	exID := uuid.New()
	rtID := uuid.New()
	vid := uuid.New()
	coords := [][]float64{{-23.55, -46.63}, {-23.56, -46.64}, {-23.57, -46.65}}
	encStr := string(polyline.EncodeCoords(coords))
	exRow := mdomain.ExecutionRow{
		RouteExecutionID:  exID,
		RouteID:           rtID,
		Direction:         "outbound",
		Status:            "in_progress",
		VehicleID:         vid,
		VehicleLabel:      "ABC1",
		EncodedPolyline:   &encStr,
		HourDeadline:      23,
		MinDeadline:       59,
		SecDeadline:       0,
		BoardedCount:      1,
		AbsentCount:       0,
		PassengersOnRoute: 3,
	}
	r := &stubLiveReader{
		tz:     "UTC",
		bufMin: 0,
		rows:   []mdomain.ExecutionRow{exRow},
	}
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	sp := 80.0
	c := &stubPosCache{
		out: map[uuid.UUID]mdomain.LastKnownPosition{
			vid: {
				Lat: -23.55, Lng: -46.63,
				RecordedAt: now.Add(-30 * time.Second),
				SpeedKmh:   &sp,
			},
		},
	}
	uc := NewGetLiveSnapshotUseCase(r, c, 2*time.Minute, fixedClock{t: now})
	out, err := uc.Execute(context.Background(), tenantID, "2026-08-15", nil)
	require.NoError(t, err)
	require.Len(t, out.Executions, 1)
	require.Equal(t, int64(2), out.Executions[0].PendingCount)
	require.Len(t, out.Vehicles, 1)
	require.Equal(t, mdomain.MarkerStatusOK, out.Vehicles[0].MarkerStatus)
	require.False(t, out.Vehicles[0].Stale)
	require.NotNil(t, out.Vehicles[0].Lat)
}

func TestGetLiveSnapshot_Execute_CompletedHidesLatLng(t *testing.T) {
	t.Parallel()
	vid := uuid.New()
	exRow := mdomain.ExecutionRow{
		RouteExecutionID: uuid.New(),
		RouteID:          uuid.New(),
		Status:           "completed",
		VehicleID:        vid,
		HourDeadline:     23,
		MinDeadline:      59,
		SecDeadline:      0,
	}
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	c := &stubPosCache{
		out: map[uuid.UUID]mdomain.LastKnownPosition{
			vid: {Lat: -23.55, Lng: -46.63, RecordedAt: now},
		},
	}
	r := &stubLiveReader{tz: "UTC", rows: []mdomain.ExecutionRow{exRow}}
	uc := NewGetLiveSnapshotUseCase(r, c, 2*time.Minute, fixedClock{t: now})
	out, err := uc.Execute(context.Background(), uuid.New(), "2026-08-15", nil)
	require.NoError(t, err)
	require.Len(t, out.Vehicles, 1)
	require.Nil(t, out.Vehicles[0].Lat)
	require.Nil(t, out.Vehicles[0].Lng)
	require.Nil(t, out.Vehicles[0].RecordedAt)
	require.Equal(t, mdomain.MarkerStatusAtRisk, out.Vehicles[0].MarkerStatus)
}

func TestGetLiveSnapshot_Execute_StaleGPS_atRiskMarker(t *testing.T) {
	t.Parallel()
	exID := uuid.New()
	rtID := uuid.New()
	vid := uuid.New()
	coords := [][]float64{{-23.55, -46.63}, {-23.56, -46.64}}
	encStr := string(polyline.EncodeCoords(coords))
	exRow := mdomain.ExecutionRow{
		RouteExecutionID:  exID,
		RouteID:           rtID,
		Direction:         "outbound",
		Status:            "in_progress",
		VehicleID:         vid,
		EncodedPolyline:   &encStr,
		HourDeadline:      23,
		MinDeadline:       59,
		SecDeadline:       0,
		BoardedCount:      0,
		AbsentCount:       0,
		PassengersOnRoute: 0,
	}
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	sp := 40.0
	c := &stubPosCache{
		out: map[uuid.UUID]mdomain.LastKnownPosition{
			vid: {
				Lat: -23.55, Lng: -46.63,
				RecordedAt: now.Add(-3 * time.Minute),
				SpeedKmh:   &sp,
			},
		},
	}
	r := &stubLiveReader{tz: "UTC", rows: []mdomain.ExecutionRow{exRow}}
	uc := NewGetLiveSnapshotUseCase(r, c, 2*time.Minute, fixedClock{t: now})
	out, err := uc.Execute(context.Background(), uuid.New(), "2026-08-15", nil)
	require.NoError(t, err)
	require.Len(t, out.Vehicles, 1)
	require.Equal(t, mdomain.MarkerStatusAtRisk, out.Vehicles[0].MarkerStatus)
	require.True(t, out.Vehicles[0].Stale)
}
