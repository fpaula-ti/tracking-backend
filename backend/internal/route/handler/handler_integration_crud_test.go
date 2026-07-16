//go:build integration

package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListRoutes_ByClient(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "02111777000115", "active")
	vid := seedVehicle(t, pool, tenantID, "LST8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("ListMe", "RT-LST-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?client_id="+cid.String(), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	items, _ := env["data"].([]any)
	assert.NotEmpty(t, items)
}

func TestGetRoute_ByID(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "03111777000116", "active")
	vid := seedVehicle(t, pool, tenantID, "GET8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("GetMe", "RT-GET-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var created map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&created))
	cr.Body.Close()
	rid := created["data"].(map[string]any)["id"].(string)

	get := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes/"+rid, nil)
	defer get.Body.Close()
	require.Equal(t, http.StatusOK, get.StatusCode)
}

func TestApproveRouteProposal_HappyPath(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "04111777000117", "active")
	vid := seedVehicle(t, pool, tenantID, "APR8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id": cid.String(), "mode": "create", "passenger_ids": []string{pid.String()},
	})
	require.Equal(t, http.StatusCreated, gen.StatusCode)
	gen.Body.Close()

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?client_id="+cid.String(), nil)
	var listEnv map[string]any
	require.NoError(t, json.NewDecoder(list.Body).Decode(&listEnv))
	list.Body.Close()
	var rid string
	for _, it := range listEnv["data"].([]any) {
		m := it.(map[string]any)
		if m["approval_status"] == "awaiting_approval" {
			rid = m["id"].(string)
			break
		}
	}
	require.NotEmpty(t, rid)

	ap := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/approve-proposal", nil)
	defer ap.Body.Close()
	require.Equal(t, http.StatusOK, ap.StatusCode)
}

func TestReplaceRoute_HappyPath(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "07111777000120", "active")
	vid := seedVehicle(t, pool, tenantID, "PUT8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Orig", "RT-PUT-OK", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)

	put := doJSON(t, http.MethodPut, baseURL+"/api/v1/routes/"+rid, newRouteJSON("Updated", "RT-PUT-OK2", cid.String(), vid.String(), did.String(), "09:00"))
	defer put.Body.Close()
	require.Equal(t, http.StatusOK, put.StatusCode)
}

func TestPatchRoute_UpdateName(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "10111777000123", "active")
	vid := seedVehicle(t, pool, tenantID, "PCH8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Orig", "RT-PCH-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)

	patch := doJSON(t, http.MethodPatch, baseURL+"/api/v1/routes/"+rid, map[string]any{"name": "Renamed"})
	defer patch.Body.Close()
	require.Equal(t, http.StatusOK, patch.StatusCode)
}

func TestBulkApproveRouteProposals(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "11111777000124", "active")
	vid := seedVehicle(t, pool, tenantID, "BKA8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id": cid.String(), "mode": "create", "passenger_ids": []string{pid.String()},
	})
	require.Equal(t, http.StatusCreated, gen.StatusCode)
	gen.Body.Close()

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?client_id="+cid.String()+"&approval_status=awaiting_approval", nil)
	var listEnv map[string]any
	require.NoError(t, json.NewDecoder(list.Body).Decode(&listEnv))
	list.Body.Close()
	var rid string
	for _, it := range listEnv["data"].([]any) {
		m := it.(map[string]any)
		if m["approval_status"] == "awaiting_approval" {
			rid = m["id"].(string)
			break
		}
	}
	require.NotEmpty(t, rid)

	bulk := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/bulk-approve-proposals", map[string]any{
		"route_ids": []string{rid},
	})
	defer bulk.Body.Close()
	require.Equal(t, http.StatusOK, bulk.StatusCode)

	closed := doJSON(t, http.MethodGet, baseURL+"/api/v1/route-generation-executions?status=closed", nil)
	defer closed.Body.Close()
	require.Equal(t, http.StatusOK, closed.StatusCode)
}

func TestListRoutes_WithOperationalFilter(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "12111777000125", "active")
	vid := seedVehicle(t, pool, tenantID, "LST8K02", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Filt", "RT-FLT-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?operational_status=inactive&vehicle_id="+vid.String(), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestListRoutes_WithSearchQuery(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "13111777000126", "active")
	vid := seedVehicle(t, pool, tenantID, "SRH8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Searchable", "RT-SRH-UNIQ", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?q=SRH-UNIQ", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestReplaceRoute_DuplicateCode(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "14111777000127", "active")
	vid := seedVehicle(t, pool, tenantID, "DUP8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr1 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R1", "RT-DUP-A", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr1.StatusCode)
	cr1.Body.Close()
	cr2 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R2", "RT-DUP-B", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr2.StatusCode)
	var cr2Env map[string]any
	require.NoError(t, json.NewDecoder(cr2.Body).Decode(&cr2Env))
	cr2.Body.Close()
	rid2 := cr2Env["data"].(map[string]any)["id"].(string)

	put := doJSON(t, http.MethodPut, baseURL+"/api/v1/routes/"+rid2, newRouteJSON("R2", "RT-DUP-A", cid.String(), vid.String(), did.String(), "08:00"))
	defer put.Body.Close()
	require.Equal(t, http.StatusConflict, put.StatusCode)
}

func TestReplaceRoute_InvalidDeadline(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "15111777000128", "active")
	vid := seedVehicle(t, pool, tenantID, "INV8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R", "RT-INV-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)

	put := doJSON(t, http.MethodPut, baseURL+"/api/v1/routes/"+rid, newRouteJSON("R", "RT-INV-1", cid.String(), vid.String(), did.String(), "99:99"))
	defer put.Body.Close()
	require.Equal(t, http.StatusInternalServerError, put.StatusCode)
}

func TestGetRoute_NotFound(t *testing.T) {
	baseURL, _, _, _, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes/"+uuid.New().String(), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestListRoutes_WithDriverFilter(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "16111777000129", "active")
	vid := seedVehicle(t, pool, tenantID, "DRV8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("DrvF", "RT-DRV-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?driver_id="+did.String(), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestListRouteGenerationExecutions_AfterGenerate(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "08111777000121", "active")
	vid := seedVehicle(t, pool, tenantID, "EXC8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id": cid.String(), "mode": "create", "passenger_ids": []string{pid.String()},
	})
	require.Equal(t, http.StatusCreated, gen.StatusCode)
	var genEnv map[string]any
	require.NoError(t, json.NewDecoder(gen.Body).Decode(&genEnv))
	gen.Body.Close()
	execID := genEnv["data"].(map[string]any)["id"].(string)

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/route-generation-executions?status=pending", nil)
	defer list.Body.Close()
	require.Equal(t, http.StatusOK, list.StatusCode)

	get := doJSON(t, http.MethodGet, baseURL+"/api/v1/route-generation-executions/"+execID, nil)
	defer get.Body.Close()
	require.Equal(t, http.StatusOK, get.StatusCode)

	notFound := doJSON(t, http.MethodGet, baseURL+"/api/v1/route-generation-executions/"+uuid.New().String(), nil)
	defer notFound.Body.Close()
	require.Equal(t, http.StatusNotFound, notFound.StatusCode)
}

func TestBulkRejectRouteProposals(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "09111777000122", "active")
	vid := seedVehicle(t, pool, tenantID, "BLK8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	seedTemplateRoute(t, pool, tenantID, baseURL, cid.String(), vid.String(), did.String())

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", map[string]any{
		"client_id": cid.String(), "mode": "create", "passenger_ids": []string{pid.String()},
	})
	require.Equal(t, http.StatusCreated, gen.StatusCode)
	gen.Body.Close()

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?client_id="+cid.String()+"&approval_status=awaiting_approval", nil)
	var listEnv map[string]any
	require.NoError(t, json.NewDecoder(list.Body).Decode(&listEnv))
	list.Body.Close()
	var rid string
	for _, it := range listEnv["data"].([]any) {
		m := it.(map[string]any)
		if m["approval_status"] == "awaiting_approval" {
			rid = m["id"].(string)
			break
		}
	}
	require.NotEmpty(t, rid)

	bulk := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/bulk-reject-proposals", map[string]any{
		"route_ids": []string{rid},
	})
	defer bulk.Body.Close()
	require.Equal(t, http.StatusOK, bulk.StatusCode)
}

func TestAssignPassengers_ToRoute(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "05111777000118", "active")
	vid := seedVehicle(t, pool, tenantID, "ASN8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Target", "RT-ASN-1", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)
	pid := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/assign-passengers", map[string]any{
		"passenger_ids": []string{pid.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var assigned *uuid.UUID
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT route_id FROM passengers WHERE id = $1`, pid).Scan(&assigned))
	require.NotNil(t, assigned)
}

func TestAssignPassengers_CapacityExceeded(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	cid := seedClient(t, pool, tenantID, "06111777000119", "active")
	vid := seedVehicle(t, pool, tenantID, "ASN8K02", 1, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Small", "RT-ASN-2", cid.String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)
	p1 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.55, -46.63)
	p2 := seedMotorPassengerAt(t, pool, tenantID, cid, -23.56, -46.64)

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/assign-passengers", map[string]any{
		"passenger_ids": []string{p1.String(), p2.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CAPACITY_EXCEEDED", code)
}
