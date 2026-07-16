package infrastructure

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

const backendIssuer = "tracking-backend"

// HMACJWTIssuer issues and validates HMAC-SHA256 signed JWTs.
type HMACJWTIssuer struct {
	keys       map[string][]byte // kid -> key
	currentKID string
	accessTTL  time.Duration
}

type HMACSigningKeys struct {
	Current  string
	Previous string
}

// NewHMACJWTIssuer creates a new HMACJWTIssuer with current/previous signing keys.
// `kid` rotation: tokens are issued with kid=current and validated against current|previous.
func NewHMACJWTIssuer(signingKeys HMACSigningKeys, accessTTL time.Duration) *HMACJWTIssuer {
	keys := map[string][]byte{
		"current": []byte(signingKeys.Current),
	}
	if signingKeys.Previous != "" {
		keys["previous"] = []byte(signingKeys.Previous)
	}
	return &HMACJWTIssuer{keys: keys, currentKID: "current", accessTTL: accessTTL}
}

type backendClaims struct {
	jwt.RegisteredClaims
	TenantID *string `json:"tenant_id,omitempty"`
	Role     string  `json:"role"`
	Scope    string  `json:"scope"`
	// Permissions is embedded to allow the SPA to gate UX without a local RBAC matrix.
	Permissions []string `json:"permissions,omitempty"`
}

func (i *HMACJWTIssuer) IssueAccessToken(claims domain.JWTClaims) (string, error) {
	var tenantIDStr *string
	if claims.TenantID != nil {
		s := claims.TenantID.String()
		tenantIDStr = &s
	}

	bc := backendClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    backendIssuer,
			Subject:   claims.UserID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(i.accessTTL)),
		},
		TenantID:    tenantIDStr,
		Role:        claims.Role,
		Scope:       claims.Scope,
		Permissions: claims.Permissions,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, bc)
	token.Header["kid"] = i.currentKID
	return token.SignedString(i.keys[i.currentKID])
}

func (i *HMACJWTIssuer) IssueRefreshToken(userID uuid.UUID, role string, ttl time.Duration) (raw, hash string, expiresAt time.Time, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", time.Time{}, fmt.Errorf("generate refresh token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	hash = SHA256Hex(raw)
	expiresAt = time.Now().Add(ttl)
	return raw, hash, expiresAt, nil
}

func (i *HMACJWTIssuer) ValidateToken(raw string) (*domain.JWTClaims, error) {
	token, err := jwt.ParseWithClaims(raw, &backendClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		if kid, _ := t.Header["kid"].(string); kid != "" {
			k, ok := i.keys[kid]
			if !ok {
				return nil, domain.ErrTokenInvalid
			}
			return k, nil
		}
		// Backward compatibility: tokens minted before kid support.
		// Try current first, then previous.
		if k, ok := i.keys["current"]; ok {
			return k, nil
		}
		return nil, domain.ErrTokenInvalid
	})
	if err != nil {
		return nil, domain.ErrTokenInvalid
	}

	bc, ok := token.Claims.(*backendClaims)
	if !ok || !token.Valid {
		return nil, domain.ErrTokenInvalid
	}

	userID, err := uuid.Parse(bc.Subject)
	if err != nil {
		return nil, domain.ErrTokenInvalid
	}

	claims := &domain.JWTClaims{
		UserID:      userID,
		Role:        bc.Role,
		Scope:       bc.Scope,
		Permissions: bc.Permissions,
	}
	if bc.TenantID != nil {
		tid, err := uuid.Parse(*bc.TenantID)
		if err != nil {
			return nil, domain.ErrTokenInvalid
		}
		claims.TenantID = &tid
	}

	return claims, nil
}

// SHA256Hex returns the hex-encoded SHA-256 hash of the input string.
// Used by repositories and use cases to hash raw refresh tokens before storage.
func SHA256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
