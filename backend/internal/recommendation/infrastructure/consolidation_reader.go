package infrastructure

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

// ConsolidationReaderPostgres reads route cost/km from latest completed reliable snapshot (M13, RN-15.3).
type ConsolidationReaderPostgres struct {
	pool *pgxpool.Pool
}

func NewConsolidationReader(pool *pgxpool.Pool) *ConsolidationReaderPostgres {
	return &ConsolidationReaderPostgres{pool: pool}
}

func (r *ConsolidationReaderPostgres) GetLatestReliableRouteMetrics(ctx context.Context, tenantID uuid.UUID) ([]domain.RouteMetrics, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil consolidation reader")
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			crr.route_id,
			r.vehicle_id,
			r.client_id,
			COALESCE(r.code, r.internal_code, ''),
			crr.total_cost,
			crr.useful_km,
			crr.low_reliability_flag
		FROM consolidation_route_results crr
		INNER JOIN consolidation_snapshots cs
			ON cs.id = crr.snapshot_id AND cs.tenant_id = crr.tenant_id
		INNER JOIN routes r ON r.id = crr.route_id AND r.tenant_id = crr.tenant_id
		WHERE crr.tenant_id = $1
		  AND cs.status = 'completed'
		  AND crr.low_reliability_flag = false
		  AND cs.id = (
			SELECT cs2.id
			FROM consolidation_snapshots cs2
			WHERE cs2.tenant_id = $1 AND cs2.status = 'completed'
			ORDER BY cs2.completed_at DESC NULLS LAST, cs2.created_at DESC
			LIMIT 1
		  )
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RouteMetrics
	for rows.Next() {
		var m domain.RouteMetrics
		var totalCost float64
		var usefulKm *float64
		if err := rows.Scan(&m.RouteID, &m.VehicleID, &m.ClientID, &m.RouteCode, &totalCost, &usefulKm, &m.LowReliability); err != nil {
			return nil, err
		}
		if usefulKm == nil || *usefulKm <= 0 {
			continue
		}
		m.UsefulKm = decimal.NewFromFloat(*usefulKm)
		m.CostPerKm = decimal.NewFromFloat(totalCost).Div(m.UsefulKm)
		out = append(out, m)
	}
	return out, rows.Err()
}

var _ domain.ConsolidationReader = (*ConsolidationReaderPostgres)(nil)
