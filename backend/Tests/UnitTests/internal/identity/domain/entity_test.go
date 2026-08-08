package domain_test

import (
	"testing"
	"time"

	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
	"github.com/stretchr/testify/assert"
)

func TestJWTClaims_IsTenantScoped(t *testing.T) {
	assert.True(t, (&identitydomain.JWTClaims{Scope: "tenant"}).IsTenantScoped())
	assert.False(t, (&identitydomain.JWTClaims{Scope: "platform"}).IsTenantScoped())
}

func TestDriverCredentials_IsPermanentlyLocked(t *testing.T) {
	zero := time.Time{}
	dc := &identitydomain.DriverCredentials{LockedUntil: &zero}
	assert.True(t, dc.IsPermanentlyLocked())
}

func TestOfficeUserCredentials_IsPermanentlyLocked(t *testing.T) {
	zero := time.Time{}
	oc := &identitydomain.OfficeUserCredentials{LockedUntil: &zero}
	assert.True(t, oc.IsPermanentlyLocked())
}

func TestValidationError_ErrorMessage(t *testing.T) {
	err := &identitydomain.ValidationError{Field: "email", Rule: "required", Message: "email is required"}
	assert.Equal(t, "email is required", err.Error())
}
