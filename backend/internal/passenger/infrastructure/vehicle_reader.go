package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

// VehicleReaderPostgres implements domain.VehicleReader.
type VehicleReaderPostgres struct{ db *pgxpool.Pool }

func NewVehicleReader(db *pgxpool.Pool) *VehicleReaderPostgres { return &VehicleReaderPostgres{db: db} }

func (r *VehicleReaderPostgres) GetPassengerCapacity(ctx context.Context, tenantID, vehicleID uuid.UUID) (int, error) {
	const q = `SELECT passenger_capacity FROM vehicles WHERE tenant_id = $1 AND id = $2`
	var c int
	if err := r.db.QueryRow(ctx, q, tenantID, vehicleID).Scan(&c); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, fmt.Errorf("vehicle not found for tenant")
		}
		return 0, err
	}
	return c, nil
}

var _ domain.VehicleReader = (*VehicleReaderPostgres)(nil)
