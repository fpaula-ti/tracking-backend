package database

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type stubDBTX struct{ id string }

func (s *stubDBTX) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (s *stubDBTX) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (s *stubDBTX) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }

func TestExecutor_ReturnsFallback_WhenNoTxInContext(t *testing.T) {
	fallback := &stubDBTX{id: "pool"}
	got := Executor(context.Background(), fallback)
	if got != fallback {
		t.Fatalf("expected fallback when ctx has no tx, got %v", got)
	}
}

func TestExecutor_PrefersTxFromContext(t *testing.T) {
	fallback := &stubDBTX{id: "pool"}
	tx := &stubDBTX{id: "tx"}
	ctx := WithTx(context.Background(), tx)

	got := Executor(ctx, fallback)
	if got != tx {
		t.Fatalf("expected tx from ctx, got %v", got)
	}
}
