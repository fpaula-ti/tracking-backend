package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

func TestValidateMandatoryTenantFields_OK(t *testing.T) {
	doc, err := domain.ValidateMandatoryTenantFields(
		"Acme", "Acme Ltda", "11222333000181",
		"Av. Paulista, 1000, São Paulo, SP",
		-23.55, -46.63,
	)
	require.NoError(t, err)
	assert.Equal(t, "11222333000181", doc)
}

func TestValidateMandatoryTenantFields_EmptyDestinationAddress(t *testing.T) {
	_, err := domain.ValidateMandatoryTenantFields(
		"Acme", "Acme Ltda", "11222333000181", " ", -23.55, -46.63,
	)
	require.Error(t, err)
	var val *domain.ValidationError
	require.ErrorAs(t, err, &val)
	assert.Equal(t, "destination_address", val.Field)
}

func TestValidateMandatoryTenantFields_InvalidLat(t *testing.T) {
	_, err := domain.ValidateMandatoryTenantFields(
		"Acme", "Acme Ltda", "11222333000181",
		"Av. Paulista, 1000, São Paulo, SP",
		91, -46.63,
	)
	require.Error(t, err)
	var val *domain.ValidationError
	require.ErrorAs(t, err, &val)
	assert.Equal(t, "destination_lat", val.Field)
}

func TestValidateTenantDestinationUpdate_InvalidLng(t *testing.T) {
	err := domain.ValidateTenantDestinationUpdate(
		"Acme", "Acme Ltda",
		"Av. Paulista, 1000, São Paulo, SP",
		-23.55, 200,
	)
	require.Error(t, err)
	var val *domain.ValidationError
	require.ErrorAs(t, err, &val)
	assert.Equal(t, "destination_lng", val.Field)
}
