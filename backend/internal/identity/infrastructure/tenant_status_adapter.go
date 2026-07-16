package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TenantStatusAdapter reads tenant status from the tenants table without
// importing the tenant bounded context (dependency inversion).
type TenantStatusAdapter struct {
	db *pgxpool.Pool
}

func NewTenantStatusAdapter(db *pgxpool.Pool) *TenantStatusAdapter {
	return &TenantStatusAdapter{db: db}
}

func (a *TenantStatusAdapter) GetTenantStatus(ctx context.Context, tenantID uuid.UUID) (string, error) {
	const q = `SELECT status FROM tenants WHERE id = $1`
	var status string
	if err := a.db.QueryRow(ctx, q, tenantID).Scan(&status); err != nil {
		return "", err
	}
	return status, nil
}
