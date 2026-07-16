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

// GetActiveContractForClient returns motor constraints without revenue contracts (fork: capacity-only).
func (r *ContractMotorReaderPostgres) GetActiveContractForClient(ctx context.Context, tenantID, clientID uuid.UUID) (*domain.MotorContractInfo, error) {
	_ = ctx
	_ = tenantID
	_ = clientID
	return &domain.MotorContractInfo{Modality: "fixed_route"}, nil
}

var _ domain.ContractMotorReader = (*ContractMotorReaderPostgres)(nil)
