package application

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGeneratePersonalCode_LengthAndCharset(t *testing.T) {
	code, err := GeneratePersonalCode()
	require.NoError(t, err)
	require.Len(t, code, 6)
	for _, r := range code {
		require.Contains(t, personalCodeCharset, string(r))
	}
	require.NotContains(t, strings.ToUpper(code), "O")
	require.NotContains(t, strings.ToUpper(code), "I")
	require.NotContains(t, code, "0")
	require.NotContains(t, code, "1")
}
