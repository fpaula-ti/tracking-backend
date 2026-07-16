//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	costapp "github.com/FlavioVilaca/tracking/internal/cost/application"
	costhandler "github.com/FlavioVilaca/tracking/internal/cost/handler"
	costinfra "github.com/FlavioVilaca/tracking/internal/cost/infrastructure"
	driverinfra "github.com/FlavioVilaca/tracking/internal/driver/infrastructure"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	rexecinfra "github.com/FlavioVilaca/tracking/internal/routeexecution/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func makeAuthMiddleware(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithTenantID(r.Context(), tenantID)
			ctx = middleware.WithUserID(ctx, userID)
			ctx = middleware.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func doJSONAuth(t *testing.T, method, url, token string, body any) *http.Response {
	t.Helper()
	var rd io.Reader = http.NoBody
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rd)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func TestCost_WebFuelSupply_AndList(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "CostTenant", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "CST9001", 20, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, "tenant_admin"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/cost", h.Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	cid := uuid.New()
	body := map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"liters":          40.5,
				"amount":          280.12,
				"odometer_km":     12000.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": cid.String(),
			},
		},
	}
	resp := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	data := env["data"].(map[string]any)
	attr := data["attributes"].(map[string]any)
	require.Equal(t, "fuel_supply", attr["event_type"])

	resp2 := doJSONAuth(t, http.MethodGet, srv.URL+"/api/v1/cost/events?vehicle_id="+vehicleID.String(), "", nil)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)
}

func TestCost_WebFuel_OdometerRegression_422(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "CostTenantOdo", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "CST9010", 20, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	costRepo := costinfra.NewRepository(pool)
	h := costhandler.New(
		nil,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, nil, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, "tenant_admin"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/cost", h.Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	first := map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"liters":          40.0,
				"amount":          200.0,
				"odometer_km":     12000.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": uuid.New().String(),
			},
		},
	}
	resp1 := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", first)
	defer resp1.Body.Close()
	require.Equal(t, http.StatusCreated, resp1.StatusCode)

	regression := map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"liters":          40.0,
				"amount":          200.0,
				"odometer_km":     5000.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": uuid.New().String(),
			},
		},
	}
	resp2 := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", regression)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp2.StatusCode)

	var errBody map[string]any
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&errBody))
	errObj := errBody["error"].(map[string]any)
	require.Equal(t, costapp.ODOMETER_REGRESSION, errObj["code"])
}

func TestCost_WebFuel_IdempotentClientEvent(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "CostTenant2", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "CST9002", 20, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, "tenant_admin"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/cost", h.Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	cid := uuid.New()
	body := map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"liters":          10.0,
				"amount":          50.0,
				"odometer_km":     5000.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": cid.String(),
			},
		},
	}
	r1 := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", body)
	defer r1.Body.Close()
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	var e1 map[string]any
	require.NoError(t, json.NewDecoder(r1.Body).Decode(&e1))
	id1 := e1["data"].(map[string]any)["attributes"].(map[string]any)["id"].(string)

	r2 := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", body)
	defer r2.Body.Close()
	require.Equal(t, http.StatusCreated, r2.StatusCode)
	var e2 map[string]any
	require.NoError(t, json.NewDecoder(r2.Body).Decode(&e2))
	id2 := e2["data"].(map[string]any)["attributes"].(map[string]any)["id"].(string)
	require.Equal(t, id1, id2)
}

func TestCost_Maintenance_Fixed_Reversal(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "CostTenant3", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "CST9003", 20, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, "tenant_admin"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/cost", h.Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	now := time.Now().UTC().Format(time.RFC3339Nano)

	maintBody := map[string]any{
		"data": map[string]any{
			"type": "maintenance_record",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"kind":            "preventive",
				"description":     "troca oleo",
				"amount":          120.0,
				"occurred_at":     now,
				"client_event_id": uuid.New().String(),
			},
		},
	}
	rm := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/maintenance-records", "", maintBody)
	defer rm.Body.Close()
	require.Equal(t, http.StatusCreated, rm.StatusCode)

	fixedBody := map[string]any{
		"data": map[string]any{
			"type": "fixed_charge_event",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"category":        "insurance",
				"amount":          500.0,
				"occurred_at":     now,
				"client_event_id": uuid.New().String(),
			},
		},
	}
	rf := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fixed-charges", "", fixedBody)
	defer rf.Body.Close()
	require.Equal(t, http.StatusCreated, rf.StatusCode)

	fuelBody := map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"liters":          20.0,
				"amount":          100.0,
				"odometer_km":     8000.0,
				"occurred_at":     now,
				"client_event_id": uuid.New().String(),
			},
		},
	}
	rfuel := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", fuelBody)
	defer rfuel.Body.Close()
	require.Equal(t, http.StatusCreated, rfuel.StatusCode)
	var fuelEnv map[string]any
	require.NoError(t, json.NewDecoder(rfuel.Body).Decode(&fuelEnv))
	fuelID := fuelEnv["data"].(map[string]any)["attributes"].(map[string]any)["id"].(string)

	revBody := map[string]any{
		"data": map[string]any{
			"type": "cost_reversal",
			"attributes": map[string]any{
				"refers_to_event_id": fuelID,
				"reason":             "duplicate entry",
				"occurred_at":        now,
				"client_event_id":    uuid.New().String(),
			},
		},
	}
	rr := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/reversals", "", revBody)
	defer rr.Body.Close()
	require.Equal(t, http.StatusCreated, rr.StatusCode)

	adjBody := map[string]any{
		"data": map[string]any{
			"type": "cost_adjustment",
			"attributes": map[string]any{
				"refers_to_event_id": fuelID,
				"reason":             "rounding correction",
				"delta_amount":       -1.5,
				"occurred_at":        now,
				"client_event_id":    uuid.New().String(),
			},
		},
	}
	ra := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/adjustments", "", adjBody)
	defer ra.Body.Close()
	require.Equal(t, http.StatusCreated, ra.StatusCode)
}

func TestCost_HandlerValidationErrors(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "CostTenantVal", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "CSTVAL1", 20, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, "tenant_admin"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/cost", h.Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	rBadV := doJSONAuth(t, http.MethodGet, srv.URL+"/api/v1/cost/events?vehicle_id=xyz", "", nil)
	defer rBadV.Body.Close()
	require.Equal(t, http.StatusBadRequest, rBadV.StatusCode)

	rBadET := doJSONAuth(t, http.MethodGet, srv.URL+"/api/v1/cost/events?event_type=nope", "", nil)
	defer rBadET.Body.Close()
	require.Equal(t, http.StatusBadRequest, rBadET.StatusCode)

	rBadFrom := doJSONAuth(t, http.MethodGet, srv.URL+"/api/v1/cost/events?from=not-date", "", nil)
	defer rBadFrom.Body.Close()
	require.Equal(t, http.StatusBadRequest, rBadFrom.StatusCode)

	rBadTo := doJSONAuth(t, http.MethodGet, srv.URL+"/api/v1/cost/events?to=not-date", "", nil)
	defer rBadTo.Body.Close()
	require.Equal(t, http.StatusBadRequest, rBadTo.StatusCode)

	rBadFuel := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", `{`)
	defer rBadFuel.Body.Close()
	require.Equal(t, http.StatusBadRequest, rBadFuel.StatusCode)

	rWrongType := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", map[string]any{
		"data": map[string]any{"type": "wrong", "attributes": map[string]any{}},
	})
	defer rWrongType.Body.Close()
	require.Equal(t, http.StatusBadRequest, rWrongType.StatusCode)

	now := time.Now().UTC().Format(time.RFC3339Nano)
	rNoVehicle := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"vehicle_id":      uuid.Nil.String(),
				"liters":          1.0,
				"amount":          1.0,
				"odometer_km":     1.0,
				"occurred_at":     now,
				"client_event_id": uuid.New().String(),
			},
		},
	})
	defer rNoVehicle.Body.Close()
	require.Equal(t, http.StatusBadRequest, rNoVehicle.StatusCode)

	rOKFilter := doJSONAuth(t, http.MethodGet, srv.URL+"/api/v1/cost/events?vehicle_id="+vehicleID.String()+"&event_type=fuel_supply", "", nil)
	defer rOKFilter.Body.Close()
	require.Equal(t, http.StatusOK, rOKFilter.StatusCode)

	rOKRange := doJSONAuth(t, http.MethodGet, srv.URL+"/api/v1/cost/events?from=2020-01-01T00:00:00Z&to=2030-01-01T00:00:00Z", "", nil)
	defer rOKRange.Body.Close()
	require.Equal(t, http.StatusOK, rOKRange.StatusCode)
}

func TestCost_DriverFuelLog_InProgressExecution(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := testfixtures.SeedTenant(t, pool, "DrvFuelTen", testfixtures.FreshTenantCNPJ())
	driverUserID := testfixtures.SeedUser(t, pool, tenantID)
	driverID := testfixtures.SeedDriver(t, pool, tenantID, driverUserID, "active")
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "DRV-FUEL1", 20, "active")
	clientID := testfixtures.SeedClient(t, pool, tenantID, "33444556000109")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	journeyID := uuid.New()
	opDate := testfixtures.TodayOperationalString()
	_, err := pool.Exec(ctx, `
		INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
		VALUES ($1, $2, $3, $4::date, 'active', now())`,
		journeyID, tenantID, driverID, opDate)
	require.NoError(t, err)

	execID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO route_executions (
		  id, tenant_id, journey_id, route_id, operational_date, direction,
		  effective_vehicle_id, effective_driver_id, status, started_at, route_published_version
		) VALUES ($1, $2, $3, $4, $5::date, 'outbound', $6, $7, 'in_progress', now(), 1)`,
		execID, tenantID, journeyID, routeID, opDate, vehicleID, driverID)
	require.NoError(t, err)

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	dm := chi.NewRouter()
	h.AttachDriverRoutes(dm)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, driverUserID, "driver"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", dm)
	srv := httptest.NewServer(r)
	defer srv.Close()

	cid := uuid.New()
	body := map[string]any{
		"data": map[string]any{
			"type": "fuel_log",
			"attributes": map[string]any{
				"liters":          12.0,
				"amount":          60.0,
				"odometer_km":     3333.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": cid.String(),
			},
		},
	}
	resp := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/fuel-logs", "", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestCost_DriverFuelLog_LatestExecutionFallback(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := testfixtures.SeedTenant(t, pool, "DrvFuelTen2", testfixtures.FreshTenantCNPJ())
	driverUserID := testfixtures.SeedUser(t, pool, tenantID)
	driverID := testfixtures.SeedDriver(t, pool, tenantID, driverUserID, "active")
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "DRV-FUEL2", 20, "active")
	clientID := testfixtures.SeedClient(t, pool, tenantID, "22333444000188")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	journeyID := uuid.New()
	opDate := testfixtures.TodayOperationalString()
	_, err := pool.Exec(ctx, `
		INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
		VALUES ($1, $2, $3, $4::date, 'active', now())`,
		journeyID, tenantID, driverID, opDate)
	require.NoError(t, err)

	execID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO route_executions (
		  id, tenant_id, journey_id, route_id, operational_date, direction,
		  effective_vehicle_id, effective_driver_id, status, started_at, ended_at, route_published_version
		) VALUES ($1, $2, $3, $4, $5::date, 'outbound', $6, $7, 'completed', now(), now(), 1)`,
		execID, tenantID, journeyID, routeID, opDate, vehicleID, driverID)
	require.NoError(t, err)

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	dm := chi.NewRouter()
	h.AttachDriverRoutes(dm)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, driverUserID, "driver"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", dm)
	srv := httptest.NewServer(r)
	defer srv.Close()

	cid := uuid.New()
	body := map[string]any{
		"data": map[string]any{
			"type": "fuel_log",
			"attributes": map[string]any{
				"liters":          11.0,
				"amount":          55.0,
				"odometer_km":     3400.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": cid.String(),
			},
		},
	}
	resp := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/fuel-logs", "", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestCost_DriverFuelLog_NoActiveJourney(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "DrvFuelTen3", testfixtures.FreshTenantCNPJ())
	driverUserID := testfixtures.SeedUser(t, pool, tenantID)
	_ = testfixtures.SeedDriver(t, pool, tenantID, driverUserID, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	dm := chi.NewRouter()
	h.AttachDriverRoutes(dm)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, driverUserID, "driver"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", dm)
	srv := httptest.NewServer(r)
	defer srv.Close()

	cid := uuid.New()
	body := map[string]any{
		"data": map[string]any{
			"type": "fuel_log",
			"attributes": map[string]any{
				"liters":          11.0,
				"amount":          55.0,
				"odometer_km":     3400.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": cid.String(),
			},
		},
	}
	resp := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/fuel-logs", "", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestCost_DriverFuelLog_NoOperationalVehicle(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := testfixtures.SeedTenant(t, pool, "DrvFuelTen4", testfixtures.FreshTenantCNPJ())
	driverUserID := testfixtures.SeedUser(t, pool, tenantID)
	driverID := testfixtures.SeedDriver(t, pool, tenantID, driverUserID, "active")

	journeyID := uuid.New()
	opDate := testfixtures.TodayOperationalString()
	_, err := pool.Exec(ctx, `
		INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
		VALUES ($1, $2, $3, $4::date, 'active', now())`,
		journeyID, tenantID, driverID, opDate)
	require.NoError(t, err)

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	dm := chi.NewRouter()
	h.AttachDriverRoutes(dm)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, driverUserID, "driver"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", dm)
	srv := httptest.NewServer(r)
	defer srv.Close()

	cid := uuid.New()
	body := map[string]any{
		"data": map[string]any{
			"type": "fuel_log",
			"attributes": map[string]any{
				"liters":          11.0,
				"amount":          55.0,
				"odometer_km":     3400.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": cid.String(),
			},
		},
	}
	resp := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/fuel-logs", "", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestCost_DriverFuelLog_InvalidJSON(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "DrvFuelTen5", testfixtures.FreshTenantCNPJ())
	driverUserID := testfixtures.SeedUser(t, pool, tenantID)
	_ = testfixtures.SeedDriver(t, pool, tenantID, driverUserID, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	dm := chi.NewRouter()
	h.AttachDriverRoutes(dm)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, driverUserID, "driver"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", dm)
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/fuel-logs", "", `{`)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCost_DriverFuelLog_WrongEnvelopeType(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "DrvFuelTen6", testfixtures.FreshTenantCNPJ())
	driverUserID := testfixtures.SeedUser(t, pool, tenantID)
	_ = testfixtures.SeedDriver(t, pool, tenantID, driverUserID, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	dm := chi.NewRouter()
	h.AttachDriverRoutes(dm)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, driverUserID, "driver"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", dm)
	srv := httptest.NewServer(r)
	defer srv.Close()

	body := map[string]any{
		"data": map[string]any{
			"type":       "not_fuel_log",
			"attributes": map[string]any{},
		},
	}
	resp := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/fuel-logs", "", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCost_DriverFuelLog_InvalidFuelInput(t *testing.T) {
	pool := requireSharedPool(t)
	ctx := context.Background()

	tenantID := testfixtures.SeedTenant(t, pool, "DrvFuelTen7", testfixtures.FreshTenantCNPJ())
	driverUserID := testfixtures.SeedUser(t, pool, tenantID)
	driverID := testfixtures.SeedDriver(t, pool, tenantID, driverUserID, "active")
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "DRV-FUEL7", 20, "active")
	clientID := testfixtures.SeedClient(t, pool, tenantID, "44333222000266")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)

	journeyID := uuid.New()
	opDate := testfixtures.TodayOperationalString()
	_, err := pool.Exec(ctx, `
		INSERT INTO driver_journeys (id, tenant_id, driver_id, operational_date, status, started_at)
		VALUES ($1, $2, $3, $4::date, 'active', now())`,
		journeyID, tenantID, driverID, opDate)
	require.NoError(t, err)

	execID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO route_executions (
		  id, tenant_id, journey_id, route_id, operational_date, direction,
		  effective_vehicle_id, effective_driver_id, status, started_at, route_published_version
		) VALUES ($1, $2, $3, $4, $5::date, 'outbound', $6, $7, 'in_progress', now(), 1)`,
		execID, tenantID, journeyID, routeID, opDate, vehicleID, driverID)
	require.NoError(t, err)

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	dm := chi.NewRouter()
	h.AttachDriverRoutes(dm)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, driverUserID, "driver"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", dm)
	srv := httptest.NewServer(r)
	defer srv.Close()

	cid := uuid.New()
	body := map[string]any{
		"data": map[string]any{
			"type": "fuel_log",
			"attributes": map[string]any{
				"liters":          0.0,
				"amount":          60.0,
				"odometer_km":     3333.0,
				"occurred_at":     time.Now().UTC().Format(time.RFC3339Nano),
				"client_event_id": cid.String(),
			},
		},
	}
	resp := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/fuel-logs", "", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestCost_CostEndpoints_ValidationErrors(t *testing.T) {
	pool := requireSharedPool(t)

	ctx := context.Background()
	tenantID := testfixtures.SeedTenant(t, pool, "CostVal2", testfixtures.FreshTenantCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, "CSTVAL2", 20, "active")

	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	rexecStore := rexecinfra.NewPostgres(pool)
	driverRepo := driverinfra.NewRepository(pool)
	rexecDriverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	costRepo := costinfra.NewRepository(pool)
	resolver := costinfra.NewDriverFuelVehicleResolver(rexecStore, rexecStore)
	h := costhandler.New(
		rexecDriverBrief,
		costapp.NewCreateDriverFuelLogUseCase(costRepo, resolver, nil, nil),
		costapp.NewCreateWebFuelSupplyUseCase(costRepo, nil, nil),
		costapp.NewCreateMaintenanceUseCase(costRepo, nil),
		costapp.NewCreateFixedChargeUseCase(costRepo, nil),
		costapp.NewCreateReversalUseCase(costRepo, nil, nil),
		costapp.NewCreateAdjustmentUseCase(costRepo, nil, nil),
		costapp.NewListCostEventsUseCase(costRepo),
		nil,
		nil,
		permCache,
	)

	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(tenantID, userID, "tenant_admin"))
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/cost", h.Routes())
	srv := httptest.NewServer(r)
	defer srv.Close()

	rm := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/maintenance-records", "", `{`)
	defer rm.Body.Close()
	require.Equal(t, http.StatusBadRequest, rm.StatusCode)

	rw := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/maintenance-records", "", map[string]any{
		"data": map[string]any{"type": "wrong", "attributes": map[string]any{}},
	})
	defer rw.Body.Close()
	require.Equal(t, http.StatusBadRequest, rw.StatusCode)

	now := time.Now().UTC().Format(time.RFC3339Nano)
	rbadMaint := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/maintenance-records", "", map[string]any{
		"data": map[string]any{
			"type": "maintenance_record",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"kind":            "preventive",
				"description":     "",
				"amount":          10.0,
				"occurred_at":     now,
				"client_event_id": uuid.New().String(),
			},
		},
	})
	defer rbadMaint.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, rbadMaint.StatusCode)

	rfx := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fixed-charges", "", map[string]any{
		"data": map[string]any{"type": "wrong", "attributes": map[string]any{}},
	})
	defer rfx.Body.Close()
	require.Equal(t, http.StatusBadRequest, rfx.StatusCode)

	rev := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/reversals", "", map[string]any{
		"data": map[string]any{"type": "wrong", "attributes": map[string]any{}},
	})
	defer rev.Body.Close()
	require.Equal(t, http.StatusBadRequest, rev.StatusCode)

	adj := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/adjustments", "", map[string]any{
		"data": map[string]any{"type": "wrong", "attributes": map[string]any{}},
	})
	defer adj.Body.Close()
	require.Equal(t, http.StatusBadRequest, adj.StatusCode)

	rev404 := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/reversals", "", map[string]any{
		"data": map[string]any{
			"type": "cost_reversal",
			"attributes": map[string]any{
				"refers_to_event_id": uuid.New().String(),
				"reason":             "missing original",
				"occurred_at":        now,
				"client_event_id":    uuid.New().String(),
			},
		},
	})
	defer rev404.Body.Close()
	require.Equal(t, http.StatusNotFound, rev404.StatusCode)

	rBadFuelOcc := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/fuel-supplies", "", map[string]any{
		"data": map[string]any{
			"type": "fuel_supply",
			"attributes": map[string]any{
				"vehicle_id":      vehicleID.String(),
				"liters":          10.0,
				"amount":          50.0,
				"odometer_km":     1000.0,
				"occurred_at":     "not-rfc3339",
				"client_event_id": uuid.New().String(),
			},
		},
	})
	defer rBadFuelOcc.Body.Close()
	require.Equal(t, http.StatusBadRequest, rBadFuelOcc.StatusCode)

	adj404 := doJSONAuth(t, http.MethodPost, srv.URL+"/api/v1/cost/adjustments", "", map[string]any{
		"data": map[string]any{
			"type": "cost_adjustment",
			"attributes": map[string]any{
				"refers_to_event_id": uuid.New().String(),
				"reason":             "no row",
				"delta_amount":       1.0,
				"occurred_at":        now,
				"client_event_id":    uuid.New().String(),
			},
		},
	})
	defer adj404.Body.Close()
	require.Equal(t, http.StatusNotFound, adj404.StatusCode)

	rPage := doJSONAuth(t, http.MethodGet, srv.URL+"/api/v1/cost/events?page=50&per_page=10", "", nil)
	defer rPage.Body.Close()
	require.Equal(t, http.StatusOK, rPage.StatusCode)
}
