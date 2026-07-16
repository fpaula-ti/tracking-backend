package config

import (
	"strings"
	"testing"
)

func TestNormalizeDatabaseURLForPgx_LocalhostAddsSSLDisable(t *testing.T) {
	raw := "postgres://tracking:tracking@localhost:5432/tracking"
	got := NormalizeDatabaseURLForPgx(raw)
	if !strings.Contains(got, "sslmode=disable") {
		t.Fatalf("expected sslmode=disable in %q", got)
	}
}

func TestNormalizeDatabaseURLForPgx_PreservesExistingSSLMode(t *testing.T) {
	raw := "postgres://u:p@localhost:5432/db?sslmode=require"
	got := NormalizeDatabaseURLForPgx(raw)
	if got != raw {
		t.Fatalf("expected unchanged, got %q", got)
	}
}

func TestNormalizeDatabaseURLForPgx_RemoteHostUnchanged(t *testing.T) {
	raw := "postgres://u:p@db.example.com:5432/db"
	got := NormalizeDatabaseURLForPgx(raw)
	if got != raw {
		t.Fatalf("expected unchanged for remote host, got %q", got)
	}
}
