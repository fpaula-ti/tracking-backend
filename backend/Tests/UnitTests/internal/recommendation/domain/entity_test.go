package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

func TestNewInsight_valid(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	now := time.Now().UTC()
	ins, err := domain.NewInsight(
		tenantID, domain.InsightLowOccupancy, domain.SeverityWarning,
		"Title", "Summary with route R-01", nil,
		[]uuid.UUID{uuid.New()}, now, now.Add(24*time.Hour),
	)
	require.NoError(t, err)
	assert.Equal(t, tenantID, ins.TenantID)
	assert.NotEqual(t, uuid.Nil, ins.ID)
}

func TestAssertNoPII_rejectsEmail(t *testing.T) {
	t.Parallel()
	assert.ErrorIs(t, domain.AssertNoPII("contact user@test.com"), domain.ErrPIIInInsightText)
}

func TestIsValidInsightType(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.IsValidInsightType(domain.InsightGeoOverlap))
	assert.False(t, domain.IsValidInsightType("unknown"))
}
