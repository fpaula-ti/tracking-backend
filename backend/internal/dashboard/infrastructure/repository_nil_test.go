package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestPostgresDashboardRepository_nilPool(t *testing.T) {
	t.Parallel()
	var repo *PostgresDashboardRepository
	_, err := repo.GetExecutiveSummary(context.Background(), uuid.New(), time.Now(), time.Now(), false)
	require.Error(t, err)
	_, err = repo.GetTopRoutesByCost(context.Background(), uuid.New(), time.Now(), time.Now(), 5, false)
	require.Error(t, err)
	_, err = repo.GetRecommendationCounts(context.Background(), uuid.New())
	require.Error(t, err)
	_, err = repo.GetPotentialSavingsSources(context.Background(), uuid.New(), time.Now(), time.Now(), 25, 0)
	require.Error(t, err)
}

func TestParseDec(t *testing.T) {
	t.Parallel()
	require.Equal(t, 0.0, parseDec(nil))
	empty := ""
	require.Equal(t, 0.0, parseDec(&empty))
	bad := "not-a-number"
	require.Equal(t, 0.0, parseDec(&bad))
	ok := "12.5"
	require.InDelta(t, 12.5, parseDec(&ok), 0.001)
}
