package domain

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestErrAuditLogNotFound(t *testing.T) {
	t.Parallel()
	require.True(t, errors.Is(ErrAuditLogNotFound, ErrAuditLogNotFound))
}
