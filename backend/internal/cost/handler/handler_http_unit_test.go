package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	costapp "github.com/FlavioVilaca/tracking/internal/cost/application"
	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type allowAllPermCache struct{}

func (allowAllPermCache) GetPermissions(context.Context, string) ([]string, error) {
	return nil, nil
}
func (allowAllPermCache) HasPermission(context.Context, string, string) (bool, error) {
	return true, nil
}

type stubDriverReader struct {
	d   *rexecd.DriverBrief
	err error
}

func (s stubDriverReader) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	return s.d, s.err
}

func (s stubDriverReader) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	return s.d, s.err
}

func costUnitAuthMW(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithTenantID(r.Context(), tenantID)
			ctx = middleware.WithUserID(ctx, userID)
			ctx = middleware.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func newUnitCostHandler(t *testing.T, repo costd.Repository) *Handler {
	t.Helper()
	return New(
		stubDriverReader{d: &rexecd.DriverBrief{ID: uuid.New()}},
		costapp.NewCreateDriverFuelLogUseCase(repo, stubVehicleResolverUnit{vid: uuid.New()}, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(repo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(repo, nil),
		costapp.NewCreateFixedChargeUseCase(repo, nil),
		costapp.NewCreateReversalUseCase(repo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(repo, nil, nil),
		costapp.NewListCostEventsUseCase(repo),
		nil,
		nil,
		allowAllPermCache{},
	)
}

type stubVehicleResolverUnit struct {
	vid uuid.UUID
	err error
}

func (s stubVehicleResolverUnit) ResolveVehicleForDriverFuelLog(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return s.vid, s.err
}

func mountCostRoutes(t *testing.T, h *Handler, tenantID, userID uuid.UUID) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Use(costUnitAuthMW(tenantID, userID, "tenant_admin"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/cost", h.Routes())
	return r
}

func TestWriteCostErr_MapsBusinessAndDomainErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"business rule", &costapp.BusinessRuleViolation{Code: "ODOMETER_REGRESSION", Message: "regression"}, http.StatusUnprocessableEntity, "ODOMETER_REGRESSION"},
		{"no journey", costd.ErrNoActiveJourney, http.StatusNotFound, "FUEL_LOG_NO_JOURNEY"},
		{"no vehicle", costd.ErrNoOperationalVehicle, http.StatusNotFound, "FUEL_LOG_NO_VEHICLE"},
		{"not found", costd.ErrCostEventNotFound, http.StatusNotFound, ""},
		{"generic", errors.New("db down"), http.StatusInternalServerError, ""},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			writeCostErr(rr, tc.err)
			require.Equal(t, tc.status, rr.Code)
			if tc.code != "" {
				var env struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}
				require.NoError(t, json.NewDecoder(rr.Body).Decode(&env))
				require.Equal(t, tc.code, env.Error.Code)
			}
		})
	}
}

func TestPostWebFuelSupply_InvalidJSON(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/cost/fuel-supplies", strings.NewReader("{bad"))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostWebFuelSupply_WrongEnvelopeType(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	rr := httptest.NewRecorder()
	body := `{"data":{"type":"wrong","attributes":{}}}`
	req := httptest.NewRequest(http.MethodPost, "/cost/fuel-supplies", strings.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostFixedCharge_InvalidCategory422(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type": "fixed_charge_event",
			"attributes": map[string]any{
				"vehicle_id":      uuid.New().String(),
				"category":        "invalid_cat",
				"amount":          100,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": uuid.New().String(),
			},
		},
	})
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/cost/fixed-charges", bytes.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestGetEvents_InvalidVehicleID(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/cost/events?vehicle_id=not-uuid", nil)
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestGetEvents_InvalidEventType(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/cost/events?event_type=unknown_type", nil)
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestGetEvents_InvalidFromDate(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/cost/events?from=not-rfc3339", nil)
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestGetEvents_InvalidToDate(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/cost/events?to=bad-date", nil)
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostWebFuelSupply_MissingVehicleID(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"liters":          10,
				"amount":          50,
				"odometer_km":     1000,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": uuid.New().String(),
			},
		},
	})
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/cost/fuel-supplies", bytes.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostWebFuelSupply_InvalidOccurredAt(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"vehicle_id":      uuid.New().String(),
				"liters":          10,
				"amount":          50,
				"odometer_km":     1000,
				"occurred_at":     "yesterday",
				"client_event_id": uuid.New().String(),
			},
		},
	})
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/cost/fuel-supplies", bytes.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostAdjustment_ReasonRequired422(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type": "cost_adjustment",
			"attributes": map[string]any{
				"refers_to_event_id": uuid.New().String(),
				"reason":             "   ",
				"occurred_at":        time.Now().UTC().Format(time.RFC3339Nano),
				"delta_amount":       10,
				"client_event_id":    uuid.New().String(),
			},
		},
	})
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/cost/adjustments", bytes.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestPostReversal_InvalidOccurredAt(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type": "cost_reversal",
			"attributes": map[string]any{
				"refers_to_event_id": uuid.New().String(),
				"reason":             "duplicate",
				"occurred_at":        "invalid",
				"client_event_id":    uuid.New().String(),
			},
		},
	})
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/cost/reversals", bytes.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestPostFixedCharge_MissingVehicleID(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	h := newUnitCostHandler(t, &unitMemRepo{})
	r := mountCostRoutes(t, h, tenant, user)
	body, err := json.Marshal(map[string]any{
		"data": map[string]any{
			"type": "fixed_charge_event",
			"attributes": map[string]any{
				"category":        "insurance",
				"amount":          100,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": uuid.New().String(),
			},
		},
	})
	require.NoError(t, err)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/cost/fixed-charges", bytes.NewReader(body))
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestGetEvents_ReturnsSeededEvents(t *testing.T) {
	t.Parallel()
	tenant, user := uuid.New(), uuid.New()
	repo := &unitMemRepo{tenantID: tenant}
	evID := uuid.New()
	vid := uuid.New()
	repo.events = []costd.CostEvent{{
		ID: evID, TenantID: tenant, VehicleID: vid, EventType: costd.EventFuelSupply,
		OccurredAt: time.Now().UTC(), Amount: "50.00", Currency: "BRL", Source: "web",
		CreatedBy: user, CreatedAt: time.Now().UTC(), Payload: []byte(`{}`), ClientEventID: uuid.New(),
	}}
	h := newUnitCostHandler(t, repo)
	r := mountCostRoutes(t, h, tenant, user)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/cost/events", nil)
	r.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	var env struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&env))
	require.Len(t, env.Data, 1)
}

func TestPostWebFuelSupply_UnconfiguredHandler_InternalError(t *testing.T) {
	t.Parallel()
	h := &Handler{}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}"))
	h.postWebFuelSupply(rr, req)
	require.Equal(t, http.StatusInternalServerError, rr.Code)
}

// unitMemRepo is a minimal in-handler-package fake (handler tests cannot import application memRepo).
type unitMemRepo struct {
	tenantID uuid.UUID
	events   []costd.CostEvent
	lastOdo  map[uuid.UUID]float64
}

func (m *unitMemRepo) InsertOrGet(_ context.Context, e costd.CostEvent) (costd.CostEvent, bool, error) {
	if m.lastOdo == nil {
		m.lastOdo = map[uuid.UUID]float64{}
	}
	for i := range m.events {
		x := &m.events[i]
		if x.TenantID == e.TenantID && x.ClientEventID == e.ClientEventID {
			return *x, false, nil
		}
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}
	m.events = append(m.events, e)
	return e, true, nil
}

func (m *unitMemRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (costd.CostEvent, error) {
	for _, x := range m.events {
		if x.TenantID == tenantID && x.ID == id {
			return x, nil
		}
	}
	return costd.CostEvent{}, costd.ErrCostEventNotFound
}

func (m *unitMemRepo) GetLastFuelOdometerKm(_ context.Context, _ uuid.UUID, vehicleID uuid.UUID) (*float64, error) {
	if m.lastOdo == nil {
		return nil, nil
	}
	if v, ok := m.lastOdo[vehicleID]; ok {
		return &v, nil
	}
	return nil, nil
}

func (m *unitMemRepo) List(_ context.Context, tenantID uuid.UUID, f costd.ListFilter) ([]costd.CostEvent, int64, error) {
	var out []costd.CostEvent
	for _, x := range m.events {
		if x.TenantID != tenantID {
			continue
		}
		if f.VehicleID != nil && x.VehicleID != *f.VehicleID {
			continue
		}
		out = append(out, x)
	}
	return out, int64(len(out)), nil
}
