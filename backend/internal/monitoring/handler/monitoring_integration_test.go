//go:build integration

package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMonitoring_E2E_LiveSnapshot_withGPS(t *testing.T) {
	pool := requireSharedPool(t)
	opDay := time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC)
	fx := seedMonitoringExecution(t, pool, opDay)
	setVehicleLivePosition(t, pool, fx.TenantID, fx.VehicleID, fx.JourneyID)

	srv := newMonitoringServer(t, pool, fx.TenantID)
	defer srv.Close()

	url := srv.URL + "/api/v1/monitoring/live-snapshot?operational_date=2026-08-15"
	resp := doMonitoringGET(t, url)
	defer resp.Body.Close()
	body := readMonitoringBody(t, resp)

	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	require.Contains(t, body, `"alerts":[]`)

	var env struct {
		Data struct {
			Type       string `json:"type"`
			Attributes struct {
				OperationalDate string `json:"operational_date"`
				Vehicles        []struct {
					RouteExecutionID string   `json:"route_execution_id"`
					VehicleID        string   `json:"vehicle_id"`
					Lat              *float64 `json:"lat"`
					Lng              *float64 `json:"lng"`
					MarkerStatus     string   `json:"marker_status"`
				} `json:"vehicles"`
				Executions []struct {
					RouteExecutionID string `json:"route_execution_id"`
					Status           string `json:"status"`
				} `json:"executions"`
			} `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &env))
	require.Equal(t, "monitoring_live_snapshot", env.Data.Type)
	require.Equal(t, "2026-08-15", env.Data.Attributes.OperationalDate)
	require.Len(t, env.Data.Attributes.Vehicles, 1)
	require.NotNil(t, env.Data.Attributes.Vehicles[0].Lat)
	require.NotNil(t, env.Data.Attributes.Vehicles[0].Lng)
	require.Equal(t, fx.ExecID.String(), env.Data.Attributes.Vehicles[0].RouteExecutionID)
	require.NotEmpty(t, env.Data.Attributes.Vehicles[0].MarkerStatus)
	require.Len(t, env.Data.Attributes.Executions, 1)
	require.Equal(t, "in_progress", env.Data.Attributes.Executions[0].Status)
}

func TestMonitoring_E2E_ExecutionBoard_ok(t *testing.T) {
	pool := requireSharedPool(t)
	opDay := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	fx := seedMonitoringExecution(t, pool, opDay)
	seedBoardingEvents(t, pool, fx)

	srv := newMonitoringServer(t, pool, fx.TenantID)
	defer srv.Close()

	url := srv.URL + "/api/v1/monitoring/routes/" + fx.RouteID.String() + "/execution-board?operational_date=2026-09-10"
	resp := doMonitoringGET(t, url)
	defer resp.Body.Close()
	body := readMonitoringBody(t, resp)

	require.Equal(t, http.StatusOK, resp.StatusCode, body)

	var env struct {
		Data struct {
			Attributes struct {
				Rows []struct {
					BoardedCount int64 `json:"boarded_count"`
					AbsentCount  int64 `json:"absent_count"`
					PendingCount int64 `json:"pending_count"`
				} `json:"rows"`
			} `json:"attributes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &env))
	require.NotEmpty(t, env.Data.Attributes.Rows)
	row := env.Data.Attributes.Rows[0]
	require.Equal(t, int64(1), row.BoardedCount)
	require.Equal(t, int64(1), row.AbsentCount)
	require.Equal(t, int64(0), row.PendingCount)
}

func TestMonitoring_E2E_InvalidOperationalDate(t *testing.T) {
	pool := requireSharedPool(t)
	fx := seedMonitoringExecution(t, pool, time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC))

	srv := newMonitoringServer(t, pool, fx.TenantID)
	defer srv.Close()

	snapResp := doMonitoringGET(t, srv.URL+"/api/v1/monitoring/live-snapshot?operational_date=not-a-date")
	defer snapResp.Body.Close()
	require.Equal(t, http.StatusBadRequest, snapResp.StatusCode)

	boardURL := srv.URL + "/api/v1/monitoring/routes/" + fx.RouteID.String() + "/execution-board?operational_date=bad"
	boardResp := doMonitoringGET(t, boardURL)
	defer boardResp.Body.Close()
	require.Equal(t, http.StatusBadRequest, boardResp.StatusCode)
}

func TestMonitoring_E2E_LiveStream_oneSnapshotEvent(t *testing.T) {
	pool := requireSharedPool(t)
	opDay := time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC)
	fx := seedMonitoringExecution(t, pool, opDay)
	setVehicleLivePosition(t, pool, fx.TenantID, fx.VehicleID, fx.JourneyID)

	srv := newMonitoringServer(t, pool, fx.TenantID)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		srv.URL+"/api/v1/monitoring/live-stream?operational_date=2026-08-15",
		nil,
	)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Type"), "text/event-stream")

	buf := make([]byte, 8192)
	n, readErr := resp.Body.Read(buf)
	require.NoError(t, readErr)
	body := string(buf[:n])
	require.Contains(t, body, "data:")
	require.Contains(t, body, "monitoring_live_snapshot")
}
