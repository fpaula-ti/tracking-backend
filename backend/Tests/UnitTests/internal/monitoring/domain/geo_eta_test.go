package domain_test

import (
	"testing"
	"time"

	monitoringdomain "github.com/FlavioVilaca/tracking/internal/monitoring/domain"
	"github.com/stretchr/testify/require"
	polyline "github.com/twpayne/go-polyline"
)

func TestRemainingKm_DecodedStraightLine(t *testing.T) {
	coords := [][]float64{{-23.5505, -46.6333}, {-23.5505, -46.6233}}
	sum := monitoringdomain.RemainingKmAlongDecodedPolyline(-23.5505, -46.6283, coords)
	require.Greater(t, sum, 0.0)
	require.Less(t, sum, 2.5)
}

func TestRemainingKm_Encoded_ValidPolyline(t *testing.T) {
	coords := [][]float64{{-23.551, -46.633}, {-23.551, -46.620}}
	enc := string(polyline.EncodeCoords(coords))
	km, ok := monitoringdomain.RemainingKmAlongEncodedGooglePolyline(-23.551, -46.627, enc)
	require.True(t, ok)
	require.Greater(t, km, 0.0)
}

func TestEstimatedETAUTC_InvalidSpeed(t *testing.T) {
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	slow := 0.5
	require.Nil(t, monitoringdomain.EstimatedETAUTC(now, 10, &slow))
	require.Nil(t, monitoringdomain.EstimatedETAUTC(now, 10, nil))
}

func TestEstimatedETAUTC_OK(t *testing.T) {
	now := time.Date(2026, 5, 12, 10, 0, 0, 0, time.UTC)
	s := 60.0
	eta := monitoringdomain.EstimatedETAUTC(now, 120, &s)
	require.NotNil(t, eta)
	require.Equal(t, now.Add(2*time.Hour), *eta)
}

func TestOperationalDeadlineUTC(t *testing.T) {
	d, err := monitoringdomain.OperationalDeadlineUTC("2026-05-12", 10, 30, 0, "America/Sao_Paulo")
	require.NoError(t, err)
	require.Equal(t, 2026, d.UTC().Year())
}
