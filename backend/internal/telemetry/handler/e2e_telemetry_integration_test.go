//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	driverinfra "github.com/FlavioVilaca/tracking/internal/driver/infrastructure"
	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	passengerinfra "github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/database"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	routeinfra "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
	rexecapp "github.com/FlavioVilaca/tracking/internal/routeexecution/application"
	rexechandler "github.com/FlavioVilaca/tracking/internal/routeexecution/handler"
	rexecinfra "github.com/FlavioVilaca/tracking/internal/routeexecution/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	telemetryapp "github.com/FlavioVilaca/tracking/internal/telemetry/application"
	telemetryhandler "github.com/FlavioVilaca/tracking/internal/telemetry/handler"
	telemetryinfra "github.com/FlavioVilaca/tracking/internal/telemetry/infrastructure"
	vehicleinfra "github.com/FlavioVilaca/tracking/internal/vehicle/infrastructure"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func telemetryAuthMW(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := platformmw.WithTenantID(r.Context(), tenantID)
			ctx = platformmw.WithUserID(ctx, userID)
			ctx = platformmw.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func telemetryDoHTTP(t *testing.T, method, urlStr string, body any) *http.Response {
	t.Helper()
	var rd io.Reader = http.NoBody
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, urlStr, rd)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func telemetryReadResp(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(b)
}

func newTelRexecHandler(t *testing.T, pool *pgxpool.Pool) *rexechandler.Handler {
	t.Helper()
	txManager := database.NewPgxTxManager(pool)
	store := rexecinfra.NewPostgres(pool)
	routeRepo := routeinfra.NewRepository(pool)
	driverRepo := driverinfra.NewRepository(pool)
	vehicleRepo := vehicleinfra.NewRepository(pool)
	passengerRepo := passengerinfra.NewPassengerRepository(pool)
	pickupRepo := passengerinfra.NewPickupPointRepository(pool)
	driverBrief := rexecinfra.NewDriverBriefReader(driverRepo)
	getExecDriver := rexecapp.NewGetRouteExecutionDriverUseCase(store, driverBrief)
	rexecGetOpView := rexecapp.NewGetDriverRouteOperationalViewUseCase(getExecDriver, routeRepo, pickupRepo, passengerRepo, store)

	return rexechandler.New(
		driverBrief,
		rexecapp.NewGetActiveJourneyUseCase(store),
		rexecapp.NewStartJourneyUseCase(txManager, store, store, rexecinfra.NewTenantTimezoneReader(pool), identityinfra.NewTenantStatusAdapter(pool)),
		rexecapp.NewEndJourneyUseCase(txManager, store, store, identityinfra.NewTenantStatusAdapter(pool)),
		rexecapp.NewCreateRouteExecutionUseCase(store, store, driverBrief, rexecinfra.NewVehicleBriefReader(vehicleRepo),
			rexecinfra.NewRouteOperabilityGate(routeRepo, routeinfra.NewClientReader(pool), rexecapp.NewStartRouteExecutionUseCase()), identityinfra.NewTenantStatusAdapter(pool)),
		rexecapp.NewPostExecutionEventUseCase(txManager, store, store, store,
			driverBrief,
			identityinfra.NewTenantStatusAdapter(pool),
			rexecinfra.NewRoutePublishedSnapshotReader(routeRepo),
			rexecinfra.NewPassengerPickupReader(pool),
			rexecinfra.NewRouteOperabilityGate(routeRepo, routeinfra.NewClientReader(pool), rexecapp.NewStartRouteExecutionUseCase())),
		rexecapp.NewAssumeRouteExecutionUseCase(txManager, store, store,
			driverBrief,
			rexecinfra.NewVehicleBriefReader(vehicleRepo),
			identityinfra.NewTenantStatusAdapter(pool)),
		getExecDriver,
		rexecapp.NewGetRouteExecutionAdminUseCase(store),
		rexecapp.NewListMyRouteExecutionsUseCase(store, store, driverBrief),
		rexecapp.NewListRouteExecutionsAdminUseCase(store),
		rexecapp.NewPatchRouteExecutionUseCase(store, driverBrief),
		rexecGetOpView,
	)
}

func telemetryPointPayload(ts time.Time) map[string]any {
	return map[string]any{
		"recorded_at": ts.UTC().Format(time.RFC3339Nano),
		"latitude":    -23.55,
		"longitude":   -46.63,
	}
}

func newTelemetryIngestUC(t *testing.T, pool *pgxpool.Pool) *telemetryapp.IngestBatchUseCase {
	t.Helper()
	store := rexecinfra.NewPostgres(pool)
	return telemetryapp.NewIngestBatchUseCase(
		telemetryinfra.NewOperationalContextAdapter(store, store),
		telemetryinfra.NewOperationalContextAdapter(store, store),
		telemetryinfra.NewPostgresLivePositionStore(pool),
		telemetryinfra.NewPostgresTelemetryTrailStore(pool),
		telemetryinfra.NewPostgresTrailGapReader(pool),
		9000,
	)
}

func TestTelemetry_NoActiveJourney404(t *testing.T) {
	pool := requireSharedPool(t)
	uc := newTelemetryIngestUC(t, pool)
	dreader := telemetryinfra.NewDriverProfileAdapter(rexecinfra.NewDriverBriefReader(driverinfra.NewRepository(pool)))

	tenant := testfixtures.SeedTenant(t, pool, "Tel404", testfixtures.FreshTenantCNPJ())
	user := testfixtures.SeedUser(t, pool, tenant)
	_ = testfixtures.SeedVehicle(t, pool, tenant, "TEL404", 20, "active")
	_ = testfixtures.SeedDriver(t, pool, tenant, user, "active")

	r := chi.NewRouter()
	r.Route("/api/v1/drivers/me", func(sr chi.Router) {
		sr.Use(telemetryAuthMW(tenant, user, "driver"))
		sr.Use(platformmw.RequireTenantScope)
		sr.Mount("/", newTelRexecHandler(t, pool).DriverMeRoutes())
		telemetryhandler.New(uc, dreader).AttachTo(sr)
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	body := map[string]any{
		"data": map[string]any{
			"type": "telemetry_batch",
			"attributes": map[string]any{
				"points": []map[string]any{telemetryPointPayload(time.Now())},
			},
		},
	}
	resp := telemetryDoHTTP(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/telemetry/batches", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode, telemetryReadResp(t, resp))
}

func TestTelemetry_IngestOK(t *testing.T) {
	ctx := context.Background()
	pool := requireSharedPool(t)
	uc := newTelemetryIngestUC(t, pool)
	dreader := telemetryinfra.NewDriverProfileAdapter(rexecinfra.NewDriverBriefReader(driverinfra.NewRepository(pool)))

	tenant := testfixtures.SeedTenant(t, pool, "Tel200", testfixtures.FreshTenantCNPJ())
	user := testfixtures.SeedUser(t, pool, tenant)
	cid := testfixtures.SeedClient(t, pool, tenant, testfixtures.FreshClientCNPJ())
	vid := testfixtures.SeedVehicle(t, pool, tenant, "TEL200", 20, "active")
	did := testfixtures.SeedDriver(t, pool, tenant, user, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenant, cid, vid, did)

	r := chi.NewRouter()
	r.Route("/api/v1/drivers/me", func(sr chi.Router) {
		sr.Use(telemetryAuthMW(tenant, user, "driver"))
		sr.Use(platformmw.RequireTenantScope)
		sr.Mount("/", newTelRexecHandler(t, pool).DriverMeRoutes())
		telemetryhandler.New(uc, dreader).AttachTo(sr)
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	loc, err := time.LoadLocation("America/Sao_Paulo")
	require.NoError(t, err)
	today := time.Now().In(loc).Format("2006-01-02")

	jr := telemetryDoHTTP(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/journey", map[string]any{
		"operational_date": today,
		"started_at":       time.Now().UTC().Format(time.RFC3339Nano),
	})
	require.Equal(t, http.StatusCreated, jr.StatusCode, telemetryReadResp(t, jr))
	_ = jr.Body.Close()

	cr := telemetryDoHTTP(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/route-executions", map[string]any{
		"route_id":             routeID.String(),
		"direction":            "outbound",
		"effective_vehicle_id": vid.String(),
	})
	crRaw := telemetryReadResp(t, cr)
	defer func() { _ = cr.Body.Close() }()
	require.Equal(t, http.StatusCreated, cr.StatusCode, crRaw)
	var crParsed struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(crRaw), &crParsed))
	execID := crParsed.Data["id"].(string)

	ev := telemetryDoHTTP(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/route-executions/"+execID+"/events", map[string]any{
		"client_event_id":    uuid.New().String(),
		"device_occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
		"event_type":         "route_start",
	})
	require.Equal(t, http.StatusCreated, ev.StatusCode, telemetryReadResp(t, ev))
	_ = ev.Body.Close()

	ts := time.Now().UTC().Truncate(time.Millisecond)
	tp := telemetryPointPayload(ts)
	tp["route_execution_id"] = execID

	res := telemetryDoHTTP(t, http.MethodPost, srv.URL+"/api/v1/drivers/me/telemetry/batches", map[string]any{
		"data": map[string]any{
			"type":       "telemetry_batch",
			"attributes": map[string]any{"points": []map[string]any{tp}},
		},
	})
	defer res.Body.Close()
	resRaw := telemetryReadResp(t, res)
	require.Equal(t, http.StatusOK, res.StatusCode, resRaw)

	var jrOut struct {
		Data struct {
			Attributes struct {
				VehicleID string `json:"vehicle_id"`
			} `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(resRaw), &jrOut))

	vGot := strings.TrimSpace(jrOut.Data.Attributes.VehicleID)
	require.Equal(t, vid.String(), vGot)

	var lat float64
	err = pool.QueryRow(ctx, `
SELECT lat FROM vehicle_live_position WHERE tenant_id = $1 AND vehicle_id = $2`,
		tenant, vGot).Scan(&lat)
	require.NoError(t, err)
	require.InDelta(t, -23.55, lat, 0.001)

	var trailCount int
	err = pool.QueryRow(ctx, `
SELECT COUNT(*) FROM vehicle_telemetry_points WHERE tenant_id = $1 AND vehicle_id = $2`,
		tenant, vGot).Scan(&trailCount)
	require.NoError(t, err)
	require.Equal(t, 1, trailCount)
}

func TestTelemetry_DriverProfileAdapter_happyPath(t *testing.T) {
	pool := requireSharedPool(t)
	tenant := testfixtures.SeedTenant(t, pool, "TelDrv", testfixtures.FreshTenantCNPJ())
	user := testfixtures.SeedUser(t, pool, tenant)
	did := testfixtures.SeedDriver(t, pool, tenant, user, "active")

	adapter := telemetryinfra.NewDriverProfileAdapter(rexecinfra.NewDriverBriefReader(driverinfra.NewRepository(pool)))
	prof, err := adapter.GetByUserID(context.Background(), tenant, user)
	require.NoError(t, err)
	require.NotNil(t, prof)
	require.Equal(t, did, prof.ID)
}
