package domain_test

import (
	"testing"
	"time"

	dashboarddomain "github.com/FlavioVilaca/tracking/internal/dashboard/domain"
	"github.com/stretchr/testify/require"
)

func TestValidatePeriod(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	require.NoError(t, dashboarddomain.ValidatePeriod(from, to))
	require.NoError(t, dashboarddomain.ValidatePeriod(from, from))
	require.ErrorIs(t, dashboarddomain.ValidatePeriod(to, from), dashboarddomain.ErrInvalidPeriod)
}
