package middleware

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

// hmacValidator verifies HS256 tokens with a fixed secret and expected issuer claim.
type hmacValidator struct {
	secret []byte
	issuer string // non-empty = iss claim must match exactly after signature verification
}

func (v *hmacValidator) ValidateToken(raw string) (*Claims, error) {
	tok, err := jwt.Parse(raw, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return v.secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, jwt.ErrTokenInvalidClaims
	}
	mc, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return nil, jwt.ErrTokenInvalidClaims
	}
	iss, _ := mc["iss"].(string)
	if v.issuer != "" && iss != v.issuer {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return &Claims{UserID: "00000000-0000-0000-0000-000000000001", Role: "driver", Scope: "tenant"}, nil
}

type hmacCognitoMatcher struct {
	hmacValidator
	cognitoIssuer string
}

func (m *hmacCognitoMatcher) Issuer() string { return m.cognitoIssuer }

func signHS256WithIss(t *testing.T, secret []byte, iss string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": iss,
		"sub": "00000000-0000-0000-0000-000000000000",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	s, err := tok.SignedString(secret)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func readErrorCode(t *testing.T, body io.Reader) string {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.NewDecoder(body).Decode(&env))
	errObj := env["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	return code
}

// TestDualIssuerJWT_HTTPRouting (C4 / RN-02.6) exercises DualIssuerJWT over httptest.Server.
func TestDualIssuerJWT_HTTPRouting(t *testing.T) {
	const cognitoIss = "https://cognito-idp.us-east-1.amazonaws.com/pool-test"
	backendSecret := []byte("backend-secret")
	cognitoSecret := []byte("cognito-secret")

	backendV := &hmacValidator{secret: backendSecret, issuer: BackendIssuer}
	cognitoV := &hmacCognitoMatcher{
		hmacValidator: hmacValidator{secret: cognitoSecret, issuer: cognitoIss},
		cognitoIssuer: cognitoIss,
	}

	mw := DualIssuerJWT(backendV, cognitoV)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	t.Run("backend_issuer_ok", func(t *testing.T) {
		raw := signHS256WithIss(t, backendSecret, BackendIssuer)
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+raw)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("cognito_issuer_ok", func(t *testing.T) {
		raw := signHS256WithIss(t, cognitoSecret, cognitoIss)
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+raw)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("hmac_with_cognito_iss_routes_to_cognito_and_fails", func(t *testing.T) {
		raw := signHS256WithIss(t, backendSecret, cognitoIss)
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+raw)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		require.Equal(t, "UNAUTHORIZED", readErrorCode(t, resp.Body))
	})

	t.Run("rs256_backend_issuer_fails_backend_validator", func(t *testing.T) {
		key, err := rsa.GenerateKey(rand.Reader, 1024)
		require.NoError(t, err)
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": BackendIssuer,
			"sub": "00000000-0000-0000-0000-000000000000",
			"exp": time.Now().Add(time.Hour).Unix(),
		})
		raw, err := tok.SignedString(key)
		require.NoError(t, err)
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+raw)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("unknown_issuer_401", func(t *testing.T) {
		raw := signHS256WithIss(t, backendSecret, "https://attacker.example")
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+raw)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		require.Equal(t, "UNAUTHORIZED", readErrorCode(t, resp.Body))
	})

	t.Run("missing_authorization_401", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		require.Equal(t, "UNAUTHORIZED", readErrorCode(t, resp.Body))
	})

	t.Run("malformed_bearer_401", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer not-a-jwt")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})
}
