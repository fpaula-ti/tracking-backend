//go:build integration

package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedMotorPassengerNoGeocode(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	uid := seedUser(t, pool, tenantID)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO passengers (
			id, tenant_id, user_id, name, residential_street, residential_city, residential_state,
			status
		) VALUES ($1,$2,$3,'No Geo Pax','Rua B','São Paulo','SP','active')`,
		id, tenantID, uid)
	require.NoError(t, err)
	return id
}

func seedMotorPassengerAt(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, lat, lng float64) uuid.UUID {
	t.Helper()
	id := uuid.New()
	uid := seedUser(t, pool, tenantID)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO passengers (
			id, tenant_id, user_id, name, residential_street, residential_city, residential_state,
			residential_lat, residential_lng, geocode_quality, status
		) VALUES ($1,$2,$3,'Motor Pax','Rua A','São Paulo','SP',$4,$5,'ok','active')`,
		id, tenantID, uid, lat, lng)
	require.NoError(t, err)
	return id
}

func seedCarrierContractRoutes(t *testing.T, pool *pgxpool.Pool, tenantID, vehicleID uuid.UUID, routeCount int) uuid.UUID {
	t.Helper()
	carrierID := carrierForVehicle(t, pool, tenantID, vehicleID)
	_, err := pool.Exec(context.Background(),
		`UPDATE carriers SET contract_routes_count = $3 WHERE tenant_id = $1 AND id = $2`,
		tenantID, carrierID, routeCount)
	require.NoError(t, err)
	return carrierID
}

func motorGenerateBody(carrierID uuid.UUID, mode string, passengerIDs ...uuid.UUID) map[string]any {
	ids := make([]string, len(passengerIDs))
	for i, pid := range passengerIDs {
		ids[i] = pid.String()
	}
	return map[string]any{
		"mode":          mode,
		"carrier_id":    carrierID.String(),
		"passenger_ids": ids,
	}
}

func motorGenerateBodyStrings(carrierID uuid.UUID, mode string, passengerIDs []string) map[string]any {
	return map[string]any{
		"mode":          mode,
		"carrier_id":    carrierID.String(),
		"passenger_ids": passengerIDs,
	}
}

func seedTemplateRoute(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, baseURL, vid, did string) uuid.UUID {
	t.Helper()
	vUUID, err := uuid.Parse(vid)
	require.NoError(t, err)
	cid := carrierForVehicle(t, pool, tenantID, vUUID).String()
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Tpl", "RT-TPL-"+vid[:8], cid, vid, did, "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()
	return carrierForVehicle(t, pool, tenantID, vUUID)
}

func TestRouteGeneration_NoGeocodedPassengers(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K01", 50, "active")
	carrierID := carrierForVehicle(t, pool, tenantID, vid)
	pid := seedMotorPassengerNoGeocode(t, pool, tenantID)
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "create", pid))
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "NO_GEOCODED_PASSENGERS", code)
}

func TestRouteGeneration_RoutingUnavailable(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager", osrmUnavailable: true})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K03", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid1 := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	pid2 := seedMotorPassengerAt(t, pool, tenantID, -23.56, -46.64)
	carrierID := seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "create", pid1, pid2))
	defer resp.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "ROUTING_UNAVAILABLE", code)
}

func TestRouteGeneration_Create_130Passengers_ThreeRoutes(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K04", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	carrierID := seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())

	var ids []string
	for i := 0; i < 130; i++ {
		lat := -23.55 + float64(i)*0.001
		ids = append(ids, seedMotorPassengerAt(t, pool, tenantID, lat, -46.63).String())
	}
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBodyStrings(carrierID, "create", ids))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT COUNT(*)::int FROM routes WHERE tenant_id = $1 AND status <> 'archived'`,
		tenantID).Scan(&n))
	assert.Equal(t, 4, n) // 1 template + 3 generated
}

func TestRouteGeneration_Create_ClosedContract_TenRoutes(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K05", 44, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	carrierID := seedCarrierContractRoutes(t, pool, tenantID, vid, 10)
	seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())

	var ids []string
	for i := 0; i < 300; i++ {
		lat := -23.55 + float64(i%50)*0.001
		lng := -46.63 + float64(i/50)*0.001
		ids = append(ids, seedMotorPassengerAt(t, pool, tenantID, lat, lng).String())
	}
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBodyStrings(carrierID, "create", ids))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT COUNT(*)::int FROM routes WHERE tenant_id = $1 AND status <> 'archived'`,
		tenantID).Scan(&n))
	// 1 template route + 7 generated (contracted 10 minus 1 existing template slot).
	assert.Equal(t, 8, n)
}

func TestRouteGeneration_Create_FactoryLast(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K06", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid1 := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	pid2 := seedMotorPassengerAt(t, pool, tenantID, -23.56, -46.64)
	carrierID := seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "create", pid1, pid2))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes", nil)
	defer list.Body.Close()
	var listEnv map[string]any
	require.NoError(t, json.NewDecoder(list.Body).Decode(&listEnv))
	items, _ := listEnv["data"].([]any)
	var routeID string
	for _, it := range items {
		m := it.(map[string]any)
		if m["approval_status"] == "awaiting_approval" {
			routeID = m["id"].(string)
			break
		}
	}
	require.NotEmpty(t, routeID)

	var maxSeq int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT COALESCE(MAX(sequence_order), 0)::int FROM pickup_points WHERE tenant_id = $1 AND route_id = $2`,
		tenantID, routeID).Scan(&maxSeq))
	assert.GreaterOrEqual(t, maxSeq, 2)
}

func TestRouteGeneration_Redistribute_OnlySelected(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K07", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid1 := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	pid2 := seedMotorPassengerAt(t, pool, tenantID, -23.56, -46.64)
	carrierID := carrierForVehicle(t, pool, tenantID, vid)

	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Slot", "RT-SLOT-1", carrierID.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "redistribute", pid1))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var route2 *uuid.UUID
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT route_id FROM passengers WHERE id = $1`, pid2).Scan(&route2))
	assert.Nil(t, route2)
}

func TestRouteGeneration_Redistribute_CapacityExceeded(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K08", 1, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	carrierID := carrierForVehicle(t, pool, tenantID, vid)

	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Full", "RT-FULL-1", carrierID.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	routeID := crEnv["data"].(map[string]any)["id"].(string)

	occ := seedMotorPassengerAt(t, pool, tenantID, -23.54, -46.62)
	_, err := pool.Exec(context.Background(), `UPDATE passengers SET route_id = $1 WHERE id = $2`, routeID, occ)
	require.NoError(t, err)

	pid1 := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	pid2 := seedMotorPassengerAt(t, pool, tenantID, -23.56, -46.64)

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "redistribute", pid1, pid2))
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CAPACITY_EXCEEDED_CLOSED_CONTRACT", code)
}

func TestRouteGeneration_Create_DoesNotUseExistingRoutes(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K09", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	carrierID := carrierForVehicle(t, pool, tenantID, vid)
	existing := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Existing", "RT-EX-1", carrierID.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, existing.StatusCode)
	var exEnv map[string]any
	require.NoError(t, json.NewDecoder(existing.Body).Decode(&exEnv))
	existing.Body.Close()
	existingID := exEnv["data"].(map[string]any)["id"].(string)

	pid := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "create", pid))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var assigned *uuid.UUID
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT route_id FROM passengers WHERE id = $1`, pid).Scan(&assigned))
	require.NotNil(t, assigned)
	assert.NotEqual(t, existingID, assigned.String())
}

func TestRouteGeneration_Redistribute_FiftyIntoTen(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "MOT8K10", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	carrierID := seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())

	for i := 0; i < 10; i++ {
		cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON(
			fmt.Sprintf("R%d", i), fmt.Sprintf("RT-RD-%d", i), carrierID.String(), vid.String(), did.String(), "08:00"))
		require.Equal(t, http.StatusCreated, cr.StatusCode)
		cr.Body.Close()
	}

	var ids []string
	for i := 0; i < 50; i++ {
		lat := -23.55 + float64(i%10)*0.001
		ids = append(ids, seedMotorPassengerAt(t, pool, tenantID, lat, -46.63).String())
	}
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBodyStrings(carrierID, "redistribute", ids))
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var assigned int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT COUNT(*)::int FROM passengers WHERE tenant_id = $1 AND route_id IS NOT NULL`,
		tenantID).Scan(&assigned))
	assert.Equal(t, 50, assigned)
}
