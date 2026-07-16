package infrastructure

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type jwksServer struct {
	srv       *httptest.Server
	fetches   int64
	kid       string
	key       *rsa.PrivateKey
	extraKey  *rsa.PrivateKey
	extraKid  string
	serveBoth atomic.Bool
}

func newJWKSServer(t *testing.T) *jwksServer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen rsa: %v", err)
	}
	extra, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen extra rsa: %v", err)
	}
	js := &jwksServer{
		kid:      "kid-initial",
		key:      key,
		extraKid: "kid-rotated",
		extraKey: extra,
	}
	js.srv = httptest.NewServer(http.HandlerFunc(js.handle))
	return js
}

func (j *jwksServer) handle(w http.ResponseWriter, _ *http.Request) {
	atomic.AddInt64(&j.fetches, 1)
	keys := []jwksKey{jwkOf(j.kid, &j.key.PublicKey)}
	if j.serveBoth.Load() {
		keys = append(keys, jwkOf(j.extraKid, &j.extraKey.PublicKey))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(jwksResponse{Keys: keys})
}

func (j *jwksServer) fetchCount() int64 { return atomic.LoadInt64(&j.fetches) }

func jwkOf(kid string, pub *rsa.PublicKey) jwksKey {
	return jwksKey{
		Kid: kid,
		Kty: "RSA",
		Alg: "RS256",
		Use: "sig",
		N:   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(bigIntBytes(pub.E)),
	}
}

func bigIntBytes(e int) []byte {
	b := []byte{byte(e >> 16), byte(e >> 8), byte(e)}
	for len(b) > 1 && b[0] == 0 {
		b = b[1:]
	}
	return b
}

func signToken(t *testing.T, key *rsa.PrivateKey, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signed
}

const testIssuer = "https://cognito-idp.us-east-1.amazonaws.com/pool-test"
const testClientID = "client-abc"

func baseClaims() jwt.MapClaims {
	sub := uuid.NewString()
	tid := uuid.NewString()
	return jwt.MapClaims{
		"iss":              testIssuer,
		"sub":              sub,
		"client_id":        testClientID,
		"token_use":        "access",
		"custom:tenant_id": tid,
		"custom:role":      "tenant_admin",
		"exp":              time.Now().Add(10 * time.Minute).Unix(),
		"iat":              time.Now().Unix(),
	}
}

func TestCognitoValidator_Issuer(t *testing.T) {
	v := NewCognitoJWKSValidator(CognitoValidatorOptions{Issuer: testIssuer, JWKSURL: "http://example/jwks", ClientID: testClientID})
	if v.Issuer() != testIssuer {
		t.Fatalf("issuer = %q", v.Issuer())
	}
}

func TestCognitoValidator_HappyPath(t *testing.T) {
	js := newJWKSServer(t)
	defer js.srv.Close()
	v := NewCognitoJWKSValidator(CognitoValidatorOptions{
		Issuer:   testIssuer,
		JWKSURL:  js.srv.URL,
		ClientID: testClientID,
	})

	claims := baseClaims()
	raw := signToken(t, js.key, js.kid, claims)

	out, err := v.ValidateToken(raw)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if out.Role != "tenant_admin" {
		t.Fatalf("role = %q", out.Role)
	}
	if out.UserID != claims["sub"].(string) {
		t.Fatalf("sub not propagated")
	}
	if out.TenantID != claims["custom:tenant_id"].(string) {
		t.Fatalf("tenant not propagated")
	}
	if out.Scope != "tenant" {
		t.Fatalf("scope = %q", out.Scope)
	}
}

func TestCognitoValidator_RejectsUnknownIssuer(t *testing.T) {
	js := newJWKSServer(t)
	defer js.srv.Close()
	v := NewCognitoJWKSValidator(CognitoValidatorOptions{
		Issuer:   testIssuer,
		JWKSURL:  js.srv.URL,
		ClientID: testClientID,
	})

	claims := baseClaims()
	claims["iss"] = "https://attacker.example"
	raw := signToken(t, js.key, js.kid, claims)

	if _, err := v.ValidateToken(raw); err == nil {
		t.Fatal("expected error for wrong issuer")
	}
}

func TestCognitoValidator_RejectsWrongAudience(t *testing.T) {
	js := newJWKSServer(t)
	defer js.srv.Close()
	v := NewCognitoJWKSValidator(CognitoValidatorOptions{
		Issuer:   testIssuer,
		JWKSURL:  js.srv.URL,
		ClientID: testClientID,
	})

	claims := baseClaims()
	claims["client_id"] = "someone-else"
	raw := signToken(t, js.key, js.kid, claims)

	if _, err := v.ValidateToken(raw); err == nil {
		t.Fatal("expected error for wrong audience")
	}
}

func TestCognitoValidator_RejectsUnknownKid(t *testing.T) {
	js := newJWKSServer(t)
	defer js.srv.Close()
	v := NewCognitoJWKSValidator(CognitoValidatorOptions{
		Issuer:   testIssuer,
		JWKSURL:  js.srv.URL,
		ClientID: testClientID,
	})

	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen rsa: %v", err)
	}
	raw := signToken(t, other, "unknown-kid", baseClaims())

	if _, err := v.ValidateToken(raw); err == nil {
		t.Fatal("expected error for unknown kid")
	}
}

func TestCognitoValidator_CachesJWKSAcrossRequests(t *testing.T) {
	js := newJWKSServer(t)
	defer js.srv.Close()
	v := NewCognitoJWKSValidator(CognitoValidatorOptions{
		Issuer:   testIssuer,
		JWKSURL:  js.srv.URL,
		ClientID: testClientID,
		CacheTTL: time.Hour,
	})

	raw := signToken(t, js.key, js.kid, baseClaims())
	for i := range 5 {
		if _, err := v.ValidateToken(raw); err != nil {
			t.Fatalf("iter %d: %v", i, err)
		}
	}
	if got := js.fetchCount(); got != 1 {
		t.Fatalf("expected single JWKS fetch due to cache; got %d", got)
	}
}

func TestCognitoValidator_RefreshesOnKidMiss(t *testing.T) {
	js := newJWKSServer(t)
	defer js.srv.Close()
	v := NewCognitoJWKSValidator(CognitoValidatorOptions{
		Issuer:   testIssuer,
		JWKSURL:  js.srv.URL,
		ClientID: testClientID,
		CacheTTL: time.Hour,
	})

	// Warm the cache with the initial kid.
	if _, err := v.ValidateToken(signToken(t, js.key, js.kid, baseClaims())); err != nil {
		t.Fatalf("warm: %v", err)
	}
	firstFetch := js.fetchCount()

	// Server now also serves the rotated kid. A token signed with that kid must
	// trigger one re-fetch and then validate.
	js.serveBoth.Store(true)
	raw := signToken(t, js.extraKey, js.extraKid, baseClaims())

	if _, err := v.ValidateToken(raw); err != nil {
		t.Fatalf("rotated: %v", err)
	}
	if js.fetchCount() != firstFetch+1 {
		t.Fatalf("expected exactly one refresh; fetches went %d → %d", firstFetch, js.fetchCount())
	}
}

func TestCognitoValidator_UnavailableJWKSReturnsError(t *testing.T) {
	v := NewCognitoJWKSValidator(CognitoValidatorOptions{
		Issuer:  testIssuer,
		JWKSURL: "http://127.0.0.1:1", // non-routable
	})
	// Sign with a throwaway key; we only care that the refresh fails.
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	raw := signToken(t, key, "kid-x", baseClaims())
	if _, err := v.ValidateToken(raw); err == nil {
		t.Fatal("expected error when JWKS endpoint is unreachable")
	}
}
