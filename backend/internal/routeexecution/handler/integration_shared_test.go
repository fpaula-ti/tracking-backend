//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"

	platformintegrationtest "github.com/FlavioVilaca/tracking/internal/platform/integrationtest"
	platformmw "github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

var (
	sharedPool      *pgxpool.Pool
	sharedContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pool, container, err := platformintegrationtest.StartPostgresContainer(ctx)
	if err != nil {
		log.Printf("skipping routeexecution handler integration tests: %v", err)
		os.Exit(0)
	}
	sharedContainer = container
	if err := platformintegrationtest.ApplyMigrations(ctx, pool, testfixtures.MigrationPathsRelative()); err != nil {
		pool.Close()
		_ = container.Terminate(ctx)
		log.Fatalf("migrations: %v", err)
	}
	sharedPool = pool
	code := m.Run()
	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

func requireSharedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if sharedPool == nil {
		t.Skip("postgres container not available (TestMain skipped)")
	}
	return sharedPool
}

type rexFixture struct {
	TenantID  uuid.UUID
	UserID    uuid.UUID
	OfficeID  uuid.UUID
	ClientID  uuid.UUID
	VehicleID uuid.UUID
	DriverID  uuid.UUID
	RouteID   uuid.UUID
}

func seedRexFixture(t *testing.T, pool *pgxpool.Pool) rexFixture {
	t.Helper()
	ctx := context.Background()
	cnpj := testfixtures.FreshTenantCNPJ()
	tenantID := testfixtures.SeedTenant(t, pool, "T-"+cnpj[len(cnpj)-8:], cnpj)
	userID := testfixtures.SeedUser(t, pool, tenantID)
	officeID := testfixtures.SeedUser(t, pool, tenantID)
	clientID := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("REX"), 20, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID := testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)
	_, err := pool.Exec(ctx, `UPDATE drivers SET base_lat=$1, base_lng=$2 WHERE id=$3`, -23.5, -46.6, driverID)
	require.NoError(t, err)
	return rexFixture{
		TenantID:  tenantID,
		UserID:    userID,
		OfficeID:  officeID,
		ClientID:  clientID,
		VehicleID: vehicleID,
		DriverID:  driverID,
		RouteID:   routeID,
	}
}

func todaySaoPaulo(t *testing.T) string {
	t.Helper()
	loc, err := time.LoadLocation("America/Sao_Paulo")
	require.NoError(t, err)
	return time.Now().In(loc).Format("2006-01-02")
}

func startDriverJourney(t *testing.T, srvURL string) {
	t.Helper()
	jr := doJSON(t, http.MethodPost, srvURL+"/api/v1/drivers/me/journey", map[string]any{
		"operational_date": todaySaoPaulo(t),
		"started_at":       time.Now().UTC().Format(time.RFC3339Nano),
	})
	require.Equal(t, http.StatusCreated, jr.StatusCode, readBodyStr(t, jr))
	_ = jr.Body.Close()
}

func createDriverRouteExecution(t *testing.T, srvURL string, fx rexFixture) string {
	t.Helper()
	cr := doJSON(t, http.MethodPost, srvURL+"/api/v1/drivers/me/route-executions", map[string]any{
		"route_id":             fx.RouteID.String(),
		"direction":            "outbound",
		"effective_vehicle_id": fx.VehicleID.String(),
	})
	crBody := readBodyStr(t, cr)
	require.Equal(t, http.StatusCreated, cr.StatusCode, crBody)
	_ = cr.Body.Close()
	var created struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(crBody), &created))
	execID, ok := created.Data["id"].(string)
	require.True(t, ok)
	return execID
}

func newDriverServer(t *testing.T, pool *pgxpool.Pool, fx rexFixture) *httptest.Server {
	t.Helper()
	h := newRouteExecutionHandler(t, pool)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(fx.TenantID, fx.UserID, "driver"))
	r.Use(platformmw.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", h.DriverMeRoutes())
	return httptest.NewServer(r)
}

func newDriverAndAdminServer(t *testing.T, pool *pgxpool.Pool, fx rexFixture, officeRole string) *httptest.Server {
	t.Helper()
	if officeRole == "" {
		officeRole = "tenant_admin"
	}
	h := newRouteExecutionHandler(t, pool)
	r := chi.NewRouter()
	r.Route("/api/v1/drivers/me", func(sr chi.Router) {
		sr.Use(makeAuthMiddleware(fx.TenantID, fx.UserID, "driver"))
		sr.Use(platformmw.RequireTenantScope)
		sr.Mount("/", h.DriverMeRoutes())
	})
	r.Route("/api/v1/route-executions", func(sr chi.Router) {
		sr.Use(makeAuthMiddleware(fx.TenantID, fx.OfficeID, officeRole))
		sr.Use(platformmw.RequireTenantScope)
		sr.Mount("/", h.AdminRouteExecutionRoutes())
	})
	return httptest.NewServer(r)
}

func makeAuthMiddleware(tenantID, userID uuid.UUID, role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := platformmw.WithTenantID(r.Context(), tenantID)
			ctx = platformmw.WithUserID(ctx, userID)
			ctx = platformmw.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func doJSON(t *testing.T, method, url string, body any) *http.Response {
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
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func readBodyStr(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(b)
}

func newDriverServerForUser(t *testing.T, pool *pgxpool.Pool, fx rexFixture) *httptest.Server {
	t.Helper()
	h := newRouteExecutionHandler(t, pool)
	r := chi.NewRouter()
	r.Use(makeAuthMiddleware(fx.TenantID, fx.UserID, "driver"))
	r.Use(platformmw.RequireTenantScope)
	r.Mount("/api/v1/drivers/me", h.DriverMeRoutes())
	return httptest.NewServer(r)
}

func postDriverEvent(t *testing.T, srvURL, execID, eventType, clientEventID string, extra map[string]any) *http.Response {
	t.Helper()
	body := map[string]any{
		"client_event_id":    clientEventID,
		"device_occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
		"event_type":         eventType,
	}
	for k, v := range extra {
		body[k] = v
	}
	return doJSON(t, http.MethodPost, srvURL+"/api/v1/drivers/me/route-executions/"+execID+"/events", body)
}

func seedPassengerOnRoute(t *testing.T, pool *pgxpool.Pool, fx rexFixture) uuid.UUID {
	t.Helper()
	ppID := uuid.New()
	_, err := pool.Exec(t.Context(),
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'Parada fluxo',-23.5,-46.6)`,
		ppID, fx.TenantID, fx.RouteID,
	)
	require.NoError(t, err)
	uPax := testfixtures.SeedUser(t, pool, fx.TenantID)
	paxID := uuid.New()
	_, err = pool.Exec(t.Context(),
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'Fluxo Pax','Rua','City','SP','active')`,
		paxID, fx.TenantID, uPax, fx.ClientID, fx.RouteID, ppID,
	)
	require.NoError(t, err)
	return paxID
}
