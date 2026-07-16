package config

import "testing"

func TestValidateJWTSigningKeys_OKCurrentOnly(t *testing.T) {
	if err := validateJWTSigningKeys(JWTSigningKeys{Current: "dev-secret"}); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestValidateJWTSigningKeys_RejectsPlaceholder(t *testing.T) {
	if err := validateJWTSigningKeys(JWTSigningKeys{Current: "replace-with-actual-key"}); err == nil {
		t.Fatalf("expected error")
	}
}

func TestValidateJWTSigningKeys_RejectsPreviousEqualCurrent(t *testing.T) {
	if err := validateJWTSigningKeys(JWTSigningKeys{Current: "k1", Previous: "k1"}); err == nil {
		t.Fatalf("expected error")
	}
}
