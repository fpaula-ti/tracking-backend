package infrastructure

import (
	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// JWTMiddlewareAdapter wraps HMACJWTIssuer to satisfy the platform middleware.JWTValidator interface.
// This allows the platform middleware to validate tokens without importing domain types.
type JWTMiddlewareAdapter struct {
	issuer *HMACJWTIssuer
}

func NewJWTMiddlewareAdapter(issuer *HMACJWTIssuer) *JWTMiddlewareAdapter {
	return &JWTMiddlewareAdapter{issuer: issuer}
}

func (a *JWTMiddlewareAdapter) ValidateToken(raw string) (*middleware.Claims, error) {
	claims, err := a.issuer.ValidateToken(raw)
	if err != nil {
		return nil, err
	}

	tenantID := ""
	if claims.TenantID != nil {
		tenantID = claims.TenantID.String()
	}

	return &middleware.Claims{
		UserID:   claims.UserID.String(),
		TenantID: tenantID,
		Role:     claims.Role,
		Scope:    claims.Scope,
	}, nil
}
