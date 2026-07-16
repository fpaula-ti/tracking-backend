package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseRequiredBrazilPhone_NationalMobile(t *testing.T) {
	out, err := ParseRequiredBrazilPhone("11972346639")
	require.NoError(t, err)
	require.Equal(t, "5511972346639", out)
}

func TestParseRequiredBrazilPhone_Empty(t *testing.T) {
	_, err := ParseRequiredBrazilPhone("")
	require.Error(t, err)
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "phone", ve.Field)
}
