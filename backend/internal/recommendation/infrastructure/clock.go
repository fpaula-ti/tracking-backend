package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type realClock struct{}

func NewClock() realClock { return realClock{} }

func (realClock) Now() time.Time { return time.Now().UTC() }

var _ interface{ Now() time.Time } = realClock{}

// TenantListerPostgres lists active tenants for batch jobs.
type TenantListerPostgres struct {
	pool *pgxpool.Pool
}

func NewTenantLister(pool *pgxpool.Pool) *TenantListerPostgres {
	return &TenantListerPostgres{pool: pool}
}

func (t *TenantListerPostgres) ActiveTenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	if t == nil || t.pool == nil {
		return nil, errors.New("nil tenant lister")
	}
	rows, err := t.pool.Query(ctx, `SELECT id FROM tenants WHERE status = 'active' ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
