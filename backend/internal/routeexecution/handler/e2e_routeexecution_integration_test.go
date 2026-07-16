//go:build integration

package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/routeexecution/testfixtures"
)

func TestRouteExecution_E2E_AdminPatchCancel(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)
	srv := newDriverAndAdminServer(t, pool, fx, "tenant_admin")
	defer srv.Close()

	startDriverJourney(t, srv.URL)
	execID := createDriverRouteExecution(t, srv.URL, fx)

	pr := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/route-executions/"+execID, map[string]any{
		"status": "cancelled",
	})
	require.Equal(t, http.StatusOK, pr.StatusCode, readBodyStr(t, pr))
	_ = pr.Body.Close()

	g := doJSON(t, http.MethodGet, srv.URL+"/api/v1/route-executions/"+execID, nil)
	require.Equal(t, http.StatusOK, g.StatusCode)
	var got struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(readBodyStr(t, g)), &got))
	require.Equal(t, "cancelled", got.Data["status"])
	_ = g.Body.Close()
}

func TestRouteExecution_E2E_DriverGetListAndAdminQuery(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)
	srv := newDriverAndAdminServer(t, pool, fx, "tenant_admin")
	defer srv.Close()

	startDriverJourney(t, srv.URL)
	execID := createDriverRouteExecution(t, srv.URL, fx)

	detail := doJSON(t, http.MethodGet, srv.URL+"/api/v1/drivers/me/route-executions/"+execID, nil)
	require.Equal(t, http.StatusOK, detail.StatusCode, readBodyStr(t, detail))
	_ = detail.Body.Close()

	today := todaySaoPaulo(t)
	listDrv := doJSON(t, http.MethodGet, srv.URL+"/api/v1/drivers/me/route-executions?operational_date="+today, nil)
	require.Equal(t, http.StatusOK, listDrv.StatusCode, readBodyStr(t, listDrv))
	_ = listDrv.Body.Close()

	listAdm := doJSON(t, http.MethodGet, srv.URL+"/api/v1/route-executions?status=planned&page=1&per_page=10", nil)
	require.Equal(t, http.StatusOK, listAdm.StatusCode, readBodyStr(t, listAdm))
	_ = listAdm.Body.Close()
}

func TestRouteExecution_E2E_PostNoteAfterRouteStart(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)
	srv := newDriverServer(t, pool, fx)
	defer srv.Close()

	startDriverJourney(t, srv.URL)
	execID := createDriverRouteExecution(t, srv.URL, fx)

	clientEventID := uuid.New().String()
	rs := postDriverEvent(t, srv.URL, execID, "route_start", clientEventID, nil)
	require.Equal(t, http.StatusCreated, rs.StatusCode, readBodyStr(t, rs))
	_ = rs.Body.Close()

	note := postDriverEvent(t, srv.URL, execID, "note", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, note.StatusCode, readBodyStr(t, note))
	_ = note.Body.Close()

	replay := postDriverEvent(t, srv.URL, execID, "route_start", clientEventID, nil)
	require.Equal(t, http.StatusOK, replay.StatusCode, readBodyStr(t, replay))
	_ = replay.Body.Close()
}

func TestRouteExecution_E2E_FullRouteFlow(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)
	paxID := seedPassengerOnRoute(t, pool, fx)
	srv := newDriverServer(t, pool, fx)
	defer srv.Close()

	startDriverJourney(t, srv.URL)
	execID := createDriverRouteExecution(t, srv.URL, fx)

	rs := postDriverEvent(t, srv.URL, execID, "route_start", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, rs.StatusCode, readBodyStr(t, rs))
	_ = rs.Body.Close()

	br := postDriverEvent(t, srv.URL, execID, "passenger_boarded", uuid.New().String(), map[string]any{
		"passenger_id": paxID.String(),
	})
	require.Equal(t, http.StatusCreated, br.StatusCode, readBodyStr(t, br))
	_ = br.Body.Close()

	re := postDriverEvent(t, srv.URL, execID, "route_end", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, re.StatusCode, readBodyStr(t, re))
	_ = re.Body.Close()

	g := doJSON(t, http.MethodGet, srv.URL+"/api/v1/drivers/me/route-executions/"+execID, nil)
	gBody := readBodyStr(t, g)
	require.Equal(t, http.StatusOK, g.StatusCode, gBody)
	var got struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(gBody), &got))
	require.Equal(t, "completed", got.Data["status"])
	_ = g.Body.Close()
}

func TestRouteExecution_E2E_VehicleBreakdown(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)
	srv := newDriverServer(t, pool, fx)
	defer srv.Close()

	startDriverJourney(t, srv.URL)
	execID := createDriverRouteExecution(t, srv.URL, fx)

	rs := postDriverEvent(t, srv.URL, execID, "route_start", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, rs.StatusCode, readBodyStr(t, rs))
	_ = rs.Body.Close()

	vb := postDriverEvent(t, srv.URL, execID, "vehicle_breakdown", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, vb.StatusCode, readBodyStr(t, vb))
	_ = vb.Body.Close()

	g := doJSON(t, http.MethodGet, srv.URL+"/api/v1/drivers/me/route-executions/"+execID, nil)
	gBody := readBodyStr(t, g)
	require.Equal(t, http.StatusOK, g.StatusCode, gBody)
	var got struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(gBody), &got))
	require.Equal(t, "interrupted_contingency", got.Data["status"])
	_ = g.Body.Close()
}

func TestRouteExecution_E2E_AssumeContingency(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)
	driverBUser := testfixtures.SeedUser(t, pool, fx.TenantID)
	driverBID := testfixtures.SeedDriver(t, pool, fx.TenantID, driverBUser, "active")
	_, err := pool.Exec(t.Context(), `UPDATE drivers SET base_lat=$1, base_lng=$2 WHERE id=$3`, -23.51, -46.61, driverBID)
	require.NoError(t, err)

	srvA := newDriverServer(t, pool, fx)
	defer srvA.Close()

	startDriverJourney(t, srvA.URL)
	originExecID := createDriverRouteExecution(t, srvA.URL, fx)

	rs := postDriverEvent(t, srvA.URL, originExecID, "route_start", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, rs.StatusCode, readBodyStr(t, rs))
	_ = rs.Body.Close()

	vb := postDriverEvent(t, srvA.URL, originExecID, "vehicle_breakdown", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, vb.StatusCode, readBodyStr(t, vb))
	_ = vb.Body.Close()

	fxB := fx
	fxB.UserID = driverBUser
	fxB.DriverID = driverBID
	srvB := newDriverServerForUser(t, pool, fxB)
	defer srvB.Close()

	startDriverJourney(t, srvB.URL)
	ar := doJSON(t, http.MethodPost, srvB.URL+"/api/v1/drivers/me/route-executions/"+originExecID+"/assume", map[string]any{})
	arBody := readBodyStr(t, ar)
	require.Equal(t, http.StatusCreated, ar.StatusCode, arBody)
	_ = ar.Body.Close()
	var created struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(arBody), &created))
	require.Equal(t, "planned", created.Data["status"])
	require.Equal(t, originExecID, created.Data["contingencia_ref"])
}

func TestRouteExecution_E2E_AdminPatchAssign(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)
	assignUser := testfixtures.SeedUser(t, pool, fx.TenantID)
	assignDriverID := testfixtures.SeedDriver(t, pool, fx.TenantID, assignUser, "active")

	srv := newDriverAndAdminServer(t, pool, fx, "route_manager")
	defer srv.Close()

	startDriverJourney(t, srv.URL)
	execID := createDriverRouteExecution(t, srv.URL, fx)

	rs := postDriverEvent(t, srv.URL, execID, "route_start", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, rs.StatusCode, readBodyStr(t, rs))
	_ = rs.Body.Close()

	vb := postDriverEvent(t, srv.URL, execID, "vehicle_breakdown", uuid.New().String(), nil)
	require.Equal(t, http.StatusCreated, vb.StatusCode, readBodyStr(t, vb))
	_ = vb.Body.Close()

	pr := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/route-executions/"+execID, map[string]any{
		"effective_driver_id": assignDriverID.String(),
	})
	prBody := readBodyStr(t, pr)
	require.Equal(t, http.StatusOK, pr.StatusCode, prBody)
	_ = pr.Body.Close()
	var patched struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(prBody), &patched))
	require.Equal(t, "awaiting_driver", patched.Data["status"])
	require.Equal(t, assignDriverID.String(), patched.Data["effective_driver_id"])
}
