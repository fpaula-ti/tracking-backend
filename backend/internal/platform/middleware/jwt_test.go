package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type stubValidator struct {
	claims *Claims
	err    error
	called bool
}

func (s *stubValidator) ValidateToken(string) (*Claims, error) {
	s.called = true
	if s.err != nil {
		return nil, s.err
	}
	return s.claims, nil
}

type stubCognitoValidator struct {
	stubValidator
	issuer string
}

func (s *stubCognitoValidator) Issuer() string { return s.issuer }

func signHS256(t *testing.T, issuer string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": issuer,
		"sub": "00000000-0000-0000-0000-000000000000",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	signed, err := tok.SignedString([]byte("test-key"))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func TestDualIssuerJWT_RoutesBackendIssuer(t *testing.T) {
	raw := signHS256(t, BackendIssuer)
	backend := &stubValidator{claims: &Claims{Role: "driver"}}
	cognito := &stubCognitoValidator{issuer: "https://cognito.example"}

	mw := DualIssuerJWT(backend, cognito)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if !backend.called {
		t.Fatalf("backend validator should have been called")
	}
	if cognito.called {
		t.Fatalf("cognito validator must not be called for backend issuer")
	}
}

func TestDualIssuerJWT_RoutesCognitoIssuer(t *testing.T) {
	issuer := "https://cognito-idp.us-east-1.amazonaws.com/pool"
	raw := signHS256(t, issuer)
	backend := &stubValidator{claims: &Claims{}}
	cognito := &stubCognitoValidator{stubValidator: stubValidator{claims: &Claims{Role: "tenant_admin"}}, issuer: issuer}

	mw := DualIssuerJWT(backend, cognito)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if backend.called {
		t.Fatalf("backend validator must not be called for cognito issuer")
	}
	if !cognito.called {
		t.Fatalf("cognito validator should have been called")
	}
}

func TestDualIssuerJWT_UnknownIssuerRejected(t *testing.T) {
	raw := signHS256(t, "https://attacker.example")
	backend := &stubValidator{claims: &Claims{}}
	cognito := &stubCognitoValidator{issuer: "https://cognito.example"}

	mw := DualIssuerJWT(backend, cognito)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatalf("handler should not be reached")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if backend.called || cognito.called {
		t.Fatalf("no validator should be invoked for unknown issuer")
	}
}

func TestDualIssuerJWT_NilCognitoValidatorStillAcceptsBackend(t *testing.T) {
	raw := signHS256(t, BackendIssuer)
	backend := &stubValidator{claims: &Claims{Role: "driver"}}

	mw := DualIssuerJWT(backend, nil)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestDualIssuerJWT_NilCognitoValidatorRejectsCognitoToken(t *testing.T) {
	raw := signHS256(t, "https://cognito-idp.us-east-1.amazonaws.com/pool")
	backend := &stubValidator{claims: &Claims{}}

	mw := DualIssuerJWT(backend, nil)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatalf("handler should not be reached")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if backend.called {
		t.Fatalf("backend validator must not be called for foreign issuer")
	}
}

func TestDualIssuerJWT_ValidatorErrorReturns401(t *testing.T) {
	raw := signHS256(t, BackendIssuer)
	backend := &stubValidator{err: errors.New("boom")}

	mw := DualIssuerJWT(backend, nil)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatalf("handler should not be reached")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestDualIssuerJWT_MissingBearerReturns401(t *testing.T) {
	mw := DualIssuerJWT(&stubValidator{}, nil)
	handler := mw(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatalf("handler should not be reached")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

// Sanity: the router must not panic when the token is malformed.
func TestDualIssuerJWT_MalformedTokenReturns401(t *testing.T) {
	mw := DualIssuerJWT(&stubValidator{}, nil)
	handler := mw(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatalf("handler should not be reached")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}
