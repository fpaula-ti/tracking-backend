package infrastructure

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

const pgUniqueViolation = "23505"

func isUniqueClientEventViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == pgUniqueViolation &&
		pe.ConstraintName == "uq_operational_cost_events_tenant_client_event"
}

// Repository implements costdomain.Repository with pgx.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Insert(ctx context.Context, e costd.CostEvent) (costd.CostEvent, error) {
	if r == nil || r.pool == nil {
		return costd.CostEvent{}, errors.New("nil repository")
	}
	const q = `
		INSERT INTO operational_cost_events (
			id, tenant_id, vehicle_id, event_type, occurred_at, amount, currency, source, created_by,
			refers_to_event_id, reason, payload, client_event_id
		) VALUES (
			$1, $2, $3, $4, $5, $6::decimal, $7, $8, $9,
			$10, $11, $12::jsonb, $13
		)
		RETURNING id, tenant_id, vehicle_id, event_type, occurred_at,
			amount::text, currency, source, created_by, created_at,
			refers_to_event_id, reason, payload::text, client_event_id`
	row := r.pool.QueryRow(ctx, q,
		e.ID, e.TenantID, e.VehicleID, e.EventType.String(), e.OccurredAt, e.Amount, e.Currency, e.Source, e.CreatedBy,
		e.RefersToEventID, e.Reason, payloadBytes(e.Payload), e.ClientEventID,
	)
	out, err := scanCostEvent(row)
	if err != nil {
		return costd.CostEvent{}, err
	}
	return out, nil
}

// InsertOrGet inserts a new event, or returns the existing row for the same (tenant_id, client_event_id).
func (r *Repository) InsertOrGet(ctx context.Context, e costd.CostEvent) (costd.CostEvent, bool, error) {
	out, err := r.Insert(ctx, e)
	if err == nil {
		return out, true, nil
	}
	if isUniqueClientEventViolation(err) {
		got, err2 := r.GetByClientEventID(ctx, e.TenantID, e.ClientEventID)
		if err2 != nil {
			return costd.CostEvent{}, false, err2
		}
		return got, false, nil
	}
	return costd.CostEvent{}, false, err
}

func payloadBytes(b json.RawMessage) []byte {
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCostEvent(row rowScanner) (costd.CostEvent, error) {
	var (
		e          costd.CostEvent
		et         string
		reason     *string
		ref        *uuid.UUID
		payloadStr string
	)
	if err := row.Scan(
		&e.ID, &e.TenantID, &e.VehicleID, &et, &e.OccurredAt,
		&e.Amount, &e.Currency, &e.Source, &e.CreatedBy, &e.CreatedAt,
		&ref, &reason, &payloadStr, &e.ClientEventID,
	); err != nil {
		return costd.CostEvent{}, err
	}
	e.EventType = costd.EventType(et)
	e.RefersToEventID = ref
	e.Reason = reason
	e.Payload = json.RawMessage(payloadStr)
	return e, nil
}

// GetByClientEventID returns an event by idempotency key.
func (r *Repository) GetByClientEventID(ctx context.Context, tenantID, clientEventID uuid.UUID) (costd.CostEvent, error) {
	const q = `
		SELECT id, tenant_id, vehicle_id, event_type, occurred_at,
			amount::text, currency, source, created_by, created_at,
			refers_to_event_id, reason, payload::text, client_event_id
		FROM operational_cost_events
		WHERE tenant_id = $1 AND client_event_id = $2`
	out, err := scanCostEvent(r.pool.QueryRow(ctx, q, tenantID, clientEventID))
	if errors.Is(err, pgx.ErrNoRows) {
		return costd.CostEvent{}, costd.ErrCostEventNotFound
	}
	return out, err
}

// GetByID returns an event by primary key scoped to tenant.
func (r *Repository) GetByID(ctx context.Context, tenantID, id uuid.UUID) (costd.CostEvent, error) {
	const q = `
		SELECT id, tenant_id, vehicle_id, event_type, occurred_at,
			amount::text, currency, source, created_by, created_at,
			refers_to_event_id, reason, payload::text, client_event_id
		FROM operational_cost_events
		WHERE tenant_id = $1 AND id = $2`
	out, err := scanCostEvent(r.pool.QueryRow(ctx, q, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return costd.CostEvent{}, costd.ErrCostEventNotFound
	}
	return out, err
}

// GetLastFuelOdometerKm returns the latest odometer reading from fuel_supply events.
func (r *Repository) GetLastFuelOdometerKm(ctx context.Context, tenantID, vehicleID uuid.UUID) (*float64, error) {
	const q = `
		SELECT (payload->>'odometer_km')::double precision
		FROM operational_cost_events
		WHERE tenant_id = $1 AND vehicle_id = $2 AND event_type = 'fuel_supply'
		ORDER BY occurred_at DESC, created_at DESC
		LIMIT 1`
	var km *float64
	err := r.pool.QueryRow(ctx, q, tenantID, vehicleID).Scan(&km)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return km, nil
}

// List returns paginated events for a tenant.
func (r *Repository) List(ctx context.Context, tenantID uuid.UUID, f costd.ListFilter) ([]costd.CostEvent, int64, error) {
	page := f.Page
	if page < 1 {
		page = 1
	}
	per := f.PerPage
	if per < 1 {
		per = 25
	}
	if per > 100 {
		per = 100
	}
	offset := (page - 1) * per

	var vID any
	if f.VehicleID != nil {
		vID = *f.VehicleID
	}
	var et any
	if f.EventType != nil && *f.EventType != "" {
		et = f.EventType.String()
	}
	var from any
	if f.From != nil {
		from = *f.From
	}
	var to any
	if f.To != nil {
		to = *f.To
	}

	const countQ = `
		SELECT count(*) FROM operational_cost_events
		WHERE tenant_id = $1
		  AND ($2::uuid IS NULL OR vehicle_id = $2)
		  AND ($3::text IS NULL OR $3 = '' OR event_type = $3)
		  AND ($4::timestamptz IS NULL OR occurred_at >= $4)
		  AND ($5::timestamptz IS NULL OR occurred_at <= $5)`
	var total int64
	if err := r.pool.QueryRow(ctx, countQ, tenantID, vID, et, from, to).Scan(&total); err != nil {
		return nil, 0, err
	}

	const listQ = `
		SELECT id, tenant_id, vehicle_id, event_type, occurred_at,
			amount::text, currency, source, created_by, created_at,
			refers_to_event_id, reason, payload::text, client_event_id
		FROM operational_cost_events
		WHERE tenant_id = $1
		  AND ($2::uuid IS NULL OR vehicle_id = $2)
		  AND ($3::text IS NULL OR $3 = '' OR event_type = $3)
		  AND ($4::timestamptz IS NULL OR occurred_at >= $4)
		  AND ($5::timestamptz IS NULL OR occurred_at <= $5)
		ORDER BY occurred_at DESC, created_at DESC
		LIMIT $6 OFFSET $7`

	rows, err := r.pool.Query(ctx, listQ, tenantID, vID, et, from, to, per, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var xs []costd.CostEvent
	for rows.Next() {
		e, err := scanCostEvent(rows)
		if err != nil {
			return nil, 0, err
		}
		xs = append(xs, e)
	}
	return xs, total, rows.Err()
}
