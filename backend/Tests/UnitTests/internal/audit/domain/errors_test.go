package domain_test

import (
	"errors"
	"testing"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/stretchr/testify/require"
)

func TestErrAuditLogNotFound(t *testing.T) {
	t.Parallel()
	require.True(t, errors.Is(auditdomain.ErrAuditLogNotFound, auditdomain.ErrAuditLogNotFound))
}
