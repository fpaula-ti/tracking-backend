package domain_test

import (
	"testing"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
	"github.com/stretchr/testify/require"
)

func TestNormalizeBrazilPhone_Empty(t *testing.T) {
	out, err := domain.NormalizeBrazilPhone("")
	require.NoError(t, err)
	require.Equal(t, "", out)
	out, err = domain.NormalizeBrazilPhone("   ")
	require.NoError(t, err)
	require.Equal(t, "", out)
}

func TestNormalizeBrazilPhone_NationalMobile(t *testing.T) {
	out, err := domain.NormalizeBrazilPhone("11972346639")
	require.NoError(t, err)
	require.Equal(t, "5511972346639", out)
}

func TestNormalizeBrazilPhone_NationalLandline(t *testing.T) {
	out, err := domain.NormalizeBrazilPhone("1123456789")
	require.NoError(t, err)
	require.Equal(t, "551123456789", out)
}

func TestNormalizeBrazilPhone_WithCountryFormatting(t *testing.T) {
	out, err := domain.NormalizeBrazilPhone("+55 (11) 9 7234-6639")
	require.NoError(t, err)
	require.Equal(t, "5511972346639", out)
}

func TestNormalizeBrazilPhone_InvalidLength(t *testing.T) {
	_, err := domain.NormalizeBrazilPhone("119723")
	require.Error(t, err)
}

func TestNormalizeBrazilPhone_ElevenDigitsWithoutMobileNine(t *testing.T) {
	_, err := domain.NormalizeBrazilPhone("11123456789") // 11 dígitos mas o 3.º não é 9
	require.Error(t, err)
}
