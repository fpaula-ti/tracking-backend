package infrastructure

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// ContractMotorReaderPostgres implements domain.ContractMotorReader.
type ContractMotorReaderPostgres struct{ db *pgxpool.Pool }

// NewContractMotorReader constructs the reader.
func NewContractMotorReader(db *pgxpool.Pool) *ContractMotorReaderPostgres {
	return &ContractMotorReaderPostgres{db: db}
}

// GetActiveContractForTenant returns motor constraints without revenue contracts (fork: capacity-only).
func (r *ContractMotorReaderPostgres) GetActiveContractForTenant(ctx context.Context, tenantID uuid.UUID) (*domain.MotorContractInfo, error) {
	_ = ctx
	_ = tenantID
	return &domain.MotorContractInfo{Modality: "fixed_route"}, nil
}

var _ domain.ContractMotorReader = (*ContractMotorReaderPostgres)(nil)
