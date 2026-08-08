package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

func TestValidateCNPJ(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "valid CNPJ", input: "11222333000181", wantErr: false},
		{name: "valid CNPJ 2", input: "45997418000153", wantErr: false},
		{name: "all zeros — invalid", input: "00000000000000", wantErr: true},
		{name: "all ones — invalid", input: "11111111111111", wantErr: true},
		{name: "wrong check digit", input: "11222333000182", wantErr: true},
		{name: "too short", input: "1122233300018", wantErr: true},
		{name: "too long", input: "112223330001810", wantErr: true},
		{name: "with formatting — invalid (must be digits only)", input: "11.222.333/0001-81", wantErr: true},
		{name: "empty", input: "", wantErr: true},
		{name: "letters mixed in", input: "1122233300018A", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateCNPJ(tc.input)
			if tc.wantErr {
				assert.Error(t, err)
				assert.IsType(t, &domain.InvalidCNPJError{}, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
