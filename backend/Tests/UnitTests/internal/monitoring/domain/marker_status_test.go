package domain_test

import (
	"testing"
	"time"

	monitoringdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
	"github.com/stretchr/testify/require"
)

func TestComputeMarkerStatus_OK(t *testing.T) {
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	eta := now.Add(30 * time.Minute)
	cutoff := now.Add(2 * time.Hour)

	st := monitoringdomain.ComputeMarkerStatus("in_progress", true, false, &eta, cutoff, now)
	require.Equal(t, monitoringdomain.MarkerStatusOK, st)
}

func TestComputeMarkerStatus_NotStarted(t *testing.T) {
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	st := monitoringdomain.ComputeMarkerStatus("planned", false, false, nil, now, now)
	require.Equal(t, monitoringdomain.MarkerStatusAtRisk, st)
}

func TestComputeMarkerStatus_StaleGPS(t *testing.T) {
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	eta := now.Add(time.Hour)
	st := monitoringdomain.ComputeMarkerStatus("in_progress", true, true, &eta, now.Add(2*time.Hour), now)
	require.Equal(t, monitoringdomain.MarkerStatusAtRisk, st)
}

func TestComputeMarkerStatus_ETAExceeded(t *testing.T) {
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	eta := now.Add(90 * time.Minute)
	cutoff := now.Add(60 * time.Minute)
	st := monitoringdomain.ComputeMarkerStatus("in_progress", true, false, &eta, cutoff, now)
	require.Equal(t, monitoringdomain.MarkerStatusAtRisk, st)
}

func TestComputeMarkerStatus_NoEta(t *testing.T) {
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	st := monitoringdomain.ComputeMarkerStatus("in_progress", true, false, nil, now.Add(time.Hour), now)
	require.Equal(t, monitoringdomain.MarkerStatusAtRisk, st)
}

func TestComputeMarkerStatus_NoGPS(t *testing.T) {
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	eta := now.Add(time.Hour)
	st := monitoringdomain.ComputeMarkerStatus("in_progress", false, false, &eta, now.Add(2*time.Hour), now)
	require.Equal(t, monitoringdomain.MarkerStatusAtRisk, st)
}
