package infrastructure

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/vehicle/application"
)

type TimelineReader struct {
	pool *pgxpool.Pool
}

func NewTimelineReader(pool *pgxpool.Pool) *TimelineReader {
	return &TimelineReader{pool: pool}
}

func (r *TimelineReader) ListVehicleTimeline(ctx context.Context, tenantID, vehicleID uuid.UUID, filter application.TimelineFilter) ([]application.TimelineItem, int64, error) {
	offset := (filter.Page - 1) * filter.PerPage
	rows, err := r.pool.Query(ctx, `
WITH timeline AS (
	SELECT
		e.id::text AS id,
		('cost.' || e.event_type)::text AS event_type,
		e.occurred_at AS occurred_at,
		CASE e.event_type
			WHEN 'fuel_supply' THEN 'Abastecimento'
			WHEN 'maintenance' THEN 'Manutenção'
			WHEN 'fixed_charge' THEN 'Custo fixo avulso'
			WHEN 'reversal' THEN 'Estorno'
			WHEN 'adjustment' THEN 'Ajuste'
			ELSE 'Custo'
		END AS title,
		COALESCE(e.reason, '') AS description,
		e.amount::double precision AS amount,
		NULL::double precision AS km,
		COALESCE(e.payload, '{}'::jsonb) AS metadata
	FROM operational_cost_events e
	WHERE e.tenant_id = $1
	  AND e.vehicle_id = $2
	UNION ALL
	SELECT
		re.id::text AS id,
		'route_execution'::text AS event_type,
		COALESCE(re.ended_at, re.started_at, re.created_at) AS occurred_at,
		'Execução de rota' AS title,
		re.status AS description,
		NULL::double precision AS amount,
		regm.useful_km::double precision AS km,
		jsonb_build_object('route_id', re.route_id::text, 'status', re.status, 'direction', re.direction) AS metadata
	FROM route_executions re
	LEFT JOIN route_execution_gps_metrics regm
	  ON regm.tenant_id = re.tenant_id AND regm.route_execution_id = re.id
	WHERE re.tenant_id = $1
	  AND re.effective_vehicle_id = $2
	  AND re.status IN ('completed', 'interrupted_contingency')
	UNION ALL
	SELECT
		vsc.id::text AS id,
		'vehicle_status'::text AS event_type,
		vsc.changed_at AS occurred_at,
		'Alteração de status' AS title,
		COALESCE(vsc.reason, '') AS description,
		NULL::double precision AS amount,
		NULL::double precision AS km,
		jsonb_build_object('from_status', vsc.from_status, 'to_status', vsc.to_status) AS metadata
	FROM vehicle_status_changes vsc
	WHERE vsc.tenant_id = $1
	  AND vsc.vehicle_id = $2
	UNION ALL
	SELECT
		o.id::text AS id,
		'occurrence'::text AS event_type,
		o.reported_at AS occurred_at,
		'Central de ocorrência' AS title,
		o.title AS description,
		NULL::double precision AS amount,
		NULL::double precision AS km,
		jsonb_build_object('code', o.code, 'status', o.status, 'severity', o.severity, 'occurrence_id', o.id::text) AS metadata
	FROM occurrences o
	WHERE o.tenant_id = $1
	  AND o.vehicle_id = $2
)
SELECT id, event_type, occurred_at, title, description, amount, km, metadata
FROM timeline
WHERE ($3::timestamptz IS NULL OR occurred_at >= $3)
  AND ($4::timestamptz IS NULL OR occurred_at <= $4)
  AND (COALESCE(cardinality($5::text[]), 0) = 0 OR event_type = ANY($5))
ORDER BY occurred_at DESC
LIMIT $6 OFFSET $7
`, tenantID, vehicleID, filter.From, filter.To, filter.EventTypes, filter.PerPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]application.TimelineItem, 0)
	for rows.Next() {
		var it application.TimelineItem
		var raw []byte
		if err := rows.Scan(&it.ID, &it.EventType, &it.OccurredAt, &it.Title, &it.Description, &it.Amount, &it.Km, &raw); err != nil {
			return nil, 0, err
		}
		_ = json.Unmarshal(raw, &it.Metadata)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var total int64
	err = r.pool.QueryRow(ctx, `
WITH timeline AS (
	SELECT ('cost.' || e.event_type)::text AS event_type, e.occurred_at AS occurred_at
	FROM operational_cost_events e
	WHERE e.tenant_id = $1 AND e.vehicle_id = $2
	UNION ALL
	SELECT 'route_execution'::text AS event_type, COALESCE(re.ended_at, re.started_at, re.created_at) AS occurred_at
	FROM route_executions re
	WHERE re.tenant_id = $1 AND re.effective_vehicle_id = $2 AND re.status IN ('completed', 'interrupted_contingency')
	UNION ALL
	SELECT 'vehicle_status'::text AS event_type, vsc.changed_at AS occurred_at
	FROM vehicle_status_changes vsc
	WHERE vsc.tenant_id = $1 AND vsc.vehicle_id = $2
	UNION ALL
	SELECT 'occurrence'::text AS event_type, o.reported_at AS occurred_at
	FROM occurrences o
	WHERE o.tenant_id = $1 AND o.vehicle_id = $2
)
SELECT COUNT(*)::bigint
FROM timeline
WHERE ($3::timestamptz IS NULL OR occurred_at >= $3)
  AND ($4::timestamptz IS NULL OR occurred_at <= $4)
  AND (COALESCE(cardinality($5::text[]), 0) = 0 OR event_type = ANY($5))
`, tenantID, vehicleID, filter.From, filter.To, filter.EventTypes).Scan(&total)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *TimelineReader) GetVehicleTimelineSummary(ctx context.Context, tenantID, vehicleID uuid.UUID, filter application.TimelineFilter) (application.TimelineSummary, error) {
	var out application.TimelineSummary
	err := r.pool.QueryRow(ctx, `
SELECT
	COALESCE(SUM(CASE WHEN event_type = 'fuel_supply' THEN amount ELSE 0 END),0)::double precision AS total_fuel,
	COALESCE(SUM(CASE WHEN event_type = 'maintenance' THEN amount ELSE 0 END),0)::double precision AS total_maintenance,
	COALESCE(SUM(amount),0)::double precision AS total_cost
FROM operational_cost_events
WHERE tenant_id = $1
  AND vehicle_id = $2
  AND ($3::timestamptz IS NULL OR occurred_at >= $3)
  AND ($4::timestamptz IS NULL OR occurred_at <= $4)
`, tenantID, vehicleID, filter.From, filter.To).Scan(&out.TotalFuel, &out.TotalMaintenance, &out.TotalCost)
	if err != nil {
		return out, err
	}

	err = r.pool.QueryRow(ctx, `
SELECT COALESCE(SUM(regm.useful_km),0)::double precision
FROM route_executions re
LEFT JOIN route_execution_gps_metrics regm
  ON regm.tenant_id = re.tenant_id AND regm.route_execution_id = re.id
WHERE re.tenant_id = $1
  AND re.effective_vehicle_id = $2
  AND re.status IN ('completed', 'interrupted_contingency')
  AND ($3::timestamptz IS NULL OR COALESCE(re.ended_at, re.started_at, re.created_at) >= $3)
  AND ($4::timestamptz IS NULL OR COALESCE(re.ended_at, re.started_at, re.created_at) <= $4)
`, tenantID, vehicleID, filter.From, filter.To).Scan(&out.TotalKm)
	if err != nil {
		return out, err
	}
	if out.TotalKm > 0 {
		out.CostPerKm = out.TotalCost / out.TotalKm
	}
	return out, nil
}
