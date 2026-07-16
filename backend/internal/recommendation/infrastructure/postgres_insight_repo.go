package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

// InsightRepositoryPostgres persists recommendation insights (SQL mirrors db/queries/recommendation.sql).
type InsightRepositoryPostgres struct {
	pool *pgxpool.Pool
}

func NewInsightRepository(pool *pgxpool.Pool) *InsightRepositoryPostgres {
	return &InsightRepositoryPostgres{pool: pool}
}

func (r *InsightRepositoryPostgres) poolOrErr() (*pgxpool.Pool, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil insight repository")
	}
	return r.pool, nil
}

func (r *InsightRepositoryPostgres) ListActive(ctx context.Context, tenantID uuid.UUID, f domain.InsightFilter) ([]domain.Insight, int64, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, 0, err
	}
	page := f.Page
	if page <= 0 {
		page = 1
	}
	perPage := f.PerPage
	if perPage <= 0 {
		perPage = 25
	}
	offset := (page - 1) * perPage

	insightType := ""
	if f.InsightType != nil {
		insightType = string(*f.InsightType)
	}
	severity := ""
	if f.Severity != nil {
		severity = string(*f.Severity)
	}

	if f.IncludeDismissed {
		var total int64
		if err := pool.QueryRow(ctx, `
			SELECT count(*)::bigint
			FROM recommendation_insights i
			WHERE i.tenant_id = $1
			  AND ($2::text IS NULL OR $2 = '' OR i.insight_type = $2)
			  AND ($3::text IS NULL OR $3 = '' OR i.severity = $3)
		`, tenantID, insightType, severity).Scan(&total); err != nil {
			return nil, 0, err
		}
		rows, err := pool.Query(ctx, `
			SELECT
				i.id, i.tenant_id, i.insight_type, i.severity, i.title, i.summary, i.context,
				i.related_route_ids, i.estimated_impact_score, i.valid_from, i.valid_until,
				i.dismissed_at, i.dismissed_by, i.snooze_until, i.snoozed_by,
				i.batch_job_id, i.created_at
			FROM recommendation_insights i
			WHERE i.tenant_id = $1
			  AND ($2::text IS NULL OR $2 = '' OR i.insight_type = $2)
			  AND ($3::text IS NULL OR $3 = '' OR i.severity = $3)
			ORDER BY i.estimated_impact_score DESC NULLS LAST, i.created_at DESC
			LIMIT $4 OFFSET $5
		`, tenantID, insightType, severity, perPage, offset)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		return scanInsightRows(rows, total)
	}

	activeFilter := `
		AND i.dismissed_at IS NULL
		AND i.valid_until > now()
		AND (i.snooze_until IS NULL OR i.snooze_until < now())
		AND NOT EXISTS (
			SELECT 1 FROM recommendation_snoozes rs
			WHERE rs.tenant_id = i.tenant_id
			  AND rs.insight_type = i.insight_type
			  AND rs.route_id = ANY(i.related_route_ids)
			  AND rs.snooze_until > now()
		)
	`

	countSQL := fmt.Sprintf(`
		SELECT count(*)::bigint
		FROM recommendation_insights i
		WHERE i.tenant_id = $1
		  AND ($2::text IS NULL OR $2 = '' OR i.insight_type = $2)
		  AND ($3::text IS NULL OR $3 = '' OR i.severity = $3)
		  %s
	`, activeFilter)

	var total int64
	if err := pool.QueryRow(ctx, countSQL, tenantID, insightType, severity).Scan(&total); err != nil {
		return nil, 0, err
	}

	listSQL := fmt.Sprintf(`
		SELECT
			i.id, i.tenant_id, i.insight_type, i.severity, i.title, i.summary, i.context,
			i.related_route_ids, i.estimated_impact_score, i.valid_from, i.valid_until,
			i.dismissed_at, i.dismissed_by, i.snooze_until, i.snoozed_by,
			i.batch_job_id, i.created_at
		FROM recommendation_insights i
		WHERE i.tenant_id = $1
		  AND ($2::text IS NULL OR $2 = '' OR i.insight_type = $2)
		  AND ($3::text IS NULL OR $3 = '' OR i.severity = $3)
		  %s
		ORDER BY i.estimated_impact_score DESC NULLS LAST, i.created_at DESC
		LIMIT $4 OFFSET $5
	`, activeFilter)

	rows, err := pool.Query(ctx, listSQL, tenantID, insightType, severity, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	return scanInsightRows(rows, total)
}

func scanInsightRows(rows pgx.Rows, total int64) ([]domain.Insight, int64, error) {
	var items []domain.Insight
	for rows.Next() {
		ins, err := scanInsight(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, ins)
	}
	return items, total, rows.Err()
}

func (r *InsightRepositoryPostgres) GetByID(ctx context.Context, tenantID, id uuid.UUID) (domain.Insight, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return domain.Insight{}, err
	}
	row := pool.QueryRow(ctx, `
		SELECT
			i.id, i.tenant_id, i.insight_type, i.severity, i.title, i.summary, i.context,
			i.related_route_ids, i.estimated_impact_score, i.valid_from, i.valid_until,
			i.dismissed_at, i.dismissed_by, i.snooze_until, i.snoozed_by,
			i.batch_job_id, i.created_at
		FROM recommendation_insights i
		WHERE i.tenant_id = $1 AND i.id = $2
	`, tenantID, id)
	ins, err := scanInsight(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Insight{}, domain.ErrInsightNotFound
		}
		return domain.Insight{}, err
	}
	return ins, nil
}

func (r *InsightRepositoryPostgres) InsertBatch(ctx context.Context, insights []domain.Insight) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	if len(insights) == 0 {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, ins := range insights {
		routeIDs := domain.SortRouteIDs(ins.RelatedRouteIDs)
		var impact *float64
		if ins.EstimatedImpactScore != nil {
			impact = ins.EstimatedImpactScore
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO recommendation_insights (
				id, tenant_id, insight_type, severity, title, summary, context,
				related_route_ids, estimated_impact_score, valid_from, valid_until,
				dismissed_at, dismissed_by, snooze_until, snoozed_by, batch_job_id
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7::jsonb,
				$8::uuid[], $9, $10, $11,
				$12, $13, $14, $15, $16
			)
		`, ins.ID, ins.TenantID, string(ins.InsightType), string(ins.Severity),
			ins.Title, ins.Summary, ins.Context, routeIDs, impact,
			ins.ValidFrom, ins.ValidUntil,
			ins.DismissedAt, ins.DismissedBy, ins.SnoozeUntil, ins.SnoozedBy, ins.BatchJobID)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *InsightRepositoryPostgres) Dismiss(ctx context.Context, tenantID, id, userID uuid.UUID, note string) (domain.Insight, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return domain.Insight{}, err
	}
	existing, err := r.GetByID(ctx, tenantID, id)
	if err != nil {
		return domain.Insight{}, err
	}
	ctxJSON := domain.MergeDismissNote(existing.Context, note)
	row := pool.QueryRow(ctx, `
		UPDATE recommendation_insights
		SET dismissed_at = now(), dismissed_by = $3, context = $4::jsonb
		WHERE tenant_id = $1 AND id = $2
		RETURNING
			id, tenant_id, insight_type, severity, title, summary, context,
			related_route_ids, estimated_impact_score, valid_from, valid_until,
			dismissed_at, dismissed_by, snooze_until, snoozed_by,
			batch_job_id, created_at
	`, tenantID, id, userID, ctxJSON)
	ins, err := scanInsight(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Insight{}, domain.ErrInsightNotFound
		}
		return domain.Insight{}, err
	}
	return ins, nil
}

func (r *InsightRepositoryPostgres) Snooze(ctx context.Context, tenantID, id uuid.UUID, until time.Time, userID uuid.UUID) (domain.Insight, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return domain.Insight{}, err
	}
	row := pool.QueryRow(ctx, `
		UPDATE recommendation_insights
		SET snooze_until = $3, snoozed_by = $4
		WHERE tenant_id = $1 AND id = $2
		RETURNING
			id, tenant_id, insight_type, severity, title, summary, context,
			related_route_ids, estimated_impact_score, valid_from, valid_until,
			dismissed_at, dismissed_by, snooze_until, snoozed_by,
			batch_job_id, created_at
	`, tenantID, id, until, userID)
	ins, err := scanInsight(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Insight{}, domain.ErrInsightNotFound
		}
		return domain.Insight{}, err
	}
	return ins, nil
}

func (r *InsightRepositoryPostgres) UpsertTypeRouteSnooze(ctx context.Context, s domain.TypeRouteSnooze) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO recommendation_snoozes (id, tenant_id, insight_type, route_id, snooze_until, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant_id, insight_type, route_id) DO UPDATE
		SET snooze_until = EXCLUDED.snooze_until, created_by = EXCLUDED.created_by, created_at = now()
	`, s.ID, s.TenantID, string(s.InsightType), s.RouteID, s.SnoozeUntil, s.CreatedBy)
	return err
}

func (r *InsightRepositoryPostgres) ActiveTypeRouteSnoozes(ctx context.Context, tenantID uuid.UUID) ([]domain.TypeRouteSnooze, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT id, tenant_id, insight_type, route_id, snooze_until, created_by, created_at
		FROM recommendation_snoozes
		WHERE tenant_id = $1 AND snooze_until > now()
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.TypeRouteSnooze
	for rows.Next() {
		var s domain.TypeRouteSnooze
		var typ string
		if err := rows.Scan(&s.ID, &s.TenantID, &typ, &s.RouteID, &s.SnoozeUntil, &s.CreatedBy, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.InsightType = domain.InsightType(typ)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *InsightRepositoryPostgres) CarryForwardState(ctx context.Context, tenantID uuid.UUID, candidates []domain.Insight) error {
	pool, err := r.poolOrErr()
	if err != nil {
		return err
	}
	for i := range candidates {
		sorted := domain.SortRouteIDs(candidates[i].RelatedRouteIDs)
		row := pool.QueryRow(ctx, `
			SELECT dismissed_at, dismissed_by, snooze_until, snoozed_by
			FROM recommendation_insights
			WHERE tenant_id = $1
			  AND insight_type = $2
			  AND related_route_ids = $3::uuid[]
			  AND (dismissed_at IS NOT NULL OR (snooze_until IS NOT NULL AND snooze_until > now()))
			ORDER BY created_at DESC
			LIMIT 1
		`, tenantID, string(candidates[i].InsightType), sorted)
		var dismissedAt, snoozeUntil *time.Time
		var dismissedBy, snoozedBy *uuid.UUID
		err := row.Scan(&dismissedAt, &dismissedBy, &snoozeUntil, &snoozedBy)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return err
		}
		candidates[i].DismissedAt = dismissedAt
		candidates[i].DismissedBy = dismissedBy
		candidates[i].SnoozeUntil = snoozeUntil
		candidates[i].SnoozedBy = snoozedBy
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanInsight(row rowScanner) (domain.Insight, error) {
	var ins domain.Insight
	var insightType, severity string
	var impact *float64
	var routeIDs []uuid.UUID
	err := row.Scan(
		&ins.ID, &ins.TenantID, &insightType, &severity, &ins.Title, &ins.Summary, &ins.Context,
		&routeIDs, &impact, &ins.ValidFrom, &ins.ValidUntil,
		&ins.DismissedAt, &ins.DismissedBy, &ins.SnoozeUntil, &ins.SnoozedBy,
		&ins.BatchJobID, &ins.CreatedAt,
	)
	if err != nil {
		return domain.Insight{}, err
	}
	ins.InsightType = domain.InsightType(insightType)
	ins.Severity = domain.Severity(severity)
	ins.RelatedRouteIDs = routeIDs
	ins.EstimatedImpactScore = impact
	return ins, nil
}

var _ domain.InsightRepository = (*InsightRepositoryPostgres)(nil)
