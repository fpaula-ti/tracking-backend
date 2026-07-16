-- Module 20 — queries espelhando internal/audit/infrastructure/repository.go (sqlc-ready).
-- name: InsertAuditLog :one
INSERT INTO audit_logs (
    tenant_id, actor_user_id, actor_role, action, entity_type, entity_id,
    diff_json, correlation_id, ip_ua, trace_id
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7::jsonb, $8, $9, $10
)
RETURNING id, ts, tenant_id, actor_user_id, actor_role, action, entity_type, entity_id,
    diff_json::text, correlation_id, ip_ua, trace_id;
