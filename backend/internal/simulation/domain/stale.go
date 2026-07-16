package domain

import (
	"time"

	"github.com/google/uuid"
)

// DetectStale compares captured snapshots against current entity updated_at values (RN-14.10).
// Pure function: current maps entity_id → latest updated_at from read models.
func DetectStale(snaps []InputSnapshot, current map[uuid.UUID]time.Time) (bool, []uuid.UUID) {
	var staleIDs []uuid.UUID
	for _, snap := range snaps {
		cur, ok := current[snap.EntityID]
		if !ok || cur.After(snap.CapturedEntityUpdatedAt) {
			staleIDs = append(staleIDs, snap.EntityID)
		}
	}
	return len(staleIDs) > 0, staleIDs
}
