package domain_test

import (
	"testing"

	tenantdomain "github.com/FlavioVilaca/tracking/internal/tenant/domain"
	"github.com/stretchr/testify/assert"
)

func TestTenant_IsActive_ReturnsTrueForActiveStatus(t *testing.T) {
	tn := &tenantdomain.Tenant{Status: tenantdomain.TenantStatusActive}
	assert.True(t, tn.IsActive())
}

func TestTenant_IsActive_ReturnsFalseForSuspendedStatus(t *testing.T) {
	tn := &tenantdomain.Tenant{Status: tenantdomain.TenantStatusSuspended}
	assert.False(t, tn.IsActive())
}
