package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

func TestNormalizeLicensePlate(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "Mercosul with dash", in: "abc-1d23", want: "ABC1D23"},
		{name: "old format with space", in: "ab c 1234", want: "ABC1234"},
		{name: "already normalized", in: "XYZ9876", want: "XYZ9876"},
		{name: "empty", in: "", want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, domain.NormalizeLicensePlate(tc.in))
		})
	}
}

func TestValidateLicensePlate(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "Mercosul valid", input: "ABC1D23", wantErr: false},
		{name: "old format valid", input: "ABC1234", wantErr: false},
		{name: "wrong length", input: "AB12", wantErr: true},
		{name: "invalid pattern", input: "ABCDEFG", wantErr: true},
		{name: "empty", input: "", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateLicensePlate(tc.input)
			if tc.wantErr {
				require.Error(t, err)
				var ve *domain.ValidationError
				assert.ErrorAs(t, err, &ve)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
