package domain_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

func TestVehicleStatus_Valid(t *testing.T) {
	assert.True(t, domain.VehicleStatusActive.Valid())
	assert.True(t, domain.VehicleStatusMaintenance.Valid())
	assert.True(t, domain.VehicleStatusInactive.Valid())
	assert.False(t, domain.VehicleStatus("unknown").Valid())
}

func TestFixedCostCategory_Valid(t *testing.T) {
	assert.True(t, domain.FixedCostInsurance.Valid())
	assert.True(t, domain.FixedCostIPVA.Valid())
	assert.True(t, domain.FixedCostLeasing.Valid())
	assert.True(t, domain.FixedCostDepreciation.Valid())
	assert.True(t, domain.FixedCostOther.Valid())
	assert.False(t, domain.FixedCostCategory("nope").Valid())
}

func TestFixedCostPeriodicity_Valid(t *testing.T) {
	assert.True(t, domain.FixedCostMonthly.Valid())
	assert.True(t, domain.FixedCostYearly.Valid())
	assert.False(t, domain.FixedCostPeriodicity("weekly").Valid())
}

func TestValidVehicleCategory(t *testing.T) {
	assert.True(t, domain.ValidVehicleCategory("van"))
	assert.True(t, domain.ValidVehicleCategory("micro_onibus"))
	assert.True(t, domain.ValidVehicleCategory("onibus"))
	assert.True(t, domain.ValidVehicleCategory("car"))
	assert.False(t, domain.ValidVehicleCategory("truck"))
	assert.False(t, domain.ValidVehicleCategory(""))
}

func TestDomainErrors_ErrorMessages(t *testing.T) {
	ve := &domain.ValidationError{Field: "plate", Rule: "format", Message: "invalid plate"}
	assert.Equal(t, "invalid plate", ve.Error())

	assert.Equal(t, "vehicle not found", (&domain.VehicleNotFoundError{}).Error())
	assert.Equal(t, "duplicate license plate: ABC1234", (&domain.DuplicateLicensePlateError{Plate: "ABC1234"}).Error())
	assert.Equal(t, "fixed cost not found", (&domain.FixedCostNotFoundError{}).Error())
	assert.Equal(t, "invalid status transition from inactive to maintenance",
		(&domain.InvalidStatusTransitionError{
			From: domain.VehicleStatusInactive,
			To:   domain.VehicleStatusMaintenance,
		}).Error())
	assert.Equal(t, "fixed cost already terminated", (&domain.FixedCostAlreadyTerminatedError{}).Error())
	assert.Equal(t, "fixed cost is terminated and cannot be updated", (&domain.FixedCostImmutableError{}).Error())
}

func TestInvalidStatusTransitionError_Error(t *testing.T) {
	err := domain.ValidateStatusTransition(domain.VehicleStatusInactive, domain.VehicleStatusMaintenance)
	require.Error(t, err)
	var ist *domain.InvalidStatusTransitionError
	require.ErrorAs(t, err, &ist)
	assert.Contains(t, ist.Error(), string(domain.VehicleStatusInactive))
	assert.Contains(t, ist.Error(), string(domain.VehicleStatusMaintenance))
}

func TestVehicleFilterFields(t *testing.T) {
	tid := uuid.New()
	status := domain.VehicleStatusActive
	f := domain.VehicleFilter{
		TenantID: tid,
		Status:   &status,
		Search:   "ABC",
		Page:     1,
		Limit:    20,
	}
	assert.Equal(t, tid, f.TenantID)
	assert.Equal(t, domain.VehicleStatusActive, *f.Status)
}
