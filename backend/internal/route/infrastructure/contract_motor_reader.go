package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ContractMotorReaderPostgres implements domain.ContractMotorReader.
type ContractMotorReaderPostgres struct{ db *pgxpool.Pool }

// NewContractMotorReader constructs the reader.
func NewContractMotorReader(db *pgxpool.Pool) *ContractMotorReaderPostgres {
	return &ContractMotorReaderPostgres{db: db}
}

// GetCarrierMotorInfo returns closed-contract constraints from carriers (module 03).
func (r *ContractMotorReaderPostgres) GetCarrierMotorInfo(ctx context.Context, tenantID, carrierID uuid.UUID) (*domain.MotorContractInfo, error) {
	const q = `
		SELECT contract_routes_count, status
		FROM carriers
		WHERE tenant_id = $1 AND id = $2`
	var routeCount int
	var status string
	if err := r.db.QueryRow(ctx, q, tenantID, carrierID).Scan(&routeCount, &status); err != nil {
		if err == pgx.ErrNoRows {
			return nil, &domain.CarrierNotFoundError{}
		}
		return nil, err
	}
	if status != "active" {
		return nil, &domain.CarrierInactiveError{}
	}
	info := &domain.MotorContractInfo{ContractedRouteCount: routeCount}
	if routeCount > 0 {
		info.Modality = "closed_contract"
	} else {
		info.Modality = "open"
	}
	return info, nil
}

var _ domain.ContractMotorReader = (*ContractMotorReaderPostgres)(nil)
