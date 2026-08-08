package domain_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/vehicle/domain"
)

func TestVehicleStatus_Valid(t *testing.T) {
	assert.True(t, domain.VehicleStatusActive.Valid())
	assert.True(t, domain.VehicleStatusInactive.Valid())
	assert.False(t, domain.VehicleStatus("maintenance").Valid())
	assert.False(t, domain.VehicleStatus("unknown").Valid())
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
	assert.Equal(t, "carrier not found", (&domain.CarrierNotFoundError{}).Error())
	assert.Equal(t, "duplicate license plate: ABC1234", (&domain.DuplicateLicensePlateError{Plate: "ABC1234"}).Error())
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
