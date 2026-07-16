package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestValidatePeriod(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	require.NoError(t, ValidatePeriod(from, to))
	require.NoError(t, ValidatePeriod(from, from))
	require.ErrorIs(t, ValidatePeriod(to, from), ErrInvalidPeriod)
}
