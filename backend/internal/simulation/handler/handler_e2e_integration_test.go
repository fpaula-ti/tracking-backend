//go:build integration

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	identityinfra "github.com/FlavioVilaca/tracking/internal/identity/infrastructure"
	notifinfra "github.com/FlavioVilaca/tracking/internal/platform/notification/infrastructure"
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
	simapp "github.com/FlavioVilaca/tracking/internal/simulation/application"
	simhandler "github.com/FlavioVilaca/tracking/internal/simulation/handler"
	siminfra "github.com/FlavioVilaca/tracking/internal/simulation/infrastructure"
)

type simulationTestServer struct {
	URL      string
	TenantID uuid.UUID
	UserID   uuid.UUID
	close    func()
}

func assignRole(t *testing.T, pool *pgxpool.Pool, userID, tenantID uuid.UUID, roleName string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO user_roles (user_id, role_id, tenant_id)
		SELECT $1, r.id, $2 FROM roles r WHERE r.name = $3
		ON CONFLICT (user_id, role_id, tenant_id) DO NOTHING
	`, userID, tenantID, roleName)
	require.NoError(t, err)
}

func mountSimulationServer(t *testing.T, pool *pgxpool.Pool, tenantID, userID uuid.UUID, role string) simulationTestServer {
	t.Helper()
	ctx := context.Background()
	permCache := identityinfra.NewInMemoryPermissionCache(pool)
	require.NoError(t, permCache.Load(ctx))

	repo := siminfra.NewSimulationRepository(pool)
	routeReader := siminfra.NewRouteReader(pool)
	passengerReader := siminfra.NewPassengerReader(pool)
	vehicleReader := siminfra.NewVehicleReader(pool)
	baselineReader := siminfra.NewFinancialBaselineReader(pool)
	staleDetector := siminfra.NewStaleDataDetector(pool)
	storage := siminfra.NewMemoryObjectStorage()
	pdfRenderer := siminfra.NewProposalPDFRenderer()
	generateUC := simapp.NewGenerateSimulationUseCase(repo, routeReader, passengerReader, baselineReader, nil)
	runner := simapp.NewInProcessGenerationRunner(generateUC)
	jobs := siminfra.NewJobPublisherAdapter(runner)
	createUC := simapp.NewCreateSimulationUseCase(repo, routeReader, passengerReader, vehicleReader, jobs, nil)
	push := siminfra.NewPushDispatcherAdapter(pool, notifinfra.NoOpPushDispatcher{})
	h := simhandler.New(
		createUC,
		simapp.NewGetSimulationUseCase(repo, staleDetector),
		simapp.NewListSimulationsUseCase(repo),
		simapp.NewPatchSimulationUseCase(repo, nil),
		simapp.NewGenerateProposalPDFUseCase(repo, pdfRenderer, storage),
		simapp.NewImplementDueSimulationsUseCase(repo, siminfra.ProductionApplierStub{}, push, nil),
		permCache,
	)

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := middleware.WithTenantID(r.Context(), tenantID)
			ctx = middleware.WithUserID(ctx, userID)
			ctx = middleware.WithUserRole(ctx, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	r.Use(middleware.RequireTenantScope)
	r.Mount("/api/v1/simulations", h.Routes())
	r.Mount("/api/v1/internal/simulations", h.InternalRoutes())
	srv := httptest.NewServer(r)
	return simulationTestServer{URL: srv.URL, TenantID: tenantID, UserID: userID, close: srv.Close}
}

func seedSimulationFixture(t *testing.T, pool *pgxpool.Pool) (tenantID, clientID, routeID uuid.UUID) {
	t.Helper()
	tenantID = testfixtures.SeedTenant(t, pool, "SimE2E", testfixtures.FreshTenantCNPJ())
	clientID = testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	vehicleID := testfixtures.SeedVehicle(t, pool, tenantID, testfixtures.FreshPlate("SIM"), 20, "active")
	driverID := testfixtures.SeedDriver(t, pool, tenantID, userID, "active")
	routeID = testfixtures.SeedPublishedRoute(t, pool, tenantID, clientID, vehicleID, driverID)
	return tenantID, clientID, routeID
}

func postSimulation(t *testing.T, srv simulationTestServer, clientID, routeID uuid.UUID) string {
	t.Helper()
	body := map[string]any{
		"data": map[string]any{
			"type": "route_simulation",
			"attributes": map[string]any{
				"client_id":        clientID.String(),
				"name":             "Sim teste",
				"simulation_type":  "merge",
				"input_route_ids":  []string{routeID.String()},
				"parameters":       map[string]any{"max_routes": 1},
			},
		},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/simulations", bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusAccepted, resp.StatusCode)
	var parsed map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&parsed))
	data := parsed["data"].(map[string]any)
	attrs := data["attributes"].(map[string]any)
	return attrs["id"].(string)
}

func patchSimulationStatus(t *testing.T, srv simulationTestServer, simID, status string, extra map[string]any) *http.Response {
	t.Helper()
	attrs := map[string]any{"status": status}
	for k, v := range extra {
		attrs[k] = v
	}
	body := map[string]any{
		"data": map[string]any{
			"type":       "route_simulation",
			"attributes": attrs,
		},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/api/v1/simulations/%s", srv.URL, simID), bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func waitSimulationGenerated(t *testing.T, pool *pgxpool.Pool, simID string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var resultCount int
		err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM route_simulation_results WHERE simulation_id = $1`, simID).Scan(&resultCount)
		require.NoError(t, err)
		if resultCount > 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("simulation result was not persisted in time")
}

func TestE2E_CreateSimulation_returns202(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, clientID, routeID := seedSimulationFixture(t, pool)
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	srv := mountSimulationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	simID := postSimulation(t, srv, clientID, routeID)
	require.NotEmpty(t, simID)

	var status string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT status FROM route_simulations WHERE id = $1`, simID).Scan(&status))
	require.Equal(t, "generated", status)

	var snapCount int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT count(*) FROM route_simulation_input_snapshots WHERE simulation_id = $1`, simID).Scan(&snapCount))
	require.Greater(t, snapCount, 0)
}

func TestE2E_CreateSimulation_crossClientRoute422(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, _, routeID := seedSimulationFixture(t, pool)
	otherClient := testfixtures.SeedClient(t, pool, tenantID, testfixtures.FreshClientCNPJ())
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	srv := mountSimulationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	body := map[string]any{
		"data": map[string]any{
			"type": "route_simulation",
			"attributes": map[string]any{
				"client_id":       otherClient.String(),
				"name":            "bad scope",
				"simulation_type": "merge",
				"input_route_ids": []string{routeID.String()},
			},
		},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/simulations", bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestE2E_PatchSimulation_invalidTransition409(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, clientID, routeID := seedSimulationFixture(t, pool)
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	srv := mountSimulationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	simID := postSimulation(t, srv, clientID, routeID)
	time.Sleep(300 * time.Millisecond)

	body := map[string]any{
		"data": map[string]any{
			"type": "route_simulation",
			"attributes": map[string]any{
				"status": "approved",
			},
		},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPatch, fmt.Sprintf("%s/api/v1/simulations/%s", srv.URL, simID), bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestE2E_GetSimulation_tenantIsolation404(t *testing.T) {
	pool := requireSharedPool(t)
	tenantA, clientID, routeID := seedSimulationFixture(t, pool)
	userA := testfixtures.SeedUser(t, pool, tenantA)
	assignRole(t, pool, userA, tenantA, "route_manager")
	srvA := mountSimulationServer(t, pool, tenantA, userA, "route_manager")
	simID := postSimulation(t, srvA, clientID, routeID)
	srvA.close()

	tenantB := testfixtures.SeedTenant(t, pool, "SimOther", testfixtures.FreshTenantCNPJ())
	userB := testfixtures.SeedUser(t, pool, tenantB)
	assignRole(t, pool, userB, tenantB, "route_manager")
	srvB := mountSimulationServer(t, pool, tenantB, userB, "route_manager")
	defer srvB.close()

	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/simulations/%s", srvB.URL, simID), nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	_, _ = io.ReadAll(resp.Body)
}

func TestE2E_ListGetPatchPDFAndImplement(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, clientID, routeID := seedSimulationFixture(t, pool)
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	srv := mountSimulationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	simID := postSimulation(t, srv, clientID, routeID)
	waitSimulationGenerated(t, pool, simID)

	getReq, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/simulations/%s", srv.URL, simID), nil)
	require.NoError(t, err)
	getResp, err := http.DefaultClient.Do(getReq)
	require.NoError(t, err)
	defer getResp.Body.Close()
	require.Equal(t, http.StatusOK, getResp.StatusCode)
	var detail map[string]any
	require.NoError(t, json.NewDecoder(getResp.Body).Decode(&detail))
	detailAttrs := detail["data"].(map[string]any)["attributes"].(map[string]any)
	require.Equal(t, "generated", detailAttrs["status"])
	require.NotNil(t, detailAttrs["result"])

	listURL := fmt.Sprintf("%s/api/v1/simulations?status=generated&client_id=%s&page=1&per_page=10", srv.URL, clientID)
	listResp, err := http.Get(listURL)
	require.NoError(t, err)
	defer listResp.Body.Close()
	require.Equal(t, http.StatusOK, listResp.StatusCode)

	resp := patchSimulationStatus(t, srv, simID, "proposed", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	pdfReq, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/v1/simulations/%s/pdf", srv.URL, simID), nil)
	require.NoError(t, err)
	pdfResp, err := http.DefaultClient.Do(pdfReq)
	require.NoError(t, err)
	defer pdfResp.Body.Close()
	require.Equal(t, http.StatusOK, pdfResp.StatusCode)

	resp = patchSimulationStatus(t, srv, simID, "pending_factory_approval", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	resp = patchSimulationStatus(t, srv, simID, "approved", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	resp = patchSimulationStatus(t, srv, simID, "scheduled", map[string]any{
		"scheduled_implement_on": yesterday,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	runReq, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/internal/simulations/run-implementation", nil)
	require.NoError(t, err)
	runResp, err := http.DefaultClient.Do(runReq)
	require.NoError(t, err)
	defer runResp.Body.Close()
	require.Equal(t, http.StatusOK, runResp.StatusCode)

	var finalStatus string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT status FROM route_simulations WHERE id = $1`, simID).Scan(&finalStatus))
	require.Equal(t, "implemented", finalStatus)
}

func TestE2E_ListSimulations_invalidClient400(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, _, _ := seedSimulationFixture(t, pool)
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	srv := mountSimulationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	resp, err := http.Get(srv.URL + "/api/v1/simulations?client_id=not-a-uuid")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestE2E_PatchSimulation_implementedStatus409(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, clientID, routeID := seedSimulationFixture(t, pool)
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	srv := mountSimulationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	simID := postSimulation(t, srv, clientID, routeID)
	waitSimulationGenerated(t, pool, simID)

	resp := patchSimulationStatus(t, srv, simID, "implemented", nil)
	require.Equal(t, http.StatusConflict, resp.StatusCode)
	resp.Body.Close()
}

func TestE2E_GetSimulation_invalidID400(t *testing.T) {
	pool := requireSharedPool(t)
	tenantID, _, _ := seedSimulationFixture(t, pool)
	userID := testfixtures.SeedUser(t, pool, tenantID)
	assignRole(t, pool, userID, tenantID, "route_manager")
	srv := mountSimulationServer(t, pool, tenantID, userID, "route_manager")
	defer srv.close()

	resp, err := http.Get(srv.URL + "/api/v1/simulations/not-a-uuid")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
}
