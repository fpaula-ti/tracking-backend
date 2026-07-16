package domain

import "context"

// IbgeMunicipio is one row from the reference table ibge_municipios.
type IbgeMunicipio struct {
	CodigoIBGE int
	UF         string
	Nome       string
}

// IbgeMunicipioRepository reads IBGE reference data (no tenant_id — global catalogue).
type IbgeMunicipioRepository interface {
	// ListByUF returns municipalities for a valid 2-letter UF (caller must validate UF first).
	ListByUF(ctx context.Context, uf string) ([]IbgeMunicipio, error)
	// Exists reports whether codigo_ibge exists in ibge_municipios.
	Exists(ctx context.Context, codigo int) (bool, error)
}
