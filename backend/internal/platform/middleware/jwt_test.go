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

func TestJWT_AcceptsBackendIssuer(t *testing.T) {
	raw := signHS256(t, BackendIssuer)
	backend := &stubValidator{claims: &Claims{Role: "driver"}}

	mw := JWT(backend)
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
}

func TestJWT_UnknownIssuerRejected(t *testing.T) {
	raw := signHS256(t, "https://attacker.example")
	backend := &stubValidator{claims: &Claims{}}

	mw := JWT(backend)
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
		t.Fatalf("validator must not be invoked for unknown issuer")
	}
}

func TestJWT_ForeignIssuerRejected(t *testing.T) {
	raw := signHS256(t, "https://cognito-idp.us-east-1.amazonaws.com/pool")
	backend := &stubValidator{claims: &Claims{}}

	mw := JWT(backend)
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
		t.Fatalf("validator must not be called for foreign issuer")
	}
}

func TestJWT_ValidatorErrorReturns401(t *testing.T) {
	raw := signHS256(t, BackendIssuer)
	backend := &stubValidator{err: errors.New("boom")}

	mw := JWT(backend)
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

func TestJWT_MissingBearerReturns401(t *testing.T) {
	mw := JWT(&stubValidator{})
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

func TestJWT_MalformedTokenReturns401(t *testing.T) {
	mw := JWT(&stubValidator{})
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

func TestJWT_PopulatesRequestContext(t *testing.T) {
	const (
		uid = "00000000-0000-0000-0000-000000000001"
		tid = "00000000-0000-0000-0000-000000000002"
	)
	raw := signHS256(t, BackendIssuer)
	backend := &stubValidator{claims: &Claims{
		UserID: uid, TenantID: tid, Role: "tenant_admin", Scope: "tenant",
	}}

	var gotRole string
	var gotUID, gotTID string
	mw := JWT(backend)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRole = UserRoleFromContext(r.Context())
		if u, ok := UserIDFromContextOK(r.Context()); ok {
			gotUID = u.String()
		}
		if t, ok := TenantIDFromContextOK(r.Context()); ok {
			gotTID = t.String()
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if gotRole != "tenant_admin" || gotUID != uid || gotTID != tid {
		t.Fatalf("context: role=%q uid=%q tid=%q", gotRole, gotUID, gotTID)
	}
}
