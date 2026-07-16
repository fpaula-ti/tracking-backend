package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

func TestValidateStatusTransition(t *testing.T) {
	tests := []struct {
		name    string
		from    domain.VehicleStatus
		to      domain.VehicleStatus
		wantErr bool
	}{
		{name: "active to maintenance", from: domain.VehicleStatusActive, to: domain.VehicleStatusMaintenance, wantErr: false},
		{name: "active to inactive", from: domain.VehicleStatusActive, to: domain.VehicleStatusInactive, wantErr: false},
		{name: "maintenance to active", from: domain.VehicleStatusMaintenance, to: domain.VehicleStatusActive, wantErr: false},
		{name: "maintenance to inactive", from: domain.VehicleStatusMaintenance, to: domain.VehicleStatusInactive, wantErr: false},
		{name: "inactive to active", from: domain.VehicleStatusInactive, to: domain.VehicleStatusActive, wantErr: false},
		{name: "inactive to maintenance forbidden", from: domain.VehicleStatusInactive, to: domain.VehicleStatusMaintenance, wantErr: true},
		{name: "active to active same", from: domain.VehicleStatusActive, to: domain.VehicleStatusActive, wantErr: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := domain.ValidateStatusTransition(tc.from, tc.to)
			if tc.wantErr {
				require.Error(t, err)
				var ist *domain.InvalidStatusTransitionError
				assert.ErrorAs(t, err, &ist)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
