package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
)

// PostgresTrailPurge deletes archived rows from vehicle_telemetry_points.
type PostgresTrailPurge struct {
	Pool *pgxpool.Pool
}

func NewPostgresTrailPurge(pool *pgxpool.Pool) *PostgresTrailPurge {
	return &PostgresTrailPurge{Pool: pool}
}

var _ domain.PurgeStore = (*PostgresTrailPurge)(nil)

func (p *PostgresTrailPurge) DeleteDayRows(ctx context.Context, tenantID uuid.UUID, dayStart, dayEnd time.Time) (int64, error) {
	if p == nil || p.Pool == nil {
		return 0, fmt.Errorf("postgres trail purge not configured")
	}
	tag, err := p.Pool.Exec(ctx, `
DELETE FROM vehicle_telemetry_points
WHERE tenant_id = $1 AND recorded_at >= $2 AND recorded_at < $3`,
		tenantID, dayStart.UTC(), dayEnd.UTC())
	if err != nil {
		return 0, fmt.Errorf("delete day rows: %w", err)
	}
	return tag.RowsAffected(), nil
}
