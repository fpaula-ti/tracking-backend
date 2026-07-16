package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

func TestDetectStale_noChanges(t *testing.T) {
	t.Parallel()
	entityID := uuid.New()
	captured := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	snaps := []domain.InputSnapshot{{
		EntityID:                entityID,
		CapturedEntityUpdatedAt: captured,
	}}
	current := map[uuid.UUID]time.Time{entityID: captured}
	stale, ids := domain.DetectStale(snaps, current)
	assert.False(t, stale)
	assert.Empty(t, ids)
}

func TestDetectStale_entityUpdatedAfterCapture(t *testing.T) {
	t.Parallel()
	entityID := uuid.New()
	captured := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	later := captured.Add(2 * time.Hour)
	snaps := []domain.InputSnapshot{{
		EntityID:                entityID,
		CapturedEntityUpdatedAt: captured,
	}}
	current := map[uuid.UUID]time.Time{entityID: later}
	stale, ids := domain.DetectStale(snaps, current)
	assert.True(t, stale)
	assert.Equal(t, []uuid.UUID{entityID}, ids)
}

func TestDetectStale_missingCurrentMarksStale(t *testing.T) {
	t.Parallel()
	entityID := uuid.New()
	snaps := []domain.InputSnapshot{{
		EntityID:                entityID,
		CapturedEntityUpdatedAt: time.Now().UTC(),
	}}
	stale, ids := domain.DetectStale(snaps, map[uuid.UUID]time.Time{})
	assert.True(t, stale)
	assert.Equal(t, []uuid.UUID{entityID}, ids)
}
