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
	vid := seedVehicle(t, pool, tenantID, "LST8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("ListMe", "RT-LST-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes", nil)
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
	vid := seedVehicle(t, pool, tenantID, "GET8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("GetMe", "RT-GET-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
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
	vid := seedVehicle(t, pool, tenantID, "APR8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	carrierID := seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "create", pid))
	require.Equal(t, http.StatusCreated, gen.StatusCode)
	gen.Body.Close()

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes", nil)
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
	vid := seedVehicle(t, pool, tenantID, "PUT8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Orig", "RT-PUT-OK", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)

	put := doJSON(t, http.MethodPut, baseURL+"/api/v1/routes/"+rid, newRouteJSON("Updated", "RT-PUT-OK2", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "09:00"))
	defer put.Body.Close()
	require.Equal(t, http.StatusOK, put.StatusCode)
}

func TestPatchRoute_UpdateName(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "PCH8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Orig", "RT-PCH-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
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
	vid := seedVehicle(t, pool, tenantID, "BKA8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	carrierID := seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "create", pid))
	require.Equal(t, http.StatusCreated, gen.StatusCode)
	gen.Body.Close()

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?approval_status=awaiting_approval", nil)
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
	vid := seedVehicle(t, pool, tenantID, "LST8K02", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Filt", "RT-FLT-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?operational_status=inactive&vehicle_id="+vid.String(), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestListRoutes_WithSearchQuery(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "SRH8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Searchable", "RT-SRH-UNIQ", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?q=SRH-UNIQ", nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestReplaceRoute_DuplicateCode(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "DUP8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr1 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R1", "RT-DUP-A", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr1.StatusCode)
	cr1.Body.Close()
	cr2 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R2", "RT-DUP-B", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr2.StatusCode)
	var cr2Env map[string]any
	require.NoError(t, json.NewDecoder(cr2.Body).Decode(&cr2Env))
	cr2.Body.Close()
	rid2 := cr2Env["data"].(map[string]any)["id"].(string)

	put := doJSON(t, http.MethodPut, baseURL+"/api/v1/routes/"+rid2, newRouteJSON("R2", "RT-DUP-A", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	defer put.Body.Close()
	require.Equal(t, http.StatusConflict, put.StatusCode)
}

func TestReplaceRoute_InvalidDeadline(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "INV8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("R", "RT-INV-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)

	put := doJSON(t, http.MethodPut, baseURL+"/api/v1/routes/"+rid, newRouteJSON("R", "RT-INV-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "99:99"))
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
	vid := seedVehicle(t, pool, tenantID, "DRV8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("DrvF", "RT-DRV-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	cr.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?driver_id="+did.String(), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestListRouteGenerationExecutions_AfterGenerate(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "route_manager"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "EXC8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	carrierID := seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "create", pid))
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
	vid := seedVehicle(t, pool, tenantID, "BLK8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	pid := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	carrierID := seedTemplateRoute(t, pool, tenantID, baseURL, vid.String(), did.String())

	gen := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/generate", motorGenerateBody(carrierID, "create", pid))
	require.Equal(t, http.StatusCreated, gen.StatusCode)
	gen.Body.Close()

	list := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?approval_status=awaiting_approval", nil)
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
	vid := seedVehicle(t, pool, tenantID, "ASN8K01", 50, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Target", "RT-ASN-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)
	pid := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)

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
	vid := seedVehicle(t, pool, tenantID, "ASN8K02", 1, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Small", "RT-ASN-2", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)
	p1 := seedMotorPassengerAt(t, pool, tenantID, -23.55, -46.63)
	p2 := seedMotorPassengerAt(t, pool, tenantID, -23.56, -46.64)

	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes/"+rid+"/assign-passengers", map[string]any{
		"passenger_ids": []string{p1.String(), p2.String()},
	})
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CAPACITY_EXCEEDED", code)
}

func TestCreateRoute_WithUnitCost(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "CST8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	body := newRouteJSON("Cost Route", "RT-CST-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00")
	body["unit_cost"] = 125.50
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)
	assert.Equal(t, 125.50, crEnv["data"].(map[string]any)["unit_cost"])

	get := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes/"+rid, nil)
	defer get.Body.Close()
	require.Equal(t, http.StatusOK, get.StatusCode)
	var g map[string]any
	require.NoError(t, json.NewDecoder(get.Body).Decode(&g))
	assert.Equal(t, 125.50, g["data"].(map[string]any)["unit_cost"])
}

func TestListRoutes_ByCarrierFilter(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	v1 := seedVehicle(t, pool, tenantID, "CRR8K01", 40, "active")
	v2 := seedVehicle(t, pool, tenantID, "CRR8K02", 40, "active")
	c1 := carrierForVehicle(t, pool, tenantID, v1)
	c2 := carrierForVehicle(t, pool, tenantID, v2)
	uid := seedUser(t, pool, tenantID)
	d1 := seedDriver(t, pool, tenantID, uid, "active")
	uid2 := seedUser(t, pool, tenantID)
	d2 := seedDriver(t, pool, tenantID, uid2, "active")

	r1 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("C1", "RT-CRR-1", c1.String(), v1.String(), d1.String(), "08:00"))
	require.Equal(t, http.StatusCreated, r1.StatusCode)
	r1.Body.Close()
	r2 := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("C2", "RT-CRR-2", c2.String(), v2.String(), d2.String(), "09:00"))
	require.Equal(t, http.StatusCreated, r2.StatusCode)
	r2.Body.Close()

	resp := doJSON(t, http.MethodGet, baseURL+"/api/v1/routes?carrier_id="+c1.String(), nil)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var env map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env))
	for _, it := range env["data"].([]any) {
		m := it.(map[string]any)
		assert.Equal(t, c1.String(), m["carrier_id"])
	}
}

func TestCreateRoute_VehicleCarrierMismatch(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	v1 := seedVehicle(t, pool, tenantID, "VCM8K01", 40, "active")
	v2 := seedVehicle(t, pool, tenantID, "VCM8K02", 40, "active")
	c1 := carrierForVehicle(t, pool, tenantID, v1)
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")

	body := newRouteJSON("Mismatch", "RT-VCM-1", c1.String(), v2.String(), did.String(), "08:00")
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "VEHICLE_CARRIER_MISMATCH", code)
}

func TestCreateRoute_InvalidCarrierID(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "ICR8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	body := newRouteJSON("Bad Carrier", "RT-ICR-1", uuid.New().String(), vid.String(), did.String(), "08:00")
	resp := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", body)
	defer resp.Body.Close()
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	code, _ := decodeErr(t, resp)
	assert.Equal(t, "CROSS_TENANT_REFERENCE", code)
}

func TestPatchRoute_UnitCost(t *testing.T) {
	baseURL, tenantID, _, pool, cleanup := setupRouteServer(t, routeServerOpts{role: "tenant_admin"})
	defer cleanup()
	vid := seedVehicle(t, pool, tenantID, "PCT8K01", 40, "active")
	uid := seedUser(t, pool, tenantID)
	did := seedDriver(t, pool, tenantID, uid, "active")
	cr := doJSON(t, http.MethodPost, baseURL+"/api/v1/routes", newRouteJSON("Patch Cost", "RT-PCT-1", carrierForVehicle(t, pool, tenantID, vid).String(), vid.String(), did.String(), "08:00"))
	require.Equal(t, http.StatusCreated, cr.StatusCode)
	var crEnv map[string]any
	require.NoError(t, json.NewDecoder(cr.Body).Decode(&crEnv))
	cr.Body.Close()
	rid := crEnv["data"].(map[string]any)["id"].(string)

	patch := doJSON(t, http.MethodPatch, baseURL+"/api/v1/routes/"+rid, map[string]any{"unit_cost": 88.0})
	defer patch.Body.Close()
	require.Equal(t, http.StatusOK, patch.StatusCode)
	var p map[string]any
	require.NoError(t, json.NewDecoder(patch.Body).Decode(&p))
	assert.Equal(t, 88.0, p["data"].(map[string]any)["unit_cost"])
}
