package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// RouteGenerationStorePostgres implements domain.RouteGenerationStore.
type RouteGenerationStorePostgres struct{ db *pgxpool.Pool }

// NewRouteGenerationStore constructs the store.
func NewRouteGenerationStore(db *pgxpool.Pool) *RouteGenerationStorePostgres {
	return &RouteGenerationStorePostgres{db: db}
}

func (s *RouteGenerationStorePostgres) InsertExecution(ctx context.Context, e *domain.RouteGenerationExecution) error {
	const q = `
		INSERT INTO route_generation_executions (id, tenant_id, client_id, created_by, status)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING created_at, updated_at`
	var client any
	if e.ClientID != nil {
		client = *e.ClientID
	}
	st := string(e.Status)
	if st == "" {
		st = string(domain.RouteGenerationExecutionPending)
	}
	return s.db.QueryRow(ctx, q, e.ID, e.TenantID, client, e.CreatedBy, st).Scan(&e.CreatedAt, &e.UpdatedAt)
}

func (s *RouteGenerationStorePostgres) InsertLink(ctx context.Context, tenantID, executionID, routeID uuid.UUID) error {
	const q = `
		INSERT INTO route_generation_execution_routes (execution_id, route_id, link_status)
		SELECT $1, $2, 'pending'
		FROM route_generation_executions e
		WHERE e.id = $1 AND e.tenant_id = $3`
	tag, err := s.db.Exec(ctx, q, executionID, routeID, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &domain.RouteGenerationExecutionNotFoundError{}
	}
	return nil
}

func (s *RouteGenerationStorePostgres) ListExecutions(ctx context.Context, tenantID uuid.UUID, status *domain.RouteGenerationExecutionStatus, page, limit int) ([]domain.RouteGenerationExecution, int, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * limit

	args := []any{tenantID}
	wheres := "tenant_id = $1"
	argPos := 2
	if status != nil {
		wheres += fmt.Sprintf(" AND status = $%d", argPos)
		args = append(args, string(*status))
		argPos++
	}
	countQ := "SELECT COUNT(*)::int FROM route_generation_executions WHERE " + wheres
	var total int
	if err := s.db.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listQ := `
		SELECT id, tenant_id, client_id, created_by, status, created_at, updated_at
		FROM route_generation_executions WHERE ` + wheres + `
		ORDER BY created_at DESC, id DESC
		LIMIT $` + fmt.Sprint(argPos) + ` OFFSET $` + fmt.Sprint(argPos+1)
	args = append(args, limit, offset)
	rows, err := s.db.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []domain.RouteGenerationExecution
	for rows.Next() {
		var e domain.RouteGenerationExecution
		var clientID *uuid.UUID
		var st string
		if err := rows.Scan(&e.ID, &e.TenantID, &clientID, &e.CreatedBy, &st, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, 0, err
		}
		e.ClientID = clientID
		e.Status = domain.RouteGenerationExecutionStatus(st)
		out = append(out, e)
	}
	return out, total, rows.Err()
}

func scanExecution(row pgx.Row) (*domain.RouteGenerationExecution, error) {
	var e domain.RouteGenerationExecution
	var clientID *uuid.UUID
	var st string
	if err := row.Scan(&e.ID, &e.TenantID, &clientID, &e.CreatedBy, &st, &e.CreatedAt, &e.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &domain.RouteGenerationExecutionNotFoundError{}
		}
		return nil, err
	}
	e.ClientID = clientID
	e.Status = domain.RouteGenerationExecutionStatus(st)
	return &e, nil
}

func (s *RouteGenerationStorePostgres) GetExecution(ctx context.Context, tenantID, executionID uuid.UUID) (*domain.RouteGenerationExecution, error) {
	const q = `
		SELECT id, tenant_id, client_id, created_by, status, created_at, updated_at
		FROM route_generation_executions WHERE tenant_id = $1 AND id = $2`
	return scanExecution(s.db.QueryRow(ctx, q, tenantID, executionID))
}

func (s *RouteGenerationStorePostgres) ListLinksByExecution(ctx context.Context, tenantID, executionID uuid.UUID) ([]domain.RouteGenerationRouteLink, error) {
	const q = `
		SELECT r.execution_id, r.route_id, r.link_status, r.created_at, r.updated_at
		FROM route_generation_execution_routes r
		INNER JOIN route_generation_executions e ON e.id = r.execution_id AND e.tenant_id = $1
		WHERE r.execution_id = $2
		ORDER BY r.created_at ASC, r.route_id ASC`
	rows, err := s.db.Query(ctx, q, tenantID, executionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RouteGenerationRouteLink
	for rows.Next() {
		var lk domain.RouteGenerationRouteLink
		var st string
		if err := rows.Scan(&lk.ExecutionID, &lk.RouteID, &st, &lk.CreatedAt, &lk.UpdatedAt); err != nil {
			return nil, err
		}
		lk.LinkStatus = domain.RouteGenerationLinkStatus(st)
		out = append(out, lk)
	}
	return out, rows.Err()
}

func (s *RouteGenerationStorePostgres) UpdateLinkStatus(ctx context.Context, tenantID, executionID, routeID uuid.UUID, status domain.RouteGenerationLinkStatus) error {
	const q = `
		UPDATE route_generation_execution_routes r
		SET link_status = $4, updated_at = now()
		FROM route_generation_executions e
		WHERE r.execution_id = $1 AND r.route_id = $2 AND r.execution_id = e.id AND e.tenant_id = $3`
	tag, err := s.db.Exec(ctx, q, executionID, routeID, tenantID, string(status))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &domain.RouteGenerationExecutionNotFoundError{}
	}
	return nil
}

func (s *RouteGenerationStorePostgres) SetExecutionStatus(ctx context.Context, tenantID, executionID uuid.UUID, status domain.RouteGenerationExecutionStatus) error {
	const q = `UPDATE route_generation_executions SET status = $3, updated_at = now() WHERE tenant_id = $1 AND id = $2`
	cmd, err := s.db.Exec(ctx, q, tenantID, executionID, string(status))
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return &domain.RouteGenerationExecutionNotFoundError{}
	}
	return nil
}

func (s *RouteGenerationStorePostgres) CountPendingLinks(ctx context.Context, tenantID, executionID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(*)::int
		FROM route_generation_execution_routes r
		INNER JOIN route_generation_executions e ON e.id = r.execution_id AND e.tenant_id = $1
		WHERE r.execution_id = $2 AND r.link_status = 'pending'`
	var n int
	err := s.db.QueryRow(ctx, q, tenantID, executionID).Scan(&n)
	return n, err
}

// PendingExecutionForRoute returns execution id when the route has a pending link in a pending execution.
func (s *RouteGenerationStorePostgres) PendingExecutionForRoute(ctx context.Context, tenantID, routeID uuid.UUID) (uuid.UUID, error) {
	const q = `
		SELECT r.execution_id
		FROM route_generation_execution_routes r
		INNER JOIN route_generation_executions e ON e.id = r.execution_id AND e.tenant_id = $1
		WHERE r.route_id = $2 AND r.link_status = 'pending' AND e.status = 'pending'
		LIMIT 1`
	var id uuid.UUID
	err := s.db.QueryRow(ctx, q, tenantID, routeID).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, &domain.RouteProposalStateError{}
		}
		return uuid.Nil, err
	}
	return id, nil
}

var _ domain.RouteGenerationStore = (*RouteGenerationStorePostgres)(nil)
