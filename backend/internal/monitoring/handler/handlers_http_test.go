package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	mapp "github.com/FlavioVilaca/tracking/internal/monitoring/application"
	mdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
	monhandler "github.com/FlavioVilaca/tracking/internal/monitoring/handler"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

type fakeLR struct {
	rows        []mdomain.ExecutionRow
	boardRows   []mdomain.RouteBoardRow
	routeExists bool
}

func (f *fakeLR) ListExecutionRows(_ context.Context, _ uuid.UUID, _ time.Time, _ *uuid.UUID) ([]mdomain.ExecutionRow, error) {
	return f.rows, nil
}
func (f *fakeLR) RouteExists(_ context.Context, _ uuid.UUID, _ uuid.UUID) (bool, error) {
	return f.routeExists, nil
}
func (f *fakeLR) ListExecutionBoardRows(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ time.Time) ([]mdomain.RouteBoardRow, error) {
	return f.boardRows, nil
}
func (f *fakeLR) GetTenantTimezone(context.Context, uuid.UUID) (string, error) { return "UTC", nil }
func (f *fakeLR) GetDefaultArrivalBufferMin(context.Context, uuid.UUID) (int32, error) {
	return 0, nil
}

type fakeCache struct {
	out map[uuid.UUID]mdomain.LastKnownPosition
}

func (f *fakeCache) GetLastPositions(_ context.Context, _ uuid.UUID, _ []uuid.UUID) (map[uuid.UUID]mdomain.LastKnownPosition, error) {
	if f.out == nil {
		return map[uuid.UUID]mdomain.LastKnownPosition{}, nil
	}
	return f.out, nil
}

func tenantMW(tenantID uuid.UUID) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := platformmw.WithTenantID(r.Context(), tenantID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func newTestRouter(h *monhandler.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(tenantMW(uuid.New()))
	r.Mount("/monitoring", h.Routes())
	return r
}

func TestMonitoringHandlers_Unconfigured(t *testing.T) {
	t.Parallel()
	h := monhandler.New(nil, nil, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/monitoring/live-snapshot?operational_date=2026-01-01", nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestLiveSnapshot_missingOperationalDate(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(&fakeLR{})
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/monitoring/live-snapshot", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestLiveSnapshot_invalidRouteUUID(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(&fakeLR{})
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	url := "/monitoring/live-snapshot?operational_date=2026-01-01&route_id=not-uuid"
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, url, nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestExecutionBoard_NotFoundRoute(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(&fakeLR{})
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rid := uuid.New()
	rr := httptest.NewRecorder()
	path := "/monitoring/routes/" + rid.String() + "/execution-board?operational_date=2026-01-01"
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusNotFound, rr.Code)
}

func TestLiveSnapshot_alertsAlwaysEmptyJSONArray(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(&fakeLR{})
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/monitoring/live-snapshot?operational_date=2026-01-01", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	body := rr.Body.String()
	require.Contains(t, body, `"alerts":[]`)
	var env map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &env))
	data := env["data"].(map[string]any)
	attr := data["attributes"].(map[string]any)
	alerts, ok := attr["alerts"].([]any)
	require.True(t, ok)
	require.Len(t, alerts, 0)
}

func TestLiveSnapshot_invalidOperationalDate(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(&fakeLR{})
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/monitoring/live-snapshot?operational_date=not-a-date", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestExecutionBoard_missingOperationalDate(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(&fakeLR{})
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	path := "/monitoring/routes/" + uuid.New().String() + "/execution-board"
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestExecutionBoard_invalidRoutePathUUID(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(&fakeLR{routeExists: true})
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/monitoring/routes/not-uuid/execution-board?operational_date=2026-01-01", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestExecutionBoard_unconfigured(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	h := monhandler.New(snapUC, nil, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	path := "/monitoring/routes/" + uuid.New().String() + "/execution-board?operational_date=2026-01-01"
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

func TestLiveSnapshot_happyPath_mapsVehicleAndExecutionJSON(t *testing.T) {
	t.Parallel()
	exID := uuid.New()
	rtID := uuid.New()
	vID := uuid.New()
	rec := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	lat, lng := -23.55, -46.63
	started := time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)

	lr := &fakeLR{rows: []mdomain.ExecutionRow{{
		RouteExecutionID: exID,
		RouteID:          rtID,
		RouteName:        "Rota A",
		RouteCode:        "RA",
		Direction:        "outbound",
		Status:           "in_progress",
		VehicleID:        vID,
		VehicleLabel:     "ABC1D23",
		HourDeadline:     23,
		MinDeadline:      59,
		SecDeadline:      0,
		BoardedCount:     1,
		AbsentCount:      0,
		PassengersOnRoute: 2,
		StartedAt:        &started,
	}}}
	cache := &fakeCache{out: map[uuid.UUID]mdomain.LastKnownPosition{
		vID: {Lat: lat, Lng: lng, RecordedAt: rec},
	}}
	snapUC := mapp.NewGetLiveSnapshotUseCase(lr, cache, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(lr)
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/monitoring/live-snapshot?operational_date=2026-01-01", nil))
	require.Equal(t, http.StatusOK, rr.Code)

	var env struct {
		Data struct {
			Attributes struct {
				Vehicles []struct {
					RouteExecutionID string  `json:"route_execution_id"`
					VehicleLabel     string  `json:"vehicle_label"`
					Lat              float64 `json:"lat"`
					MarkerStatus     string  `json:"marker_status"`
				} `json:"vehicles"`
				Executions []struct {
					RouteName    string `json:"route_name"`
					BoardedCount int64  `json:"boarded_count"`
					PendingCount int64  `json:"pending_count"`
				} `json:"executions"`
			} `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &env))
	require.Len(t, env.Data.Attributes.Vehicles, 1)
	require.Equal(t, exID.String(), env.Data.Attributes.Vehicles[0].RouteExecutionID)
	require.Equal(t, "ABC1D23", env.Data.Attributes.Vehicles[0].VehicleLabel)
	require.InDelta(t, lat, env.Data.Attributes.Vehicles[0].Lat, 1e-6)
	require.NotEmpty(t, env.Data.Attributes.Vehicles[0].MarkerStatus)
	require.Len(t, env.Data.Attributes.Executions, 1)
	require.Equal(t, "Rota A", env.Data.Attributes.Executions[0].RouteName)
	require.Equal(t, int64(1), env.Data.Attributes.Executions[0].BoardedCount)
	require.Equal(t, int64(1), env.Data.Attributes.Executions[0].PendingCount)
}

func TestExecutionBoard_happyPath_mapsRowsJSON(t *testing.T) {
	t.Parallel()
	exID := uuid.New()
	ppID := uuid.New()
	rtID := uuid.New()
	lr := &fakeLR{
		routeExists: true,
		boardRows: []mdomain.RouteBoardRow{{
			RouteExecutionID: exID,
			PickupPointID:    ppID,
			SequenceOrder:    1,
			BoardedCount:     2,
			AbsentCount:      1,
			PassengersAtStop: 4,
		}},
	}
	snapUC := mapp.NewGetLiveSnapshotUseCase(lr, &fakeCache{}, 0, nil)
	boardUC := mapp.NewGetExecutionBoardUseCase(lr)
	h := monhandler.New(snapUC, boardUC, 0)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	path := "/monitoring/routes/" + rtID.String() + "/execution-board?operational_date=2026-02-01"
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, rr.Code)

	var env struct {
		Data struct {
			Attributes struct {
				RouteID string `json:"route_id"`
				Rows    []struct {
					PickupPointID string `json:"pickup_point_id"`
					BoardedCount  int64  `json:"boarded_count"`
					PendingCount  int64  `json:"pending_count"`
				} `json:"rows"`
			} `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &env))
	require.Equal(t, rtID.String(), env.Data.Attributes.RouteID)
	require.Len(t, env.Data.Attributes.Rows, 1)
	require.Equal(t, ppID.String(), env.Data.Attributes.Rows[0].PickupPointID)
	require.Equal(t, int64(2), env.Data.Attributes.Rows[0].BoardedCount)
	require.Equal(t, int64(1), env.Data.Attributes.Rows[0].PendingCount)
}

func TestLiveStream_missingOperationalDate(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	h := monhandler.New(snapUC, mapp.NewGetExecutionBoardUseCase(&fakeLR{}), time.Second)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/monitoring/live-stream", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestLiveStream_invalidRouteUUID(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	h := monhandler.New(snapUC, mapp.NewGetExecutionBoardUseCase(&fakeLR{}), time.Second)
	r := newTestRouter(h)

	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/monitoring/live-stream?operational_date=2026-01-01&route_id=bad", nil))
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestLiveStream_emitsSnapshotSSE(t *testing.T) {
	t.Parallel()
	snapUC := mapp.NewGetLiveSnapshotUseCase(&fakeLR{}, &fakeCache{}, 0, nil)
	h := monhandler.New(snapUC, mapp.NewGetExecutionBoardUseCase(&fakeLR{}), 50*time.Millisecond)
	r := newTestRouter(h)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/monitoring/live-stream?operational_date=2026-01-01", nil)
	rr := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		r.ServeHTTP(rr, req)
		close(done)
	}()

	require.Eventually(t, func() bool {
		body := rr.Body.String()
		return strings.Contains(body, "data:") &&
			strings.Contains(body, "monitoring_live_snapshot") &&
			strings.Contains(body, `"alerts":[]`)
	}, 2*time.Second, 20*time.Millisecond)

	require.Equal(t, "text/event-stream", rr.Header().Get("Content-Type"))
	require.Equal(t, "no-cache", rr.Header().Get("Cache-Control"))
	cancel()
	<-done
}
