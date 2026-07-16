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

func TestRouteExecution_DriverJourneyCreateAndList(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)
	srv := newDriverServer(t, pool, fx)
	defer srv.Close()

	startDriverJourney(t, srv.URL)
	_ = createDriverRouteExecution(t, srv.URL, fx)

	today := todaySaoPaulo(t)
	lr := doJSON(t, http.MethodGet, srv.URL+"/api/v1/drivers/me/route-executions?operational_date="+today, nil)
	require.Equal(t, http.StatusOK, lr.StatusCode)
	body := readBodyStr(t, lr)
	require.Contains(t, body, `"data"`)
	_ = lr.Body.Close()
}

func TestRouteExecution_DriverOperationalView_OK(t *testing.T) {
	t.Parallel()
	pool := requireSharedPool(t)
	fx := seedRexFixture(t, pool)

	ppID := uuid.New()
	wantPhoto := "https://cdn.example/opview-pax.png"
	_, err := pool.Exec(t.Context(),
		`INSERT INTO pickup_points (id, tenant_id, route_id, sequence_order, reference_name, lat, lng)
		 VALUES ($1,$2,$3,1,'Parada teste',-23.5,-46.6)`,
		ppID, fx.TenantID, fx.RouteID,
	)
	require.NoError(t, err)
	uPax := testfixtures.SeedUser(t, pool, fx.TenantID)
	paxID := uuid.New()
	_, err = pool.Exec(t.Context(),
		`INSERT INTO passengers (id, tenant_id, user_id, client_id, route_id, pickup_point_id, name, residential_street, residential_city, residential_state, photo_url, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'Maria','Rua','City','SP',$7,'active')`,
		paxID, fx.TenantID, uPax, fx.ClientID, fx.RouteID, ppID, wantPhoto,
	)
	require.NoError(t, err)

	srv := newDriverServer(t, pool, fx)
	defer srv.Close()
	startDriverJourney(t, srv.URL)
	execID := createDriverRouteExecution(t, srv.URL, fx)

	op := doJSON(t, http.MethodGet, srv.URL+"/api/v1/drivers/me/route-executions/"+execID+"/operational-view", nil)
	opBody := readBodyStr(t, op)
	require.Equal(t, http.StatusOK, op.StatusCode, opBody)
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(opBody), &envelope))
	_ = op.Body.Close()

	require.Equal(t, "Fixture route", envelope.Data["route_name"])
	p0, ok := envelope.Data["passengers"].([]any)
	require.True(t, ok)
	require.Len(t, p0, 1)
	row, ok := p0[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, wantPhoto, row["photo_url"])
}
