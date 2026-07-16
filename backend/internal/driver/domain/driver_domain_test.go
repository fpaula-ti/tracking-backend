package domain_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

func TestDriverStatus_Valid(t *testing.T) {
	assert.True(t, domain.DriverStatusActive.Valid())
	assert.True(t, domain.DriverStatusInactive.Valid())
	assert.False(t, domain.DriverStatus("unknown").Valid())
}

func TestDomainErrors_ErrorMessages(t *testing.T) {
	ve := &domain.ValidationError{Field: "name", Rule: "required", Message: "name is required"}
	assert.Equal(t, "name is required", ve.Error())

	assert.Equal(t, "driver not found", (&domain.DriverNotFoundError{}).Error())
	assert.Equal(t, "duplicate driver document for tenant", (&domain.DuplicateDriverDocumentError{}).Error())
	assert.Equal(t, "monthly cost not found", (&domain.MonthlyCostNotFoundError{}).Error())
	assert.Equal(t, "monthly cost already superseded", (&domain.MonthlyCostAlreadySupersededError{}).Error())
	assert.Equal(t, "active monthly cost already exists for this driver and month", (&domain.MonthlyCostDuplicateActiveError{}).Error())
}

func TestInvalidDriverStatusTransitionError_Error(t *testing.T) {
	err := &domain.InvalidDriverStatusTransitionError{
		From: domain.DriverStatusActive,
		To:   domain.DriverStatusActive,
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), string(domain.DriverStatusActive))
}

func TestDriverFilterFields(t *testing.T) {
	tid := uuid.New()
	status := domain.DriverStatusActive
	f := domain.DriverFilter{
		TenantID: tid,
		Status:   &status,
		Search:   "João",
		Page:     1,
		Limit:    20,
	}
	assert.Equal(t, tid, f.TenantID)
	assert.Equal(t, domain.DriverStatusActive, *f.Status)
}

func TestDriverMonthlyCostFields(t *testing.T) {
	c := domain.DriverMonthlyCost{
		ID:        uuid.New(),
		YearMonth: "2026-01",
		Amount:    "100.00",
	}
	assert.Equal(t, "2026-01", c.YearMonth)
}
