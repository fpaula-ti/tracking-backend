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

func seedMotorPassengerNoGeocode(t *testing.T, pool *pgxpool.Pool, tenantID, clientID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	uid := seedUser(t, pool, tenantID)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO passengers (
			id, tenant_id, user_id, client_id, name, residential_street, residential_city, residential_state,
			status
		) VALUES ($1,$2,$3,$4,'No Geo Pax','Rua B','São Paulo','SP','active')`,
		id, tenantID, uid, clientID)
	require.NoError(t, err)
	return id
}

func seedMotorPassengerAt(t *testing.T, pool *pgxpool.Pool, tenantID, clientID uuid.UUID, lat, lng float64) uuid.UUID {
	t.Helper()
	id := uuid.New()
	uid := seedUser(t, pool, tenantID)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO passengers (
			id, tenant_id, user_id, client_id, name, residential_street, residential_city, residential_state,
			residential_lat, residential_lng, geocode_quality, status
		) VALUES ($1,$2,$3,$4,'Motor Pax','Rua A','São Paulo','SP',$5,$6,'ok','active')`,
		id, tenantID, uid, clientID, lat, lng)
	require.NoError(t, err)
	return id
}

func seedClosedContract(t *testing.T, pool *pgxpool.Pool, tenantID, clientID, userID uuid.UUID, routeCount int) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO revenue_contracts (
			id, tenant_id, client_id, code, modality, currency, effective_from, created_by, contracted_route_count
		) VALUES ($1,$2,$3,$4,'closed_contract','BRL',CURRENT_DATE,$5,$6)`,
		uuid.New(), tenantID, clientID, fmt.Sprintf("CC-%s", clientID.String()[:8]), userID, routeCount)
	require.NoError(t, err)
}

func seedTemplateRoute(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, baseURL, cid, vid, did string) {
	t.Helper()
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Tpl", "RT-TPL-"+cid[:8], cid, vid, did, "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()
}

func TestRouteGeneration_NoGeocodedPassengers(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "93111777000106", "active")
	pid := seedMotorPassengerNoGeocode(t, pool, tenantID, cid)
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": []string{pid.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "NO_GEOCODED_PASSENGERS", code)
}

func TestRouteGeneration_RoutingUnavailable(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager", osrmUnavailable: true})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "94111777000107", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K03", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid1 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	pid2 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.56, -46.64)
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": []string{pid1.String(), pid2.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "ROUTING_UNAVAILABLE", code)
}

func TestRouteGeneration_Create_130Passengers_ThreeRoutes(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "95111777000108", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K04", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())

	var ids []string
	for i := 0; i < 130; i++ {
		lat := -23.55 + float64(i)*0.001
		ids = append(ids, seedMotorPassengerAt(t, pool, tenantID, cid, lat, -46.63).String())
	}
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": ids,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT COUNT(*)::int FROM routes WHERE tenant_id = $1 AND client_id = $2 AND status <> 'archived'`,
		tenantID, cid).Scan(&n))
	assert.Equal(t, 4, n) // 1 template + 3 generated
}

func TestRouteGeneration_Create_ClosedContract_TenRoutes(t *testing.T) {
	baseURL, tenantID, userID, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "96111777000109", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K05", 44, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	seedClosedContract(t, pool, tenantID, cid, userID, 10)
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())

	var ids []string
	for i := 0; i < 300; i++ {
		lat := -23.55 + float64(i%50)*0.001
		lng := -46.63 + float64(i/50)*0.001
		ids = append(ids, seedMotorPassengerAt(t, pool, tenantID, cid, lat, lng).String())
	}
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": ids,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT COUNT(*)::int FROM routes WHERE tenant_id = $1 AND client_id = $2 AND status <> 'archived'`,
		tenantID, cid).Scan(&n))
	// 1 template route + 7 generated (contracted 10 minus 1 existing template slot).
	assert.Equal(t, 8, n)
}

func TestRouteGeneration_Create_FactoryLast(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "97111777000110", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K06", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid1 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	pid2 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.56, -46.64)
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": []string{pid1.String(), pid2.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?client_id="+cid.String(), nil)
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
	cid := seedClient(t, pool, tenantID, "98111777000111", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K07", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid1 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	pid2 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.56, -46.64)

	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Slot", "RT-SLOT-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "redistribute",
		"passenger_ids": []string{pid1.String()},
	})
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
	cid := seedClient(t, pool, tenantID, "99111777000112", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K08", 1, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")

	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Full", "RT-FULL-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	routeID := crEnv["data"].(map[string]any)["id"].(string)

	occ := seedMotorPassengerAt(t, pool, tenantID, cid, -23.54, -46.62)
	_, err := pool.Exec(context.Background(), `UPDATE passengers SET route_id = $1 WHERE id = $2`, routeID, occ)
	require.NoError(t, err)

	pid1 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	pid2 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.56, -46.64)

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "redistribute",
		"passenger_ids": []string{pid1.String(), pid2.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CAPACITY_EXCEEDED_CLOSED_CONTRACT", code)
}

func TestRouteGeneration_Create_DoesNotUseExistingRoutes(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "00111777000113", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K09", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	existing := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Existing", "RT-EX-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, existing.StatusCode)
	var exEnv map[string]any
	require.NoError(t, json.NewDecoder(existing.Body).Decode(&exEnv))
	existing.Body.Close()
	existingID := exEnv["data"].(map[string]any)["id"].(string)

	pid := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "create",
		"passenger_ids": []string{pid.String()},
	})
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
	cid := seedClient(t, pool, tenantID, "01111777000114", "active")
	vid := seedVehicle(t, pool, tenantID, "MOT8K10", 10, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())

	for i := 0; i < 10; i++ {
		cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON(
			fmt.Sprintf("R%d", i), fmt.Sprintf("RT-RD-%d", i), cid.String(), vid.String(), did.String(), "08:00"))
		require.Equal(t, http.StatusCreated, cr.StatusCode)
		cr.Body.Close()
	}

	var ids []string
	for i := 0; i < 50; i++ {
		lat := -23.55 + float64(i%10)*0.001
		ids = append(ids, seedMotorPassengerAt(t, pool, tenantID, cid, lat, -46.63).String())
	}
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id":     cid.String(),
		"mode":          "redistribute",
		"passenger_ids": ids,
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var assigned int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT COUNT(*)::int FROM passengers WHERE tenant_id = $1 AND client_id = $2 AND route_id IS NOT NULL`,
		tenantID, cid).Scan(&assigned))
	assert.Equal(t, 50, assigned)
}
