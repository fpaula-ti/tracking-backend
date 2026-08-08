package domain_test

import (
	"testing"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateTenantAddress_OK(t *testing.T) {
	errs := domain.ValidateTenantAddress("São Paulo", "sp")
	assert.Empty(t, errs)
}

func TestValidateTenantAddress_EmptyCity(t *testing.T) {
	errs := domain.ValidateTenantAddress("", "SP")
	if assert.Len(t, errs, 1) {
		assert.Equal(t, "address_city", errs[0].Field)
	}
}

func TestValidateTenantAddress_InvalidUF(t *testing.T) {
	errs := domain.ValidateTenantAddress("Manaus", "XX")
	require.NotEmpty(t, errs)
	assert.Equal(t, "address_state", errs[0].Field)
}
