package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
)

// Repository implements auditdomain.Repository with pgx (SQL mirrors db/queries/audit.sql).
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) poolOrErr() (*pgxpool.Pool, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("nil audit repository")
	}
	return r.pool, nil
}

func (r *Repository) Insert(ctx context.Context, ev auditdomain.Event) (uuid.UUID, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return uuid.Nil, err
	}
	var tenant any
	if ev.TenantID != nil {
		tenant = *ev.TenantID
	} else {
		tenant = nil
	}
	var entity any
	if ev.EntityID != nil {
		entity = *ev.EntityID
	} else {
		entity = nil
	}
	var corr any
	if ev.CorrelationID != "" {
		corr = ev.CorrelationID
	}
	var ip any
	if ev.IPUA != "" {
		ip = ev.IPUA
	}
	var tr any
	if ev.TraceID != "" {
		tr = ev.TraceID
	}
	var id uuid.UUID
	row := pool.QueryRow(ctx, `
		INSERT INTO audit_logs (
			tenant_id, actor_user_id, actor_role, action, entity_type, entity_id,
			diff_json, correlation_id, ip_ua, trace_id
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10
		)
		RETURNING id
	`, tenant, ev.ActorUserID, ev.ActorRole, ev.Action, ev.EntityType, entity, ev.DiffJSON, corr, ip, tr)
	if err := row.Scan(&id); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (auditdomain.AuditLog, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return auditdomain.AuditLog{}, err
	}
	row := pool.QueryRow(ctx, `
		SELECT id, ts, tenant_id, actor_user_id, actor_role, action, entity_type, entity_id,
			diff_json::text, correlation_id, ip_ua, trace_id
		FROM audit_logs WHERE id = $1
	`, id)
	return scanAuditLog(row)
}

func (r *Repository) List(ctx context.Context, f auditdomain.ListFilter, page, perPage int) ([]auditdomain.AuditLog, int64, error) {
	pool, err := r.poolOrErr()
	if err != nil {
		return nil, 0, err
	}
	var clauses []string
	var args []any
	n := 1
	if f.ScopeTenantID != nil {
		clauses = append(clauses, fmt.Sprintf("tenant_id = $%d", n))
		args = append(args, *f.ScopeTenantID)
		n++
	}
	if f.FilterTenantID != nil {
		clauses = append(clauses, fmt.Sprintf("tenant_id = $%d", n))
		args = append(args, *f.FilterTenantID)
		n++
	}
	if f.EntityType != nil && strings.TrimSpace(*f.EntityType) != "" {
		clauses = append(clauses, fmt.Sprintf("entity_type = $%d", n))
		args = append(args, strings.TrimSpace(*f.EntityType))
		n++
	}
	if f.Action != nil && strings.TrimSpace(*f.Action) != "" {
		clauses = append(clauses, fmt.Sprintf("action = $%d", n))
		args = append(args, strings.TrimSpace(*f.Action))
		n++
	}
	if f.ActorUserID != nil {
		clauses = append(clauses, fmt.Sprintf("actor_user_id = $%d", n))
		args = append(args, *f.ActorUserID)
		n++
	}
	if f.FromTS != nil {
		clauses = append(clauses, fmt.Sprintf("ts >= $%d", n))
		args = append(args, *f.FromTS)
		n++
	}
	if f.ToTS != nil {
		clauses = append(clauses, fmt.Sprintf("ts <= $%d", n))
		args = append(args, *f.ToTS)
		n++
	}
	where := ""
	if len(clauses) > 0 {
		where = "WHERE " + strings.Join(clauses, " AND ")
	}
	countSQL := "SELECT count(*)::bigint FROM audit_logs " + where
	var total int64
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * perPage
	listSQL := `
		SELECT id, ts, tenant_id, actor_user_id, actor_role, action, entity_type, entity_id,
			diff_json::text, correlation_id, ip_ua, trace_id
		FROM audit_logs ` + where + `
		ORDER BY ts DESC
		LIMIT $` + fmt.Sprint(n) + ` OFFSET $` + fmt.Sprint(n+1)
	args = append(args, perPage, offset)
	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []auditdomain.AuditLog
	for rows.Next() {
		al, err := scanAuditLog(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, al)
	}
	return out, total, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAuditLog(row rowScanner) (auditdomain.AuditLog, error) {
	var (
		al           auditdomain.AuditLog
		tenant       *uuid.UUID
		entity       *uuid.UUID
		diffText     string
		corr, ip, tr *string
	)
	if err := row.Scan(
		&al.ID, &al.TS, &tenant, &al.ActorUserID, &al.ActorRole, &al.Action, &al.EntityType, &entity,
		&diffText, &corr, &ip, &tr,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auditdomain.AuditLog{}, auditdomain.ErrAuditLogNotFound
		}
		return auditdomain.AuditLog{}, err
	}
	al.TenantID = tenant
	al.EntityID = entity
	al.DiffJSON = json.RawMessage(diffText)
	al.CorrelationID = corr
	al.IPUA = ip
	al.TraceID = tr
	return al, nil
}
