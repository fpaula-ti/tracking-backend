package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RecompactActivePickupSequencesInTx renumbers sequence_order to 1..n for points on a route.
func RecompactActivePickupSequencesInTx(ctx context.Context, tx pgx.Tx, tenantID, routeID uuid.UUID) error {
	return RecompactPickupSequencesInTx(ctx, tx, tenantID, routeID)
}
