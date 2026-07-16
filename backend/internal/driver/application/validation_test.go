package application

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateBaseCoordinates_BothOrNeither(t *testing.T) {
	lat := 1.0
	lng := 2.0
	require.Error(t, ValidateBaseCoordinates(&lat, nil))
	require.Error(t, ValidateBaseCoordinates(nil, &lng))
	require.NoError(t, ValidateBaseCoordinates(nil, nil))
	require.NoError(t, ValidateBaseCoordinates(&lat, &lng))
}

func TestValidateBaseCoordinates_Ranges(t *testing.T) {
	lat := 91.0
	lng := 0.0
	require.Error(t, ValidateBaseCoordinates(&lat, &lng))
	lat = 0
	lng = 200
	require.Error(t, ValidateBaseCoordinates(&lat, &lng))
}

func TestValidateYearMonthFormat(t *testing.T) {
	require.NoError(t, ValidateYearMonthFormat("2026-04"))
	require.Error(t, ValidateYearMonthFormat("2026-13"))
	require.Error(t, ValidateYearMonthFormat("202604"))
}
