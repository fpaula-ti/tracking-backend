package infrastructure

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

// IbgeMunicipioRepositoryPostgres implements domain.IbgeMunicipioRepository with parameterized SQL only.
type IbgeMunicipioRepositoryPostgres struct {
	db *pgxpool.Pool
}

// NewIbgeMunicipioRepository creates an IbgeMunicipioRepositoryPostgres.
func NewIbgeMunicipioRepository(db *pgxpool.Pool) *IbgeMunicipioRepositoryPostgres {
	return &IbgeMunicipioRepositoryPostgres{db: db}
}

// ListByUF implements domain.IbgeMunicipioRepository.
func (r *IbgeMunicipioRepositoryPostgres) ListByUF(ctx context.Context, uf string) ([]domain.IbgeMunicipio, error) {
	const q = `
		SELECT codigo_ibge, uf, nome
		FROM ibge_municipios
		WHERE uf = $1
		ORDER BY nome ASC`

	rows, err := r.db.Query(ctx, q, uf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.IbgeMunicipio
	for rows.Next() {
		var m domain.IbgeMunicipio
		if err := rows.Scan(&m.CodigoIBGE, &m.UF, &m.Nome); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Exists implements domain.IbgeMunicipioRepository.
func (r *IbgeMunicipioRepositoryPostgres) Exists(ctx context.Context, codigo int) (bool, error) {
	const q = `SELECT EXISTS (SELECT 1 FROM ibge_municipios WHERE codigo_ibge = $1)`
	var ok bool
	if err := r.db.QueryRow(ctx, q, codigo).Scan(&ok); err != nil {
		return false, err
	}
	return ok, nil
}
