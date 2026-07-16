package middleware

import (
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/FlavioVilaca/tracking/internal/platform/apierror"
)

// JWTValidator validates a raw JWT token and returns the normalized claims.
// Implementations: HMACJWTIssuer (backend tokens), CognitoJWKSValidator (office users).
type JWTValidator interface {
	ValidateToken(raw string) (*Claims, error)
}

// Claims is the normalized claim set used by platform middleware.
// Mirrors identity/domain.JWTClaims but lives in platform to avoid cross-context imports.
type Claims struct {
	UserID   string
	TenantID string // empty for platform_* roles
	Role     string
	Scope    string // "tenant" | "platform"
}

// IssuerMatcher resolves a raw JWT's `iss` claim to a matching validator.
// Returning nil means "this validator does not handle this issuer".
type IssuerMatcher interface {
	JWTValidator
	// Issuer returns the `iss` value this validator answers for.
	Issuer() string
}

// BackendIssuer is the `iss` claim value emitted by HMACJWTIssuer.
const BackendIssuer = "tracking-backend"

// DualIssuerJWT returns a middleware that validates JWT tokens from either
// the backend issuer (drivers/passengers) or the Cognito issuer (office users).
// Tokens are routed by their unverified `iss` header; the matching validator
// then performs full signature + claims verification. Unknown issuers → 401.
//
// `cognitoValidator` is optional: when nil, only backend tokens are accepted
// (useful in local development without a Cognito user pool).
func DualIssuerJWT(backendValidator JWTValidator, cognitoValidator IssuerMatcher) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := extractBearerToken(r)
			if raw == "" {
				apierror.Unauthorized(w, "authorization token required")
				return
			}

			validator := resolveValidator(raw, backendValidator, cognitoValidator)
			if validator == nil {
				apierror.Unauthorized(w, "invalid or expired token")
				return
			}

			claims, err := validator.ValidateToken(raw)
			if err != nil {
				apierror.Unauthorized(w, "invalid or expired token")
				return
			}

			ctx := r.Context()
			if claims.UserID != "" {
				if uid, err := parseUUIDStr(claims.UserID); err == nil {
					ctx = WithUserID(ctx, uid)
				}
			}
			if claims.TenantID != "" {
				if tid, err := parseUUIDStr(claims.TenantID); err == nil {
					ctx = WithTenantID(ctx, tid)
				}
			}
			ctx = WithUserRole(ctx, claims.Role)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// resolveValidator peeks the unverified `iss` claim and returns the matching
// validator. A missing or unknown `iss` yields nil.
func resolveValidator(raw string, backend JWTValidator, cognito IssuerMatcher) JWTValidator {
	iss, ok := unverifiedIssuer(raw)
	if !ok {
		return nil
	}
	if iss == BackendIssuer {
		return backend
	}
	if cognito != nil && iss != "" && iss == cognito.Issuer() {
		return cognito
	}
	return nil
}

// unverifiedIssuer extracts the `iss` claim without verifying the signature.
// Safe for routing; every returned validator re-verifies the full token.
func unverifiedIssuer(raw string) (string, bool) {
	parser := jwt.NewParser(jwt.WithoutClaimsValidation())
	claims := jwt.MapClaims{}
	if _, _, err := parser.ParseUnverified(raw, claims); err != nil {
		return "", false
	}
	iss, _ := claims["iss"].(string)
	return iss, true
}

func parseUUIDStr(s string) (uuid.UUID, error) { return uuid.Parse(s) }

func extractBearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(h, "Bearer ")
}
