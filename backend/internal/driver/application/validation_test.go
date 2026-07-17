package application

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateCPF(t *testing.T) {
	require.NoError(t, ValidateCPF("52998224725"))
	require.NoError(t, ValidateCPF("529.982.247-25"))
	require.Error(t, ValidateCPF("123"))
	require.Error(t, ValidateCPF(""))
}

func TestValidateEmail(t *testing.T) {
	require.NoError(t, ValidateEmail("driver@test.com"))
	require.Error(t, ValidateEmail(""))
	require.Error(t, ValidateEmail("not-an-email"))
}

func TestValidateDriverPhone(t *testing.T) {
	phone, err := ValidateDriverPhone("11987654321")
	require.NoError(t, err)
	require.Equal(t, "5511987654321", phone)

	_, err = ValidateDriverPhone("")
	require.Error(t, err)

	_, err = ValidateDriverPhone("123")
	require.Error(t, err)
}
