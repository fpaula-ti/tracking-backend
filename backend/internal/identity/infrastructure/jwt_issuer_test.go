package infrastructure

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

func TestHMACJWTIssuer_IssuesWithKIDCurrent_AndValidates(t *testing.T) {
	issuer := NewHMACJWTIssuer(HMACSigningKeys{Current: "k-current", Previous: "k-prev"}, 5*time.Minute)

	tok, err := issuer.IssueAccessToken(domain.JWTClaims{
		UserID:      uuid.New(),
		TenantID:    nil,
		Role:        "platform_admin",
		Scope:       "platform",
		Permissions: []string{"tenant.read"},
	})
	require.NoError(t, err)

	claims, err := issuer.ValidateToken(tok)
	require.NoError(t, err)
	require.Equal(t, "platform_admin", claims.Role)
	require.Equal(t, []string{"tenant.read"}, claims.Permissions)
}

func TestHMACJWTIssuer_ValidatesTokenSignedWithPreviousKID(t *testing.T) {
	issuer := NewHMACJWTIssuer(HMACSigningKeys{Current: "k-current", Previous: "k-prev"}, 5*time.Minute)

	uid := uuid.New()
	bc := backendClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    backendIssuer,
			Subject:   uid.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
		},
		Role:        "tenant_admin",
		Scope:       "tenant",
		Permissions: []string{"tenant.read"},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, bc)
	token.Header["kid"] = "previous"
	raw, err := token.SignedString([]byte("k-prev"))
	require.NoError(t, err)

	out, err := issuer.ValidateToken(raw)
	require.NoError(t, err)
	require.Equal(t, uid, out.UserID)
	require.Equal(t, []string{"tenant.read"}, out.Permissions)
}

func TestHMACJWTIssuer_InvalidTokenReturnsError(t *testing.T) {
	issuer := NewHMACJWTIssuer(HMACSigningKeys{Current: "k-current"}, time.Minute)
	_, err := issuer.ValidateToken("not-a-jwt")
	require.Error(t, err)
}

func TestHMACJWTIssuer_ExpiredTokenReturnsError(t *testing.T) {
	issuer := NewHMACJWTIssuer(HMACSigningKeys{Current: "k-current"}, time.Minute)
	uid := uuid.New()
	bc := backendClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    backendIssuer,
			Subject:   uid.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		},
		Role:  "operations",
		Scope: "tenant",
	}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, bc).SignedString([]byte("k-current"))
	require.NoError(t, err)
	_, err = issuer.ValidateToken(raw)
	require.Error(t, err)
}
