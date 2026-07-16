package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestJWTClaims_IsTenantScoped(t *testing.T) {
	assert.True(t, (&JWTClaims{Scope: "tenant"}).IsTenantScoped())
	assert.False(t, (&JWTClaims{Scope: "platform"}).IsTenantScoped())
}

func TestDriverCredentials_IsPermanentlyLocked(t *testing.T) {
	zero := time.Time{}
	dc := &DriverCredentials{LockedUntil: &zero}
	assert.True(t, dc.IsPermanentlyLocked())
}

func TestOfficeUserCredentials_IsPermanentlyLocked(t *testing.T) {
	zero := time.Time{}
	oc := &OfficeUserCredentials{LockedUntil: &zero}
	assert.True(t, oc.IsPermanentlyLocked())
}

func TestValidationError_ErrorMessage(t *testing.T) {
	err := &ValidationError{Field: "email", Rule: "required", Message: "email is required"}
	assert.Equal(t, "email is required", err.Error())
}
