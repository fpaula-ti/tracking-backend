package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/carrier/domain"
)

func TestCarrierStatus_Valid(t *testing.T) {
	assert.True(t, domain.CarrierStatusActive.Valid())
	assert.True(t, domain.CarrierStatusInactive.Valid())
	assert.False(t, domain.CarrierStatus("blocked").Valid())
}

func TestParseDocument_ValidCNPJ(t *testing.T) {
	doc, err := domain.ParseDocument("11.222.333/0001-81")
	require.NoError(t, err)
	assert.Equal(t, "11222333000181", doc)
}

func TestParseDocument_InvalidCNPJ(t *testing.T) {
	_, err := domain.ParseDocument("123")
	require.Error(t, err)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "document", ve.Field)
}

func TestNormalizePhone(t *testing.T) {
	phone, err := domain.NormalizePhone("11987654321")
	require.NoError(t, err)
	assert.Equal(t, "5511987654321", phone)
}

func TestNormalizePhone_Required(t *testing.T) {
	_, err := domain.NormalizePhone("")
	require.Error(t, err)
}

func TestValidateContractParams(t *testing.T) {
	require.NoError(t, domain.ValidateContractParams(2, 44, 10, "150000.50"))
	require.Error(t, domain.ValidateContractParams(0, 44, 10, "100"))
	require.Error(t, domain.ValidateContractParams(1, 0, 10, "100"))
	require.Error(t, domain.ValidateContractParams(1, 44, 0, "100"))
	require.Error(t, domain.ValidateContractParams(1, 44, 10, "-1"))
}

func TestValidateCreateFields_Success(t *testing.T) {
	doc, phone, value, currency, email, err := domain.ValidateCreateFields(
		"Trans ABC", "Trans ABC LTDA", "11222333000181", "Maria",
		"11987654321", "contato@abc.com",
		3, 44, 12, "250000", "brl",
	)
	require.NoError(t, err)
	assert.Equal(t, "11222333000181", doc)
	assert.Equal(t, "5511987654321", phone)
	assert.Equal(t, "250000.00", value)
	assert.Equal(t, "BRL", currency)
	require.NotNil(t, email)
	assert.Equal(t, "contato@abc.com", *email)
}

func TestNormalizeOptionalEmail_Empty(t *testing.T) {
	email, err := domain.NormalizeOptionalEmail("")
	require.NoError(t, err)
	assert.Nil(t, email)
}

func TestNormalizeOptionalEmail_Invalid(t *testing.T) {
	_, err := domain.NormalizeOptionalEmail("not-an-email")
	require.Error(t, err)
}

func TestValidateCurrency_Invalid(t *testing.T) {
	require.Error(t, domain.ValidateCurrency("BR"))
}

func TestFormatContractValue(t *testing.T) {
	val, err := domain.FormatContractValue("1234.5")
	require.NoError(t, err)
	assert.Equal(t, "1234.50", val)
}

func TestFormatContractValue_Invalid(t *testing.T) {
	_, err := domain.FormatContractValue("abc")
	require.Error(t, err)
}

func TestValidateCreateFields_MissingName(t *testing.T) {
	_, _, _, _, _, err := domain.ValidateCreateFields(
		"", "Legal", "11222333000181", "Contact", "11987654321", "",
		1, 44, 1, "100", "BRL",
	)
	require.Error(t, err)
}

func TestValidateCreateFields_InvalidPhone(t *testing.T) {
	_, _, _, _, _, err := domain.ValidateCreateFields(
		"Name", "Legal", "11222333000181", "Contact", "123", "",
		1, 44, 1, "100", "BRL",
	)
	require.Error(t, err)
}

func TestNormalizeCurrency_Default(t *testing.T) {
	assert.Equal(t, "BRL", domain.NormalizeCurrency(""))
}
