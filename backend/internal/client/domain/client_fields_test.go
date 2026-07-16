package domain

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// valid test CNPJ (14 digits, valid check digits).
const testCNPJ = "11222333000181"

func TestRevenueContractModality_IsMVPSupported_PilotClosedContractOnly(t *testing.T) {
	assert.True(t, ModalityClosedContract.IsMVPSupported())
	assert.False(t, ModalityFixedRoute.IsMVPSupported())
	assert.False(t, ModalityPerPassenger.IsMVPSupported())
	assert.False(t, ModalityPerKm.IsMVPSupported())
}

func TestValidateMandatoryClientFields_OK(t *testing.T) {
	doc, zip, err := ValidateMandatoryClientFields(
		"Fábrica SP", "Razão LTDA", testCNPJ,
		"Rua Industrial", "100", "Distrito Industrial", "São Paulo", "SP", "01310-100",
		-23.5505, -46.6333,
	)
	require.NoError(t, err)
	assert.Equal(t, testCNPJ, doc)
	assert.Equal(t, "01310100", zip)
}

func TestValidateMandatoryClientFields_LegalNameTooShort(t *testing.T) {
	_, _, err := ValidateMandatoryClientFields(
		"Fábrica SP", "X", testCNPJ,
		"Rua Industrial", "100", "Distrito Industrial", "São Paulo", "SP", "01310100",
		-23.5505, -46.6333,
	)
	require.Error(t, err)
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "legal_name", ve.Field)
}

func TestValidateMandatoryClientFields_MissingDocument(t *testing.T) {
	_, _, err := ValidateMandatoryClientFields(
		"Fábrica SP", "Razão LTDA", "",
		"Rua Industrial", "100", "Distrito Industrial", "São Paulo", "SP", "01310100",
		-23.5505, -46.6333,
	)
	require.Error(t, err)
}

func TestValidateMandatoryClientFields_InvalidCEP(t *testing.T) {
	_, _, err := ValidateMandatoryClientFields(
		"Fábrica SP", "Razão LTDA", testCNPJ,
		"Rua Industrial", "100", "Distrito Industrial", "São Paulo", "SP", "013101",
		-23.5505, -46.6333,
	)
	require.Error(t, err)
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "address_zip", ve.Field)
}

func TestValidateMandatoryClientFields_MissingAddressNumber(t *testing.T) {
	_, _, err := ValidateMandatoryClientFields(
		"Fábrica SP", "Razão LTDA", testCNPJ,
		"Rua Industrial", "", "Distrito Industrial", "São Paulo", "SP", "01310100",
		-23.5505, -46.6333,
	)
	require.Error(t, err)
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "address_number", ve.Field)
}

func TestNewClient_NormalizesDocumentAndCEP(t *testing.T) {
	tenantID := uuid.New()
	c, err := NewClient(
		tenantID,
		"Nome OK", "Razão SA", "11.222.333/0001-81", "fabrica-sp",
		"Rua X", "1", "", "Bairro Y", "Campinas", "SP", "13010-000",
		-22.9, -47.05,
		"",
		"11972346639",
	)
	require.NoError(t, err)
	assert.Equal(t, testCNPJ, c.Document)
	assert.Equal(t, "13010000", c.AddressZip)
	assert.Equal(t, "5511972346639", c.Phone)
	assert.Equal(t, "fabrica-sp", c.Slug)
}

func TestNewClient_RejectsInvalidSlug(t *testing.T) {
	tenantID := uuid.New()
	_, err := NewClient(
		tenantID,
		"Nome OK", "Razão SA", "11.222.333/0001-81", "Fabrica_SP!",
		"Rua X", "1", "", "Bairro Y", "Campinas", "SP", "13010-000",
		-22.9, -47.05,
		"",
		"11972346639",
	)
	require.Error(t, err)
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "slug", ve.Field)
}
