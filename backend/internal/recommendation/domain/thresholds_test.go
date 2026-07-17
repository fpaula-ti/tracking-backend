package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

func TestDefaultThresholds(t *testing.T) {
	t.Parallel()
	th := domain.DefaultThresholds()
	assert.Equal(t, 40.0, th.LowOccupancyPct)
	assert.Equal(t, 30, th.TimeWindowMinutes)
}

func TestSeverityFromOccupancy(t *testing.T) {
	t.Parallel()
	th := domain.DefaultThresholds()
	assert.Equal(t, domain.SeverityCritical, domain.SeverityFromOccupancy(15, th))
	assert.Equal(t, domain.SeverityWarning, domain.SeverityFromOccupancy(25, th))
	assert.Equal(t, domain.SeverityInfo, domain.SeverityFromOccupancy(35, th))
}

func TestSeverityFromKmPerLiterRatio(t *testing.T) {
	t.Parallel()
	assert.Equal(t, domain.SeverityCritical, domain.SeverityFromKmPerLiterRatio(0.4))
	assert.Equal(t, domain.SeverityWarning, domain.SeverityFromKmPerLiterRatio(0.6))
	assert.Equal(t, domain.SeverityInfo, domain.SeverityFromKmPerLiterRatio(0.8))
}

func TestNewInsight_invalidType(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	_, err := domain.NewInsight(uuid.New(), "bad", domain.SeverityInfo, "t", "s", nil, nil, now, now.Add(time.Hour))
	assert.ErrorIs(t, err, domain.ErrInvalidInsightType)
}

func TestNewInsight_invalidWindow(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	_, err := domain.NewInsight(
		uuid.New(), domain.InsightLowOccupancy, domain.SeverityInfo,
		"t", "s", nil, nil, now, now.Add(-time.Hour),
	)
	assert.ErrorIs(t, err, domain.ErrInvalidValidWindow)
}

func TestSortRouteIDs(t *testing.T) {
	t.Parallel()
	a, b := uuid.New(), uuid.New()
	sorted := domain.SortRouteIDs([]uuid.UUID{b, a})
	require.Len(t, sorted, 2)
	if a.String() < b.String() {
		assert.Equal(t, a, sorted[0])
	} else {
		assert.Equal(t, b, sorted[0])
	}
}
