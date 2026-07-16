package infrastructure

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/FlavioVilaca/tracking/internal/platform/middleware"
)

// CognitoJWKSValidator validates RS256 JWTs issued by an AWS Cognito user pool.
//
// Contract:
//   - Signature: RS256 only; keys are looked up by `kid` in the cached JWKS.
//   - Issuer: must match the configured issuer URL.
//   - Audience: when a client ID is configured, `aud` (access tokens use `client_id`)
//     must match. Access and ID tokens are both accepted.
//   - Cache: the JWKS payload is cached for `cacheTTL` (default 1h); on `kid`
//     miss the validator refreshes at most once per token (hot-rotation).
//
// It implements middleware.JWTValidator and is used by DualIssuerJWT as the
// Cognito branch.
type CognitoJWKSValidator struct {
	issuer   string
	jwksURL  string
	clientID string
	cacheTTL time.Duration

	httpClient *http.Client

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	expiresAt time.Time
}

// CognitoValidatorOptions bundles tunables for NewCognitoJWKSValidator.
type CognitoValidatorOptions struct {
	Issuer   string
	JWKSURL  string
	ClientID string // optional; when set, `aud`/`client_id` claim must match
	CacheTTL time.Duration
	HTTP     *http.Client
}

// NewCognitoJWKSValidator builds a validator with a 1h JWKS cache by default.
func NewCognitoJWKSValidator(opts CognitoValidatorOptions) *CognitoJWKSValidator {
	ttl := opts.CacheTTL
	if ttl <= 0 {
		ttl = time.Hour
	}
	httpClient := opts.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	return &CognitoJWKSValidator{
		issuer:     opts.Issuer,
		jwksURL:    opts.JWKSURL,
		clientID:   opts.ClientID,
		cacheTTL:   ttl,
		httpClient: httpClient,
		keys:       map[string]*rsa.PublicKey{},
	}
}

// Issuer returns the expected `iss` claim value; used by DualIssuerJWT for routing.
func (v *CognitoJWKSValidator) Issuer() string { return v.issuer }

type cognitoClaims struct {
	jwt.RegisteredClaims
	TokenUse   string `json:"token_use"`        // "access" | "id"
	ClientID   string `json:"client_id"`        // access tokens
	TenantID   string `json:"custom:tenant_id"` // RN-02.6
	Role       string `json:"custom:role"`
	CognitoSub string `json:"sub"`
}

// ValidateToken verifies signature, issuer, expiry and audience, then maps
// the claims onto middleware.Claims.
func (v *CognitoJWKSValidator) ValidateToken(raw string) (*middleware.Claims, error) {
	claims := &cognitoClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, v.keyFunc, jwt.WithIssuer(v.issuer), jwt.WithValidMethods([]string{"RS256"}))
	if err != nil {
		return nil, fmt.Errorf("cognito token invalid: %w", err)
	}

	if v.clientID != "" {
		aud := claims.ClientID
		if aud == "" && len(claims.Audience) > 0 {
			aud = claims.Audience[0]
		}
		if aud != v.clientID {
			return nil, fmt.Errorf("cognito token invalid: unexpected audience %q", aud)
		}
	}

	scope := "tenant"
	if claims.TenantID == "" {
		scope = "platform"
	}

	return &middleware.Claims{
		UserID:   claims.CognitoSub,
		TenantID: claims.TenantID,
		Role:     claims.Role,
		Scope:    scope,
	}, nil
}

func (v *CognitoJWKSValidator) keyFunc(token *jwt.Token) (any, error) {
	kid, _ := token.Header["kid"].(string)
	if kid == "" {
		return nil, fmt.Errorf("token header missing kid")
	}

	if key := v.lookupCached(kid); key != nil {
		return key, nil
	}

	if err := v.refreshJWKS(); err != nil {
		return nil, err
	}
	if key := v.lookupCached(kid); key != nil {
		return key, nil
	}
	return nil, fmt.Errorf("no signing key for kid %q", kid)
}

func (v *CognitoJWKSValidator) lookupCached(kid string) *rsa.PublicKey {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if time.Now().After(v.expiresAt) {
		return nil
	}
	return v.keys[kid]
}

func (v *CognitoJWKSValidator) refreshJWKS() error {
	resp, err := v.httpClient.Get(v.jwksURL)
	if err != nil {
		return fmt.Errorf("fetch JWKS: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch JWKS: unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read JWKS: %w", err)
	}

	var set jwksResponse
	if err := json.Unmarshal(body, &set); err != nil {
		return fmt.Errorf("decode JWKS: %w", err)
	}

	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kty != "RSA" || (k.Alg != "" && k.Alg != "RS256") {
			continue
		}
		pk, err := rsaKeyFromJWK(k.N, k.E)
		if err != nil {
			return fmt.Errorf("parse JWK %q: %w", k.Kid, err)
		}
		keys[k.Kid] = pk
	}

	v.mu.Lock()
	v.keys = keys
	v.expiresAt = time.Now().Add(v.cacheTTL)
	v.mu.Unlock()
	return nil
}

type jwksResponse struct {
	Keys []jwksKey `json:"keys"`
}

type jwksKey struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func rsaKeyFromJWK(nB64, eB64 string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil {
		return nil, fmt.Errorf("decode modulus: %w", err)
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil {
		return nil, fmt.Errorf("decode exponent: %w", err)
	}
	e := 0
	for _, b := range eBytes {
		e = e<<8 | int(b)
	}
	if e == 0 {
		return nil, fmt.Errorf("exponent is zero")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: e}, nil
}
