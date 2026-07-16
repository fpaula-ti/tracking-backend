package infrastructure

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

// FuelAlertRepository implements costdomain.FuelAlertRepository.
type FuelAlertRepository struct {
	pool *pgxpool.Pool
}

func NewFuelAlertRepository(pool *pgxpool.Pool) *FuelAlertRepository {
	return &FuelAlertRepository{pool: pool}
}

func (r *FuelAlertRepository) InsertAlert(ctx context.Context, alert costd.FuelEfficiencyAlert) error {
	const q = `
		INSERT INTO fuel_efficiency_alerts (
			id, tenant_id, vehicle_id, cost_event_id,
			km_per_liter, baseline_km_per_liter, deviation_pct, severity, status, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	_, err := r.pool.Exec(ctx, q,
		alert.ID, alert.TenantID, alert.VehicleID, alert.CostEventID,
		alert.KmPerLiter, alert.BaselineKmPerLiter, alert.DeviationPct, alert.Severity, alert.Status, alert.CreatedAt,
	)
	return err
}

func (r *FuelAlertRepository) ListRecentFuelKmPerLiter(ctx context.Context, tenantID, vehicleID uuid.UUID, limit int) ([]float64, error) {
	const q = `
		WITH ordered AS (
			SELECT
				(payload->>'odometer_km')::double precision AS odometer,
				(payload->>'liters')::double precision AS liters,
				occurred_at,
				created_at,
				LAG((payload->>'odometer_km')::double precision) OVER (ORDER BY occurred_at ASC, created_at ASC) AS prev_odometer
			FROM operational_cost_events
			WHERE tenant_id = $1 AND vehicle_id = $2 AND event_type = 'fuel_supply'
		)
		SELECT (odometer - prev_odometer) / liters AS km_per_l
		FROM ordered
		WHERE prev_odometer IS NOT NULL
		  AND liters > 0
		  AND odometer > prev_odometer
		ORDER BY occurred_at DESC, created_at DESC
		LIMIT $3`
	rows, err := r.pool.Query(ctx, q, tenantID, vehicleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []float64
	for rows.Next() {
		var v float64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *FuelAlertRepository) ListAlerts(ctx context.Context, tenantID uuid.UUID, f costd.FuelAlertListFilter) ([]costd.FuelEfficiencyAlert, int64, error) {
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

	args := []any{tenantID}
	wheres := "tenant_id = $1"
	argPos := 2
	if f.VehicleID != nil {
		wheres += " AND vehicle_id = $" + strconv.Itoa(argPos)
		args = append(args, *f.VehicleID)
		argPos++
	}
	if f.Status != nil {
		wheres += " AND status = $" + strconv.Itoa(argPos)
		args = append(args, string(*f.Status))
		argPos++
	}
	if f.Severity != nil {
		wheres += " AND severity = $" + strconv.Itoa(argPos)
		args = append(args, string(*f.Severity))
		argPos++
	}

	var total int64
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM fuel_efficiency_alerts WHERE "+wheres, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := `
		SELECT id, tenant_id, vehicle_id, cost_event_id, km_per_liter, baseline_km_per_liter,
		       deviation_pct, severity, status, reviewed_by, reviewed_at, review_note, created_at
		FROM fuel_efficiency_alerts WHERE ` + wheres + `
		ORDER BY created_at DESC
		LIMIT $` + strconv.Itoa(argPos) + ` OFFSET $` + strconv.Itoa(argPos+1)
	args = append(args, per, offset)

	rows, err := r.pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	return scanFuelAlerts(rows, total)
}

func (r *FuelAlertRepository) GetAlertByID(ctx context.Context, tenantID, id uuid.UUID) (costd.FuelEfficiencyAlert, error) {
	const q = `
		SELECT id, tenant_id, vehicle_id, cost_event_id, km_per_liter, baseline_km_per_liter,
		       deviation_pct, severity, status, reviewed_by, reviewed_at, review_note, created_at
		FROM fuel_efficiency_alerts WHERE tenant_id = $1 AND id = $2`
	row := r.pool.QueryRow(ctx, q, tenantID, id)
	a, err := scanFuelAlertRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return costd.FuelEfficiencyAlert{}, costd.ErrFuelAlertNotFound
	}
	return a, err
}

func (r *FuelAlertRepository) UpdateAlertStatus(ctx context.Context, tenantID, id uuid.UUID, status costd.FuelAlertStatus, reviewedBy *uuid.UUID, note *string) error {
	const q = `
		UPDATE fuel_efficiency_alerts
		SET status = $3, reviewed_by = $4, reviewed_at = now(), review_note = $5
		WHERE tenant_id = $1 AND id = $2 AND status = 'pending'`
	tag, err := r.pool.Exec(ctx, q, tenantID, id, status, reviewedBy, note)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return costd.ErrFuelAlertNotFound
	}
	return nil
}

func (r *FuelAlertRepository) MarkCorrectedByCostEvent(ctx context.Context, tenantID, costEventID uuid.UUID) error {
	const q = `
		UPDATE fuel_efficiency_alerts
		SET status = 'corrected', reviewed_at = COALESCE(reviewed_at, now())
		WHERE tenant_id = $1 AND cost_event_id = $2 AND status = 'pending'`
	_, err := r.pool.Exec(ctx, q, tenantID, costEventID)
	return err
}

func (r *FuelAlertRepository) CountPending(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	const q = `SELECT count(*) FROM fuel_efficiency_alerts WHERE tenant_id = $1 AND status = 'pending'`
	var n int64
	err := r.pool.QueryRow(ctx, q, tenantID).Scan(&n)
	return n, err
}

type fuelAlertRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanFuelAlerts(rows fuelAlertRows, total int64) ([]costd.FuelEfficiencyAlert, int64, error) {
	var list []costd.FuelEfficiencyAlert
	for rows.Next() {
		a, err := scanFuelAlertFields(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func scanFuelAlertRow(row pgx.Row) (costd.FuelEfficiencyAlert, error) {
	return scanFuelAlertFields(row)
}

func scanFuelAlertFields(scanner interface{ Scan(dest ...any) error }) (costd.FuelEfficiencyAlert, error) {
	var a costd.FuelEfficiencyAlert
	var sev, st string
	if err := scanner.Scan(
		&a.ID, &a.TenantID, &a.VehicleID, &a.CostEventID,
		&a.KmPerLiter, &a.BaselineKmPerLiter, &a.DeviationPct,
		&sev, &st, &a.ReviewedBy, &a.ReviewedAt, &a.ReviewNote, &a.CreatedAt,
	); err != nil {
		return costd.FuelEfficiencyAlert{}, err
	}
	a.Severity = costd.FuelAlertSeverity(sev)
	a.Status = costd.FuelAlertStatus(st)
	return a, nil
}

var _ costd.FuelAlertRepository = (*FuelAlertRepository)(nil)
