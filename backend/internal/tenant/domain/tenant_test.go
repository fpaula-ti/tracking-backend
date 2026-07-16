package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTenant_IsActive_ReturnsTrueForActiveStatus(t *testing.T) {
	tn := &Tenant{Status: TenantStatusActive}
	assert.True(t, tn.IsActive())
}

func TestTenant_IsActive_ReturnsFalseForSuspendedStatus(t *testing.T) {
	tn := &Tenant{Status: TenantStatusSuspended}
	assert.False(t, tn.IsActive())
}
