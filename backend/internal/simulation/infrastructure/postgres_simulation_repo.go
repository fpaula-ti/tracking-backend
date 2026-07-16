package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

// SimulationRepositoryPostgres persists route simulations via pgx (SQL mirrors db/queries/simulation.sql).
type SimulationRepositoryPostgres struct {
	pool *pgxpool.Pool
}

func NewSimulationRepository(pool *pgxpool.Pool) *SimulationRepositoryPostgres {
	return &SimulationRepositoryPostgres{pool: pool}
}

func (r *SimulationRepositoryPostgres) poolOrErr() (*pgxpool.Pool, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil simulation repository")
	}
	return r.pool, nil
}

func (r *SimulationRepositoryPostgres) Create(ctx context.Context, sim *domain.RouteSimulation) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	row := pool.QueryRow(ctx, `
		INSERT INTO route_simulations (
			id, tenant_id, client_id, name, description, simulation_type,
			input_route_ids, parameters, status, algorithm_version, created_by
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7::uuid[], $8::jsonb, $9, $10, $11
		)
		RETURNING created_at, updated_at
	`, sim.ID, sim.TenantID, sim.ClientID, sim.Name, sim.Description, string(sim.SimulationType),
		sim.InputRouteIDs, sim.Parameters, string(sim.Status), sim.AlgorithmVersion, sim.CreatedBy)
	if err := row.Scan(&sim.CreatedAt, &sim.UpdatedAt); err != nil {
		return err
	}
	return nil
}

func (r *SimulationRepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.RouteSimulation, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, err
	}
	row := pool.QueryRow(ctx, `
		SELECT
			id, tenant_id, client_id, name, description, simulation_type,
			input_route_ids, parameters, status, algorithm_version, created_by,
			created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
			notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes
		FROM route_simulations
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, id)
	sim, err := scanSimulation(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSimulationNotFound
		}
		return nil, err
	}
	return sim, nil
}

func (r *SimulationRepositoryPostgres) List(ctx context.Context, tenantID uuid.UUID, f domain.SimulationFilter) ([]domain.RouteSimulation, int64, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, 0, err
	}
	var clientID *uuid.UUID
	if f.ClientID != nil {
		clientID = f.ClientID
	}
	status := ""
	if f.Status != nil {
		status = string(*f.Status)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 25
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := pool.QueryRow(ctx, `
		SELECT count(*)::bigint
		FROM route_simulations
		WHERE tenant_id = $1
		  AND ($2::uuid IS NULL OR client_id = $2)
		  AND ($3::text IS NULL OR $3 = '' OR status = $3)
	`, tenantID, clientID, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := pool.Query(ctx, `
		SELECT
			id, tenant_id, client_id, name, description, simulation_type,
			input_route_ids, parameters, status, algorithm_version, created_by,
			created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
			notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes
		FROM route_simulations
		WHERE tenant_id = $1
		  AND ($2::uuid IS NULL OR client_id = $2)
		  AND ($3::text IS NULL OR $3 = '' OR status = $3)
		ORDER BY created_at DESC
		LIMIT $4 OFFSET $5
	`, tenantID, clientID, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []domain.RouteSimulation
	for rows.Next() {
		sim, err := scanSimulation(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *sim)
	}
	return items, total, rows.Err()
}

func (r *SimulationRepositoryPostgres) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, t domain.StatusTransition) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		UPDATE route_simulations
		SET
			status = $3,
			rejection_reason = COALESCE($4, rejection_reason),
			discard_reason = COALESCE($5, discard_reason),
			factory_approval_notes = COALESCE($6, factory_approval_notes),
			scheduled_implement_on = COALESCE($7, scheduled_implement_on),
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2
	`, tenantID, id, string(t.To), t.RejectionReason, t.DiscardReason, t.FactoryApprovalNotes, t.ScheduledImplementOn)
	if err != nil {
		return err
	}
	return nil
}

func (r *SimulationRepositoryPostgres) SaveResult(ctx context.Context, result *domain.SimulationResult) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	proposed, err := json.Marshal(result.ProposedRoutes)
	if err != nil {
		return err
	}
	disclaimers, err := json.Marshal(result.Disclaimers)
	if err != nil {
		return err
	}
	var mapData any
	if len(result.MapComparativeData) > 0 {
		mapData = result.MapComparativeData
	}
	row := pool.QueryRow(ctx, `
		INSERT INTO route_simulation_results (
			id, tenant_id, simulation_id,
			km_before, km_after,
			estimated_cost_before, estimated_cost_after,
			estimated_savings, confidence_interval_pct,
			proposed_routes, map_comparative_data, disclaimers
		) VALUES (
			$1, $2, $3,
			$4, $5,
			$6, $7,
			$8, $9,
			$10::jsonb, $11::jsonb, $12::jsonb
		)
		ON CONFLICT (simulation_id) DO UPDATE SET
			km_before = EXCLUDED.km_before,
			km_after = EXCLUDED.km_after,
			estimated_cost_before = EXCLUDED.estimated_cost_before,
			estimated_cost_after = EXCLUDED.estimated_cost_after,
			estimated_savings = EXCLUDED.estimated_savings,
			confidence_interval_pct = EXCLUDED.confidence_interval_pct,
			proposed_routes = EXCLUDED.proposed_routes,
			map_comparative_data = EXCLUDED.map_comparative_data,
			disclaimers = EXCLUDED.disclaimers
		RETURNING created_at
	`, result.ID, result.TenantID, result.SimulationID,
		result.KmBefore, result.KmAfter,
		result.EstimatedCostBefore, result.EstimatedCostAfter,
		result.EstimatedSavings, result.ConfidenceIntervalPct,
		proposed, mapData, disclaimers)
	return row.Scan(&result.CreatedAt)
}

func (r *SimulationRepositoryPostgres) GetResult(ctx context.Context, tenantID, simID uuid.UUID) (*domain.SimulationResult, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, err
	}
	row := pool.QueryRow(ctx, `
		SELECT
			id, tenant_id, simulation_id,
			km_before, km_after,
			estimated_cost_before, estimated_cost_after,
			estimated_savings, confidence_interval_pct,
			proposed_routes, map_comparative_data, disclaimers,
			proposal_pdf_internal_s3_key, proposal_pdf_factory_s3_key,
			created_at
		FROM route_simulation_results
		WHERE tenant_id = $1 AND simulation_id = $2
	`, tenantID, simID)
	res, err := scanSimulationResult(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrSimulationResultNotFound
		}
		return nil, err
	}
	return res, nil
}

func (r *SimulationRepositoryPostgres) SetProposalPdfKeys(ctx context.Context, tenantID, simID uuid.UUID, internalKey, factoryKey string) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	ct, err := pool.Exec(ctx, `
		UPDATE route_simulation_results
		SET proposal_pdf_internal_s3_key = $3, proposal_pdf_factory_s3_key = $4
		WHERE tenant_id = $1 AND simulation_id = $2
	`, tenantID, simID, internalKey, factoryKey)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrSimulationResultNotFound
	}
	return nil
}

func (r *SimulationRepositoryPostgres) SaveInputSnapshots(ctx context.Context, snapshots []domain.InputSnapshot) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, snap := range snapshots {
		id := snap.ID
		if id == uuid.Nil {
			id = uuid.New()
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO route_simulation_input_snapshots (
				id, tenant_id, simulation_id, entity_type, entity_id, captured_entity_updated_at
			) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (simulation_id, entity_type, entity_id) DO UPDATE SET
				captured_entity_updated_at = EXCLUDED.captured_entity_updated_at
		`, id, snap.TenantID, snap.SimulationID, string(snap.EntityType), snap.EntityID, snap.CapturedEntityUpdatedAt)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *SimulationRepositoryPostgres) GetInputSnapshots(ctx context.Context, simID uuid.UUID) ([]domain.InputSnapshot, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT id, tenant_id, simulation_id, entity_type, entity_id, captured_entity_updated_at, created_at
		FROM route_simulation_input_snapshots
		WHERE simulation_id = $1
		ORDER BY entity_type, entity_id
	`, simID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.InputSnapshot
	for rows.Next() {
		var s domain.InputSnapshot
		var entityType string
		if err := rows.Scan(&s.ID, &s.TenantID, &s.SimulationID, &entityType, &s.EntityID, &s.CapturedEntityUpdatedAt, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.EntityType = domain.EntityType(entityType)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SimulationRepositoryPostgres) GetScheduledDue(ctx context.Context, today time.Time) ([]domain.RouteSimulation, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, err
	}
	day := today.UTC().Format("2006-01-02")
	rows, err := pool.Query(ctx, `
		SELECT
			id, tenant_id, client_id, name, description, simulation_type,
			input_route_ids, parameters, status, algorithm_version, created_by,
			created_at, updated_at, scheduled_implement_on, implemented_at, implemented_by,
			notifications_sent_at, rejection_reason, discard_reason, factory_approval_notes
		FROM route_simulations
		WHERE status = 'scheduled'
		  AND scheduled_implement_on IS NOT NULL
		  AND scheduled_implement_on <= $1::date
		ORDER BY scheduled_implement_on ASC, created_at ASC
	`, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []domain.RouteSimulation
	for rows.Next() {
		sim, err := scanSimulation(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *sim)
	}
	return items, rows.Err()
}

func (r *SimulationRepositoryPostgres) MarkImplemented(ctx context.Context, tenantID, id, implementedBy uuid.UUID, at time.Time) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	ct, err := pool.Exec(ctx, `
		UPDATE route_simulations
		SET
			status = 'implemented',
			implemented_at = $3,
			implemented_by = $4,
			notifications_sent_at = COALESCE(notifications_sent_at, now()),
			updated_at = now()
		WHERE tenant_id = $1 AND id = $2 AND status = 'scheduled'
	`, tenantID, id, at, implementedBy)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return domain.ErrInvalidTransition
	}
	return nil
}

type pgxRowScanner interface {
	Scan(dest ...any) error
}

func scanSimulation(row pgxRowScanner) (*domain.RouteSimulation, error) {
	var sim domain.RouteSimulation
	var simType, status string
	var params []byte
	var scheduled, implemented, notifications *time.Time
	var implementedBy *uuid.UUID
	var rejection, discard, factoryNotes *string
	if err := row.Scan(
		&sim.ID, &sim.TenantID, &sim.ClientID, &sim.Name, &sim.Description, &simType,
		&sim.InputRouteIDs, &params, &status, &sim.AlgorithmVersion, &sim.CreatedBy,
		&sim.CreatedAt, &sim.UpdatedAt, &scheduled, &implemented, &implementedBy,
		&notifications, &rejection, &discard, &factoryNotes,
	); err != nil {
		return nil, err
	}
	sim.SimulationType = domain.SimulationType(simType)
	sim.Status = domain.Status(status)
	sim.Parameters = params
	sim.ScheduledImplementOn = scheduled
	sim.ImplementedAt = implemented
	sim.ImplementedBy = implementedBy
	sim.NotificationsSentAt = notifications
	sim.RejectionReason = rejection
	sim.DiscardReason = discard
	sim.FactoryApprovalNotes = factoryNotes
	return &sim, nil
}

func scanSimulationResult(row pgxRowScanner) (*domain.SimulationResult, error) {
	var res domain.SimulationResult
	var proposed, mapData, disclaimers []byte
	var internalKey, factoryKey *string
	if err := row.Scan(
		&res.ID, &res.TenantID, &res.SimulationID,
		&res.KmBefore, &res.KmAfter,
		&res.EstimatedCostBefore, &res.EstimatedCostAfter,
		&res.EstimatedSavings, &res.ConfidenceIntervalPct,
		&proposed, &mapData, &disclaimers,
		&internalKey, &factoryKey,
		&res.CreatedAt,
	); err != nil {
		return nil, err
	}
	if len(proposed) > 0 {
		if err := json.Unmarshal(proposed, &res.ProposedRoutes); err != nil {
			return nil, fmt.Errorf("decode proposed_routes: %w", err)
		}
	}
	if len(mapData) > 0 {
		res.MapComparativeData = mapData
	}
	if len(disclaimers) > 0 {
		_ = json.Unmarshal(disclaimers, &res.Disclaimers)
	}
	res.ProposalPDFInternalS3Key = internalKey
	res.ProposalPDFFactoryS3Key = factoryKey
	return &res, nil
}
